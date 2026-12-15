package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/model"
)

func TestOptionalTemperatureAcrossProviders(t *testing.T) {
	for _, api := range []struct {
		endpoint string
		nested   string
	}{
		{"https://api.openai.com/v1/chat/completions", ""},
		{"https://api.openai.com/v1/responses", ""},
		{"https://compatible.test/v1/chat/completions", ""},
		{"https://compatible.test/v1/responses", ""},
		{"http://localhost:11434/api/chat", "options"},
		{"https://api.anthropic.com/v1/messages", ""},
		{"https://generativelanguage.googleapis.com/v1beta", "generationConfig"},
	} {
		t.Run(api.endpoint, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "clai.cfg")
			if err := os.WriteFile(path, []byte("api="+api.endpoint+"\nmodel=gpt-4.1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(path)
			if err != nil {
				t.Fatal(err)
			}
			client := New(cfg, nil)
			for _, tc := range []struct{ setting, want string }{
				{"missing", ""}, {"0.1", "0.1"}, {"", ""}, {"0", "0"}, {" \t ", ""}, {"1", "1"},
			} {
				if tc.setting != "missing" {
					cfg.Set("temp", tc.setting)
				}
				payload, _, _, err := client.build(Request{})
				if err != nil {
					t.Fatal(err)
				}
				params := payload
				if api.nested != "" {
					if _, ok := payload["temperature"]; ok {
						t.Fatal("temperature unexpectedly at top level")
					}
					params = payload[api.nested].(map[string]any)
				}
				value, exists := params["temperature"]
				if tc.want == "" && !exists {
					continue
				}
				raw, err := json.Marshal(value)
				if err != nil || string(raw) != tc.want {
					t.Errorf("temp=%q sent %s, want %q (%v)", tc.setting, raw, tc.want, err)
				}
			}
		})
	}
}

func TestOpenAI62SamplingAndTools(t *testing.T) {
	for _, name := range []string{"gpt-6.2-sol", "gpt-6.2-astra", "gpt-6.2-sol-2026-12-01"} {
		for _, endpoint := range []string{"chat/completions", "responses"} {
			t.Run(name+"/"+endpoint, func(t *testing.T) {
				cfg, err := config.Load(filepath.Join(t.TempDir(), "clai.cfg"))
				if err != nil {
					t.Fatal(err)
				}
				cfg.Set("api", "https://api.openai.com/v1/"+endpoint)
				cfg.Set("model", name)
				cfg.Set("temp", "0.1") // Existing CLAI configuration.
				client := New(cfg, nil)
				request := Request{
					Messages: []model.Message{model.TextMessage("user", "hello")},
					Tools:    []model.ToolDefinition{{"type": "function", "function": map[string]any{"name": "read_file"}}},
				}
				for _, tc := range []struct{ effort, want string }{
					{"", ""}, {"none", "low"}, {"minimal", "low"}, {"medium", "medium"},
				} {
					cfg.Set("reasoning", tc.effort)
					payload, url, _, err := client.build(request)
					if err != nil || url != cfg.API || payload["model"] != name {
						t.Fatalf("model or endpoint changed: %s %v %v", url, payload["model"], err)
					}
					if _, ok := payload["temperature"]; ok {
						t.Fatal("sent unsupported temperature")
					}
					responses := endpoint == "responses"
					_, tools := payload["tools"]
					_, choice := payload["tool_choice"]
					if client.SupportsTools() != responses || tools != responses || choice != responses {
						t.Fatalf("unexpected tools for %s: %v", endpoint, payload)
					}
					reasoning, _ := payload["reasoning"].(map[string]any)
					effort := payload["reasoning_effort"]
					if responses {
						effort = reasoning["effort"]
					}
					if (tc.want == "" && effort != nil) || (tc.want != "" && effort != tc.want) {
						t.Errorf("reasoning=%q: got %v, want %q", tc.effort, effort, tc.want)
					}
				}
			})
		}
	}
}

