package provider

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/model"
)

type Kind string

const (
	OpenAI    Kind = "openai"
	Generic   Kind = "generic"
	Anthropic Kind = "anthropic"
	Gemini    Kind = "gemini"
)

type Request struct {
	Messages           []model.Message
	Tools              []model.ToolDefinition
	PreviousResponseID string
	AllowAgentOffer    bool
}

type Response struct {
	ID           string
	Text         string
	FinishReason string
	ToolCalls    []model.ToolCall
}

type Client interface {
	Complete(context.Context, Request) (Response, error)
	SupportsTools() bool
}

type HTTPClient struct {
	config *config.Config
	kind   Kind
	http   *http.Client
}

func New(cfg *config.Config, client *http.Client) *HTTPClient {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	return &HTTPClient{config: cfg, kind: Detect(cfg.API), http: client}
}

func Detect(endpoint string) Kind {
	switch {
	case config.IsOpenAIEndpoint(endpoint):
		return OpenAI
	case strings.Contains(endpoint, "anthropic.com"):
		return Anthropic
	case strings.Contains(endpoint, "generativelanguage.googleapis.com"):
		return Gemini
	default:
		return Generic
	}
}

func (c *HTTPClient) SupportsTools() bool {
	return c.kind == Generic || (c.kind == OpenAI && (!c.isGPT62() || isResponses(c.config.API)))
}

func (c *HTTPClient) addTemperature(params map[string]any) {
	if temp := c.config.Temperature; temp != nil {
		params["temperature"] = *temp
	}
}