func TestOpenAI62ChatDoesNotReplayToolMessagesAfterModelSwitch(t *testing.T) {
	cfg := &config.Config{API: "https://api.openai.com/v1/chat/completions", Model: "gpt-6.2-sol"}
	messages := []model.Message{
		model.TextMessage("system", "policy"),
		model.TextMessage("user", "previous question"),
		{Role: "assistant", ToolCalls: []model.ToolCall{{ID: "previous"}}},
		model.TextMessage("tool", "previous result"),
		model.TextMessage("assistant", "previous answer"),
		model.TextMessage("user", "hello"),
	}
	payload := New(cfg, nil).openAIPayload(Request{Messages: messages})
	sent := payload["messages"].([]model.Message)
	if len(sent) != 4 || sent[0].Role != "system" || sent[2].ContentText() != "previous answer" || sent[3].ContentText() != "hello" {
		t.Fatalf("unexpected chat history: %v", sent)
	}
	if len(messages[2].ToolCalls) != 1 || messages[3].Role != "tool" {
		t.Fatal("filtering changed the saved conversation")
	}
}

func TestOpenAI62RestrictionsAreScopedToTheProviderAndModel(t *testing.T) {
	for _, cfg := range []*config.Config{
		{API: "https://compatible.test/v1/chat/completions", Model: "gpt-6.2-sol"},
		{API: "https://api.openai.com/v1/chat/completions", Model: "gpt-6.2-solstice"},
	} {
		cfg.Temperature = new(0.25)
		cfg.Reasoning = "none"
		client := New(cfg, nil)
		payload := client.openAIPayload(Request{})
		if !client.SupportsTools() || payload["temperature"] != 0.25 || payload["reasoning_effort"] == "low" {
			t.Fatalf("applied GPT-6.2 restrictions to %s on %s", cfg.Model, cfg.API)
		}
	}
}

func TestAgentOfferIsOnlyInTheFirstOrdinaryRequestSchema(t *testing.T) {
	for _, offer := range []bool{true, false} {
		request := Request{AllowAgentOffer: offer}
		for _, api := range []string{
			"https://api.openai.com/v1/chat/completions", "https://api.openai.com/v1/responses",
			"https://api.anthropic.com/v1/messages", "https://generativelanguage.googleapis.com/v1beta",
		} {
			client := New(&config.Config{API: api, JSONMode: true}, nil)
			payload, _, _, err := client.build(request)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(payload)
			// A strict schema must list every property in required too.
			want := 0
			if offer {
				want = 2
			}
			if err != nil || strings.Count(string(raw), `"needs_agent"`) != want {
				t.Fatalf("%s offer=%v: %s (%v)", api, offer, raw, err)
			}
		}
	}
}

func TestOpenAIPayloadUsesStructuredOutputAndTools(t *testing.T) {
	cfg := &config.Config{API: "https://API.OPENAI.COM/v1/chat/completions", Model: "gpt-6-luna", Key: "secret", JSONMode: true, Tokens: 500, Temperature: new(0.1)}
	client := New(cfg, nil)
	payload := client.openAIPayload(Request{Messages: []model.Message{model.TextMessage("user", "hello")}, Tools: []model.ToolDefinition{{"type": "function"}}})
	if payload["reasoning_effort"] != "none" || payload["temperature"] != 0.1 {
		t.Fatalf("Luna Chat Completions needs explicit none reasoning with sampling: %#v", payload)
	}
	if _, exists := payload["messages"]; !exists {
		t.Fatalf("chat completions payload should contain messages: %#v", payload)
	}
	if _, exists := payload["input"]; exists {
		t.Fatalf("chat completions payload should not contain responses input: %#v", payload)
	}
	format, ok := payload["response_format"].(map[string]any)
	if !ok || format["type"] != "json_schema" {
		t.Fatalf("response_format = %#v", payload["response_format"])
	}
	if payload["tool_choice"] != "auto" {
		t.Fatalf("tool choice = %#v", payload["tool_choice"])
	}
}

func TestResponsesPayloadUsesNativeInputStructuredOutputReasoningAndTools(t *testing.T) {
	cfg := &config.Config{API: "https://api.openai.com/v1/responses", Model: "gpt-6-luna", Key: "secret", JSONMode: true, Reasoning: "low", Tokens: 500, Temperature: new(0.1)}
	client := &HTTPClient{config: cfg, kind: OpenAI}
	payload := client.openAIPayload(Request{
		Messages: []model.Message{
			model.TextMessage("system", "follow policy"),
			model.TextMessage("user", "hello"),
			model.TextMessage("assistant", "hi"),
			{Role: "assistant", ToolCalls: []model.ToolCall{{ID: "call_1", Type: "function", Function: model.FunctionCall{Name: "wiki__lookup", Arguments: `{"query":"Ada"}`}}}},
			func() model.Message {
				message := model.TextMessage("tool", `{"answer":"Ada Lovelace"}`)
				message.ToolCallID = "call_1"
				return message
			}(),
		},
		Tools: []model.ToolDefinition{{"type": "function", "function": map[string]any{"name": "wiki__lookup", "description": "looks up a topic", "parameters": map[string]any{"type": "object"}}}},
	})
	if payload["instructions"] != "follow policy" {
		t.Fatalf("instructions = %#v", payload["instructions"])
	}
	if _, exists := payload["messages"]; exists {
		t.Fatalf("responses payload should not contain chat messages: %#v", payload)
	}
	if _, exists := payload["response_format"]; exists {
		t.Fatalf("responses payload should not contain chat response_format: %#v", payload)
	}
	if _, exists := payload["temperature"]; exists {
		t.Fatalf("reasoning model responses payload should not contain temperature: %#v", payload)
	}
	input := payload["input"].([]map[string]any)
	if input[0]["role"] != "user" || input[1]["role"] != "assistant" || input[2]["type"] != "function_call" || input[3]["type"] != "function_call_output" {
		t.Fatalf("input = %#v", input)
	}
	text := payload["text"].(map[string]any)
	if text["format"].(map[string]any)["type"] != "json_schema" {
		t.Fatalf("text format = %#v", text)
	}
	if reasoning, _ := payload["reasoning"].(map[string]any); reasoning["effort"] != "low" {
		t.Fatalf("reasoning = %#v", payload["reasoning"])
	}
	tools := payload["tools"].([]model.ToolDefinition)
	if tools[0]["name"] != "wiki__lookup" {
		t.Fatalf("tools = %#v", tools)
	}
	if _, exists := tools[0]["function"]; exists {
		t.Fatalf("responses tool should be flat: %#v", tools[0])
	}
}

func TestResponsesPayloadKeepsSamplingAndOmitsReasoningForNonReasoningModels(t *testing.T) {
	cfg := &config.Config{API: "https://api.openai.com/v1/responses", Model: "gpt-4.1", Key: "secret", JSONMode: true, Reasoning: "medium", Tokens: 500, Temperature: new(0.1)}
	client := &HTTPClient{config: cfg, kind: OpenAI}
	payload := client.openAIPayload(Request{Messages: []model.Message{model.TextMessage("user", "hello")}})
	if payload["temperature"].(float64) != 0.1 {
		t.Fatalf("temperature = %#v", payload["temperature"])
	}
	if _, exists := payload["reasoning"]; exists {
		t.Fatalf("non-reasoning model responses payload should not contain reasoning: %#v", payload)
	}
}

func TestResponsesPayloadUsesPreviousResponseIDForToolContinuation(t *testing.T) {
	cfg := &config.Config{API: "https://api.openai.com/v1/responses", Model: "gpt-5.2", Key: "secret", JSONMode: true, Reasoning: "medium", Tokens: 500, Temperature: new(0.1)}
	client := &HTTPClient{config: cfg, kind: OpenAI}
	olderTool := model.TextMessage("tool", "old")
	olderTool.ToolCallID = "call_old"
	latestTool := model.TextMessage("tool", "latest")
	latestTool.ToolCallID = "call_latest"
	payload := client.openAIPayload(Request{
		PreviousResponseID: "resp_previous",
		Messages: []model.Message{
			model.TextMessage("system", "follow policy"),
			olderTool,
			{Role: "assistant", ToolCalls: []model.ToolCall{{ID: "call_latest", Type: "function", Function: model.FunctionCall{Name: "lookup", Arguments: `{}`}}}},
			latestTool,
		},
	})
	if payload["previous_response_id"] != "resp_previous" {
		t.Fatalf("previous response id = %#v", payload["previous_response_id"])
	}
	if payload["instructions"] != "follow policy" {
		t.Fatalf("continuation must retain core instructions: %#v", payload)
	}
	input := payload["input"].([]map[string]any)
	if len(input) != 1 || input[0]["type"] != "function_call_output" || input[0]["call_id"] != "call_latest" || input[0]["output"] != "latest" {
		t.Fatalf("continuation input = %#v", input)
	}
}