func (c *HTTPClient) Complete(ctx context.Context, input Request) (Response, error) {
	payload, endpoint, headers, err := c.build(input)
	if err != nil {
		return Response{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Response{}, fmt.Errorf("read response: %w", err)
	}
	if !json.Valid(responseBody) {
		return Response{}, fmt.Errorf("API returned non-JSON response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := extractError(responseBody)
		if message == "" {
			message = strings.TrimSpace(string(responseBody))
		}
		return Response{}, fmt.Errorf("API request failed (HTTP %d): %s", resp.StatusCode, message)
	}
	return c.parse(responseBody)
}

func (c *HTTPClient) build(input Request) (map[string]any, string, map[string]string, error) {
	headers := map[string]string{"Content-Type": "application/json"}
	endpoint := c.config.API
	switch c.kind {
	case Anthropic:
		headers["x-api-key"] = c.config.Key
		headers["anthropic-version"] = "2023-06-01"
		return c.anthropicPayload(input), endpoint, headers, nil
	case Gemini:
		headers["x-goog-api-key"] = c.config.Key
		endpoint = geminiEndpoint(endpoint, c.config.Model)
		return c.geminiPayload(input), endpoint, headers, nil
	default:
		headers["Authorization"] = "Bearer " + c.config.Key
		return c.openAIPayload(input), endpoint, headers, nil
	}
}

func (c *HTTPClient) openAIPayload(input Request) map[string]any {
	if isResponses(c.config.API) {
		return c.responsesPayload(input)
	}
	payload := map[string]any{"model": c.config.Model, "messages": input.Messages}
	ollama := isOllama(c.config.API)
	luna := c.isOpenAIModel("gpt-6-luna")
	effort := c.reasoningEffort()
	if luna && effort == "" {
		effort = "none"
	}
	if ollama {
		payload["messages"] = ollamaMessages(input.Messages)
		payload["stream"] = false
		options := map[string]any{"num_predict": c.config.Tokens}
		c.addTemperature(options)
		payload["options"] = options
		if c.config.JSONMode || c.config.Reasoning != "" {
			payload["format"] = "json"
		}
		if c.config.Reasoning != "" {
			payload["think"] = true
		}
	} else {
		if c.isGPT62() {
			// History can contain tool exchanges from a previous model.
			// Keep the conversation intact for endpoints that support them.
			payload["messages"] = slices.DeleteFunc(slices.Clone(input.Messages), func(m model.Message) bool {
				return m.Role == "tool" || len(m.ToolCalls) != 0
			})
		} else if !luna || effort == "none" {
			c.addTemperature(payload)
		}
		payload["max_completion_tokens"] = c.config.Tokens
		if c.config.JSONMode {
			if c.kind == OpenAI {
				payload["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "clai_response", "strict": true, "schema": input.responseSchema()}}
			} else {
				payload["response_format"] = map[string]any{"type": "json_object"}
			}
		}
		if effort != "" && isCompletions(c.config.API) && (c.kind != OpenAI || c.isReasoningModel()) {
			payload["reasoning_effort"] = effort
		}
	}
	if len(input.Tools) > 0 && c.SupportsTools() {
		payload["tools"] = input.Tools
		payload["tool_choice"] = "auto"
	}
	return payload
}

// Native Ollama expects an argument object and the tool name on the result.
// Keep the shared transcript in Chat Completions format for other providers.
func ollamaMessages(messages []model.Message) []map[string]any {
	items := make([]map[string]any, 0, len(messages))
	names := make(map[string]string)
	for _, message := range messages {
		item := map[string]any{"role": message.Role, "content": message.ContentText()}
		if len(message.ToolCalls) > 0 {
			clear(names)
			calls := make([]map[string]any, len(message.ToolCalls))
			for i, call := range message.ToolCalls {
				names[call.ID] = call.Function.Name
				var args map[string]json.RawMessage
				if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil || args == nil {
					// A rejected tool call can still have a tool error to replay.
					args = map[string]json.RawMessage{}
				}
				calls[i] = map[string]any{"id": call.ID, "type": "function", "function": map[string]any{
					"index": i, "name": call.Function.Name, "arguments": args,
				}}
			}
			item["tool_calls"] = calls
		}
		if message.Role == "tool" {
			item["tool_call_id"] = message.ToolCallID
			item["tool_name"] = names[message.ToolCallID]
		}
		items = append(items, item)
	}
	return items
}

func (c *HTTPClient) responsesPayload(input Request) map[string]any {
	instructions, items := responsesInput(input.Messages, input.PreviousResponseID != "")
	payload := map[string]any{
		"model":             c.config.Model,
		"input":             items,
		"max_output_tokens": c.config.Tokens,
	}
	if input.PreviousResponseID != "" {
		payload["previous_response_id"] = input.PreviousResponseID
	}
	reasoningModel := c.isReasoningModel()
	if !reasoningModel {
		c.addTemperature(payload)
	}
	if instructions != "" {
		payload["instructions"] = instructions
	}
	if c.config.JSONMode {
		payload["text"] = map[string]any{"format": map[string]any{"type": "json_schema", "name": "clai_response", "strict": true, "schema": input.responseSchema()}}
	}
	if effort := c.reasoningEffort(); effort != "" && reasoningModel {
		payload["reasoning"] = map[string]any{"effort": effort}
	}
	if len(input.Tools) > 0 {
		payload["tools"] = responsesTools(input.Tools)
		payload["tool_choice"] = "auto"
	}
	return payload
}

func (c *HTTPClient) isOpenAIModel(name string) bool {
	model := strings.ToLower(c.config.Model)
	return c.kind == OpenAI && (model == name || strings.HasPrefix(model, name+"-"))
}

// Sol and Astra reject sampling overrides and require Responses for tool calls.
// Restrict these rules to OpenAI's host. Other providers can reuse model names.
func (c *HTTPClient) isGPT62() bool {
	return c.isOpenAIModel("gpt-6.2-sol") || c.isOpenAIModel("gpt-6.2-astra")
}

func (c *HTTPClient) reasoningEffort() string {
	effort := c.config.Reasoning
	if c.isGPT62() && (effort == "none" || effort == "minimal") {
		return "low"
	}
	return effort
}

func responsesInput(messages []model.Message, continuation bool) (string, []map[string]any) {
	var instructions []string
	items := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		switch message.Role {
		case "system":
			if text := strings.TrimSpace(message.ContentText()); text != "" {
				instructions = append(instructions, text)
			}
		case "tool":
			items = append(items, map[string]any{"type": "function_call_output", "call_id": message.ToolCallID, "output": message.ContentText()})
		default:
			for _, call := range message.ToolCalls {
				items = append(items, map[string]any{"type": "function_call", "call_id": call.ID, "name": call.Function.Name, "arguments": call.Function.Arguments})
			}
			if len(message.ToolCalls) == 0 && (message.Role == "user" || message.Role == "assistant") {
				items = append(items, map[string]any{"role": message.Role, "content": message.ContentText()})
			}
		}
	}
	if continuation {
		// previous_response_id retains conversation items, but not top-level
		// instructions. Resend core policy without duplicating context items.
		items = responsesContinuationInput(messages)
	}
	return strings.Join(instructions, "\n\n"), items
}

func responsesContinuationInput(messages []model.Message) []map[string]any {
	start := 0
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == "assistant" && len(messages[index].ToolCalls) > 0 {
			start = index + 1
			break
		}
	}
	items := make([]map[string]any, 0)
	for _, message := range messages[start:] {
		if message.Role == "tool" {
			items = append(items, map[string]any{"type": "function_call_output", "call_id": message.ToolCallID, "output": message.ContentText()})
		}
	}
	return items
}

func responsesTools(tools []model.ToolDefinition) []model.ToolDefinition {
	converted := make([]model.ToolDefinition, 0, len(tools))
	for _, tool := range tools {
		function, _ := tool["function"].(map[string]any)
		if tool["type"] == "function" && function != nil {
			converted = append(converted, model.ToolDefinition{
				"type":        "function",
				"name":        function["name"],
				"description": function["description"],
				"parameters":  function["parameters"],
			})
			continue
		}
		copied := model.ToolDefinition{}
		for key, value := range tool {
			copied[key] = value
		}
		converted = append(converted, copied)
	}
	return converted
}

func (c *HTTPClient) anthropicPayload(input Request) map[string]any {
	system, messages := splitSystem(input.Messages, "assistant")
	payload := map[string]any{"model": c.config.Model, "max_tokens": c.config.Tokens, "messages": messages}
	c.addTemperature(payload)
	if system != "" {
		payload["system"] = system
	}
	if c.config.JSONMode {
		payload["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "name": "clai_response", "schema": input.responseSchema()}}
	}
	return payload
}

func (c *HTTPClient) geminiPayload(input Request) map[string]any {
	system, messages := splitSystem(input.Messages, "model")
	contents := make([]map[string]any, 0, len(messages))
	for _, message := range messages {
		contents = append(contents, map[string]any{"role": message.Role, "parts": []map[string]string{{"text": message.ContentText()}}})
	}
	generation := map[string]any{"maxOutputTokens": c.config.Tokens}
	c.addTemperature(generation)
	if c.config.JSONMode {
		generation["responseMimeType"] = "application/json"
		generation["responseJsonSchema"] = input.responseSchema()
	}
	payload := map[string]any{"contents": contents, "generationConfig": generation}
	if system != "" {
		payload["systemInstruction"] = map[string]any{"parts": []map[string]string{{"text": system}}}
	}
	return payload
}

func splitSystem(messages []model.Message, assistantRole string) (string, []model.Message) {
	var systems []string
	filtered := make([]model.Message, 0, len(messages))
	for _, message := range messages {
		if message.Role == "system" {
			systems = append(systems, message.ContentText())
			continue
		}
		if len(message.ToolCalls) > 0 {
			continue
		}
		if message.Role != "user" && message.Role != "assistant" {
			continue
		}
		if message.Role == "assistant" {
			message.Role = assistantRole
		}
		filtered = append(filtered, message)
	}
	return strings.Join(systems, "\n\n"), filtered
}

func (c *HTTPClient) parse(body []byte) (Response, error) {
	var raw map[string]any
	// Reject duplicate names before converting structured content to maps.
	if err := jsonv2.Unmarshal(body, &raw); err != nil {
		return Response{}, err
	}
	switch c.kind {
	case Anthropic:
		content, _ := raw["content"].([]any)
		var text strings.Builder
		for _, item := range content {
			if object, ok := item.(map[string]any); ok && object["type"] == "text" {
				fmt.Fprint(&text, object["text"])
			}
		}
		return Response{Text: text.String(), FinishReason: stringField(raw, "stop_reason")}, nil
	case Gemini:
		return parseGemini(raw)
	default:
		if isResponses(c.config.API) {
			return parseResponses(raw)
		}
		if isOllama(c.config.API) {
			message, _ := raw["message"].(map[string]any)
			finish := stringField(raw, "done_reason")
			if raw["done"] == false {
				finish = "incomplete"
			}
			return Response{Text: contentString(message["content"]), FinishReason: finish, ToolCalls: parseToolCalls(message["tool_calls"])}, nil
		}
		choices, _ := raw["choices"].([]any)
		if len(choices) == 0 {
			return Response{}, errors.New("API returned no choices")
		}
		choice, _ := choices[0].(map[string]any)
		message, _ := choice["message"].(map[string]any)
		return Response{Text: contentString(message["content"]), FinishReason: stringField(choice, "finish_reason"), ToolCalls: parseToolCalls(message["tool_calls"])}, nil
	}
}

func parseResponses(raw map[string]any) (Response, error) {
	output, _ := raw["output"].([]any)
	if len(output) == 0 {
		return Response{}, errors.New("API returned no output")
	}
	var text strings.Builder
	var calls []model.ToolCall
	finish := stringField(raw, "status")
	for index, item := range output {
		object, _ := item.(map[string]any)
		if object["type"] == "message" || object["type"] == "function_call" {
			if status := stringField(object, "status"); status != "" && status != "completed" && (finish == "" || finish == "completed") {
				finish = "incomplete"
			}
		}
		switch object["type"] {
		case "message":
			content, _ := object["content"].([]any)
			for _, part := range content {
				partObject, _ := part.(map[string]any)
				if partObject["type"] == "output_text" || partObject["type"] == "text" {
					fmt.Fprint(&text, contentString(partObject["text"]))
				}
			}
		case "function_call":
			id := contentString(object["call_id"])
			if id == "" {
				id = contentString(object["id"])
			}
			if id == "" {
				id = fmt.Sprintf("response_tool_call_%d", index)
			}
			calls = append(calls, model.ToolCall{ID: id, Type: "function", Function: model.FunctionCall{Name: contentString(object["name"]), Arguments: contentString(object["arguments"])}})
		}
	}
	if details, ok := raw["incomplete_details"].(map[string]any); finish == "incomplete" && ok && details["reason"] == "max_output_tokens" {
		finish = "length"
	}
	// Preserve an incomplete or failed status even if the response contains
	// partial tool calls. Agent mode checks it before requesting file access.
	if len(calls) > 0 && (finish == "" || finish == "completed") {
		finish = "tool_calls"
	}
	return Response{ID: stringField(raw, "id"), Text: text.String(), FinishReason: finish, ToolCalls: calls}, nil
}

func parseGemini(raw map[string]any) (Response, error) {
	candidates, _ := raw["candidates"].([]any)
	if len(candidates) == 0 {
		return Response{}, errors.New("API returned no candidates")
	}
	candidate, _ := candidates[0].(map[string]any)
	content, _ := candidate["content"].(map[string]any)
	parts, _ := content["parts"].([]any)
	var text strings.Builder
	for _, part := range parts {
		if object, ok := part.(map[string]any); ok {
			fmt.Fprint(&text, object["text"])
		}
	}
	return Response{Text: text.String(), FinishReason: stringField(candidate, "finishReason")}, nil
}

func parseToolCalls(value any) []model.ToolCall {
	items, _ := value.([]any)
	calls := make([]model.ToolCall, 0, len(items))
	for index, item := range items {
		object, _ := item.(map[string]any)
		function, _ := object["function"].(map[string]any)
		if function == nil {
			continue
		}
		arguments := contentString(function["arguments"])
		id := contentString(object["id"])
		if id == "" {
			id = fmt.Sprintf("ollama_tool_call_%d", index)
		}
		calls = append(calls, model.ToolCall{ID: id, Type: "function", Function: model.FunctionCall{Name: contentString(function["name"]), Arguments: arguments}})
	}
	return calls
}

func contentString(value any) string {
	if value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	b, _ := json.Marshal(value)
	return string(b)
}

func stringField(value map[string]any, key string) string {
	text, _ := value[key].(string)
	return text
}

func extractError(body []byte) string {
	var value map[string]any
	if json.Unmarshal(body, &value) != nil {
		return ""
	}
	if object, ok := value["error"].(map[string]any); ok {
		return contentString(object["message"])
	}
	return contentString(value["error"])
}

func geminiEndpoint(endpoint, selectedModel string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	path := parsed.Path
	if marker := strings.Index(path, "/models/"); marker >= 0 {
		action := strings.Index(path[marker+8:], ":")
		if action >= 0 {
			action += marker + 8
			path = path[:marker+8] + selectedModel + path[action:]
			parsed.Path = path
			return parsed.String()
		}
	}
	parsed.Path = strings.TrimSuffix(path, "/") + "/models/" + selectedModel + ":generateContent"
	return parsed.String()
}

func isCompletions(endpoint string) bool {
	return strings.Contains(endpoint, "/completions")
}

func isResponses(endpoint string) bool {
	return strings.Contains(endpoint, "/responses")
}

func isOllama(endpoint string) bool {
	return strings.Contains(endpoint, "/api/chat")
}

func (c *HTTPClient) isReasoningModel() bool {
	name := strings.ToLower(c.config.Model)
	return strings.HasPrefix(name, "o") || strings.HasPrefix(name, "gpt-5") || strings.HasPrefix(name, "codex") ||
		c.isOpenAIModel("gpt-6-luna") || c.isGPT62()
}

func (input Request) responseSchema() map[string]any {
	properties := map[string]any{
		"cmd":       map[string]any{"type": "string", "description": "Shell command to run. Use an empty string if no command should be suggested."},
		"info":      map[string]any{"type": "string", "description": "Short explanation of the answer or command."},
		"risk":      map[string]any{"type": "string", "enum": []string{model.RiskNone, model.RiskReversible, model.RiskDanger}},
		"variables": map[string]any{"type": "array", "items": map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"name": map[string]any{"type": "string"}, "prompt": map[string]any{"type": "string"}}, "required": []string{"name", "prompt"}}},
	}
	required := []string{"cmd", "info", "risk", "variables"}
	if input.AllowAgentOffer {
		properties["needs_agent"] = map[string]any{"type": "boolean", "description": "Offer one agent task only for actions requiring multiple dependent steps. Leave cmd empty when true."}
		required = append(required, "needs_agent")
	}
	return map[string]any{"type": "object", "additionalProperties": false, "properties": properties, "required": required}
}