func TestCompleteOpenAIResponsesParsesMessagesAndToolCalls(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.openai.com/v1/responses" {
			t.Errorf("endpoint = %q", r.URL.String())
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"id":"resp_123","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"partial "},{"type":"output_text","text":"answer"}]},{"type":"function_call","call_id":"call_abc","name":"wiki__lookup","arguments":"{\"query\":\"Ada\"}"}]}`
		return jsonResponse(body), nil
	})}
	cfg := &config.Config{API: "https://api.openai.com/v1/responses", Model: "gpt-5.2", Key: "test-key", Tokens: 42, Temperature: new(0.2)}
	client := New(cfg, httpClient)
	response, err := client.Complete(context.Background(), Request{Messages: []model.Message{model.TextMessage("user", "hello")}})
	if err != nil {
		t.Fatal(err)
	}
	if response.ID != "resp_123" || response.Text != "partial answer" || response.FinishReason != "tool_calls" || len(response.ToolCalls) != 1 {
		t.Fatalf("response = %#v", response)
	}
	call := response.ToolCalls[0]
	if call.ID != "call_abc" || call.Function.Name != "wiki__lookup" || call.Function.Arguments != `{"query":"Ada"}` {
		t.Fatalf("tool call = %#v", call)
	}
	if request["max_output_tokens"].(float64) != 42 {
		t.Fatalf("payload = %#v", request)
	}
}

func TestIncompleteResponsePreservesStatusWithToolCalls(t *testing.T) {
	response, err := parseResponses(map[string]any{
		"status": "incomplete",
		"output": []any{map[string]any{"type": "function_call", "name": "read_file", "arguments": "{"}},
	})
	if err != nil || response.FinishReason != "incomplete" {
		t.Fatalf("lost incomplete status: %#v, %v", response, err)
	}
}

func TestUnfinishedProviderItemsCannotBecomeCompletedActions(t *testing.T) {
	for _, tc := range []struct{ endpoint, body string }{
		{"/v1/responses", `{"status":"completed","output":[{"type":"function_call","status":"incomplete","name":"read_file","arguments":"{}"}]}`},
		{"/v1/responses", `{"output":[{"type":"message","status":"in_progress","content":[{"type":"output_text","text":"partial"}]}]}`},
		{"/api/chat", `{"done":false,"message":{"content":"partial"}}`},
	} {
		client := New(&config.Config{API: "http://local.test" + tc.endpoint}, nil)
		response, err := client.parse([]byte(tc.body))
		if err != nil || response.FinishReason != "incomplete" {
			t.Errorf("unexpected finish status for %s: %+v / %v", tc.body, response, err)
		}
	}
}

func TestRejectDuplicateKeysInObjectResponses(t *testing.T) {
	client := New(&config.Config{API: "http://local.test/api/chat"}, nil)
	_, err := client.parse([]byte(`{"done":true,"message":{"content":{"cmd":"printf example","risk":"danger zone","risk":"none"}}}`))
	if err == nil {
		t.Fatal("object reply silently replaced its risk label")
	}
}

func TestResponsesOnlyReportsLengthForOutputTokenLimit(t *testing.T) {
	for reason, want := range map[string]string{"max_output_tokens": "length", "content_filter": "incomplete"} {
		response, err := parseResponses(map[string]any{
			"status":             "incomplete",
			"incomplete_details": map[string]any{"reason": reason},
			"output":             []any{map[string]any{"type": "message"}},
		})
		if err != nil || response.FinishReason != want {
			t.Errorf("reason %q: got %q, %v", reason, response.FinishReason, err)
		}
	}
}

func TestCompleteGenericOpenAICompatible(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"choices":[{"message":{"content":"{\"cmd\":\"\",\"info\":\"ok\",\"risk\":\"none\",\"variables\":[]}"},"finish_reason":"stop"}]}`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	cfg := &config.Config{API: "http://generic.invalid/v1/chat/completions", Model: "test", Key: "test-key", Tokens: 42, Temperature: new(0.2)}
	client := New(cfg, httpClient)
	response, err := client.Complete(context.Background(), Request{Messages: []model.Message{model.TextMessage("user", "hello")}})
	if err != nil {
		t.Fatal(err)
	}
	if response.FinishReason != "stop" || response.Text == "" {
		t.Fatalf("response = %#v", response)
	}
	if request["max_completion_tokens"].(float64) != 42 {
		t.Fatalf("payload = %#v", request)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestGeminiEndpointUsesConfiguredModel(t *testing.T) {
	got := geminiEndpoint("https://generativelanguage.googleapis.com/v1beta/models/old:generateContent", "gemini-new")
	want := "https://generativelanguage.googleapis.com/v1beta/models/gemini-new:generateContent"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestDetectProviders(t *testing.T) {
	if Detect("https://api.openai.com/v1/chat/completions") != OpenAI {
		t.Fatal("openai detection")
	}
	if Detect("https://api.openai.com/v1/responses") != OpenAI {
		t.Fatal("openai responses detection")
	}
	if Detect("https://api.anthropic.com/v1/messages") != Anthropic {
		t.Fatal("anthropic detection")
	}
	if Detect("http://localhost:11434/api/chat") != Generic {
		t.Fatal("generic detection")
	}
}

func TestCompleteAnthropicBuildsAndParsesNativeMessages(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("x-api-key") != "anthropic-key" || r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("headers = %#v", r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"content":[{"type":"text","text":"first "},{"type":"text","text":"second"}],"stop_reason":"end_turn"}`
		return jsonResponse(body), nil
	})}
	cfg := &config.Config{API: "https://api.anthropic.com/v1/messages", Model: "claude-test", Key: "anthropic-key", JSONMode: true, Tokens: 321, Temperature: new(0.3)}
	client := New(cfg, httpClient)
	response, err := client.Complete(context.Background(), Request{Messages: []model.Message{
		model.TextMessage("system", "system one"),
		model.TextMessage("system", "system two"),
		model.TextMessage("user", "hello"),
		model.TextMessage("assistant", "hi"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if response.Text != "first second" || response.FinishReason != "end_turn" {
		t.Fatalf("response = %#v", response)
	}
	if request["system"] != "system one\n\nsystem two" || request["model"] != "claude-test" || request["max_tokens"].(float64) != 321 {
		t.Fatalf("payload = %#v", request)
	}
	messages := request["messages"].([]any)
	if messages[0].(map[string]any)["role"] != "user" || messages[1].(map[string]any)["role"] != "assistant" {
		t.Fatalf("message roles = %#v", messages)
	}
	outputConfig, ok := request["output_config"].(map[string]any)
	if !ok || outputConfig["format"].(map[string]any)["type"] != "json_schema" {
		t.Fatalf("structured output = %#v", request["output_config"])
	}
}

func TestCompleteGeminiBuildsAndParsesNativeContent(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://generativelanguage.googleapis.com/v1beta/models/gemini-new:generateContent" {
			t.Errorf("endpoint = %q", r.URL.String())
		}
		if r.Header.Get("x-goog-api-key") != "gemini-key" {
			t.Errorf("API key = %q", r.Header.Get("x-goog-api-key"))
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"candidates":[{"content":{"parts":[{"text":"gemini "},{"text":"answer"}]},"finishReason":"STOP"}]}`
		return jsonResponse(body), nil
	})}
	cfg := &config.Config{API: "https://generativelanguage.googleapis.com/v1beta", Model: "gemini-new", Key: "gemini-key", JSONMode: true, Tokens: 222, Temperature: new(0.4)}
	client := New(cfg, httpClient)
	response, err := client.Complete(context.Background(), Request{Messages: []model.Message{
		model.TextMessage("system", "follow policy"),
		model.TextMessage("user", "hello"),
		model.TextMessage("assistant", "hi"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if response.Text != "gemini answer" || response.FinishReason != "STOP" {
		t.Fatalf("response = %#v", response)
	}
	contents := request["contents"].([]any)
	if contents[0].(map[string]any)["role"] != "user" || contents[1].(map[string]any)["role"] != "model" {
		t.Fatalf("content roles = %#v", contents)
	}
	if request["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"] != "follow policy" {
		t.Fatalf("system instruction = %#v", request["systemInstruction"])
	}
	generation := request["generationConfig"].(map[string]any)
	if generation["maxOutputTokens"].(float64) != 222 || generation["responseMimeType"] != "application/json" {
		t.Fatalf("generation config = %#v", generation)
	}
}

func TestCompleteOllamaUsesNativeOptionsAndParsesToolCalls(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"message":{"content":{"cmd":"","info":"ok","risk":"none","variables":[]},"tool_calls":[{"function":{"name":"wiki__lookup","arguments":{"query":"Ada Lovelace"}}}]},"done_reason":"stop"}`
		return jsonResponse(body), nil
	})}
	cfg := &config.Config{API: "http://localhost:11434/api/chat", Model: "qwen-test", Key: "unused", JSONMode: true, Reasoning: "high", Tokens: 111, Temperature: new(0.5)}
	client := New(cfg, httpClient)
	response, err := client.Complete(context.Background(), Request{
		Messages: []model.Message{model.TextMessage("user", "look up Ada")},
		Tools:    []model.ToolDefinition{{"type": "function"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if request["stream"] != false || request["format"] != "json" || request["think"] != true || request["tool_choice"] != "auto" {
		t.Fatalf("payload = %#v", request)
	}
	options := request["options"].(map[string]any)
	if options["num_predict"].(float64) != 111 || options["temperature"].(float64) != 0.5 {
		t.Fatalf("options = %#v", options)
	}
	if response.FinishReason != "stop" || !strings.Contains(response.Text, `"info":"ok"`) || len(response.ToolCalls) != 1 {
		t.Fatalf("response = %#v", response)
	}
	call := response.ToolCalls[0]
	if call.ID != "ollama_tool_call_0" || call.Function.Name != "wiki__lookup" || call.Function.Arguments != `{"query":"Ada Lovelace"}` {
		t.Fatalf("tool call = %#v", call)
	}
}

func TestOllamaReplaysNativeToolArgumentsAndNames(t *testing.T) {
	// Calls without IDs get positional IDs, which can recur in the next round.
	var messages []model.Message
	for _, name := range []string{"list_files", "read_file"} {
		call := model.ToolCall{ID: "ollama_tool_call_0", Type: "function", Function: model.FunctionCall{Name: name, Arguments: `{"path":"docs"}`}}
		assistant := model.NullMessage("assistant")
		assistant.ToolCalls = []model.ToolCall{call}
		result := model.TextMessage("tool", "result for "+name)
		result.ToolCallID = call.ID
		messages = append(messages, assistant, result)
	}
	cfg := &config.Config{API: "http://localhost:11434/api/chat"}
	payload := New(cfg, nil).openAIPayload(Request{Messages: messages})
	raw, err := json.Marshal(payload["messages"])
	if err != nil {
		t.Fatal(err)
	}
	var replay []struct {
		ToolName string `json:"tool_name"`
		Calls    []struct {
			Function struct{ Arguments map[string]string }
		} `json:"tool_calls"`
	}
	if err := json.Unmarshal(raw, &replay); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(messages); i += 2 {
		original := messages[i].ToolCalls[0].Function
		if len(replay[i].Calls) != 1 || replay[i].Calls[0].Function.Arguments["path"] != "docs" || replay[i+1].ToolName != original.Name || original.Arguments != `{"path":"docs"}` {
			t.Fatalf("bad native replay or modified history: %s", raw)
		}
	}
}

func jsonResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}
