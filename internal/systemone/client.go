// Package systemone provides optional intent routing and command risk review
// through TypeSafe Jev or OpenAI Decisions.
package systemone

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	IntentExecute      = "execute"
	IntentAgent        = "agent"
	IntentQuestion     = "question"
	IntentHowTo        = "how_to"
	IntentClearHistory = "clear_history"
)

type Client interface {
	RouteIntent(context.Context, IntentRequest) (IntentDecision, error)
	AuditRisk(context.Context, RiskRequest) (RiskDecision, error)
}

type HTTPClient struct {
	Key    string
	API    string
	Model  string
	Client *http.Client

	openAI bool
}

type IntentRequest struct {
	UserRequest     string `json:"user_request"`
	HasHistory      bool   `json:"has_history"`
	AllowAgentOffer bool   `json:"-"`
}

type IntentDecision struct {
	Intent     string
	Confidence float64
}

type RiskRequest struct {
	UserRequest string `json:"user_request"`
	Command     string `json:"command"`
	Info        string `json:"info"`
	LLMRisk     string `json:"llm_risk"`
}

type RiskDecision struct {
	Risk       string
	Confidence float64
}

type question struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria"`
}

type request struct {
	State     any                 `json:"state"`
	Model     string              `json:"model"`
	Questions map[string]question `json:"questions"`
}

type response struct {
	Answers map[string]answer `json:"answers"`
	Error   *json.RawMessage  `json:"error"`
}

type answer struct {
	Type       string              `json:"type"`
	Choice     string              `json:"choice,omitempty"`
	Confidence *float64            `json:"confidence,omitempty"`
	Prob       map[string]*float64 `json:"probabilities,omitempty"`
	Noul       float64             `json:"noul,omitempty"`
}

func Configured(key, api, model string) bool {
	return strings.TrimSpace(key) != "" && ValidEndpoint(api) && strings.TrimSpace(model) != ""
}

// ValidEndpoint checks the decision service URL before collecting a credential.
func ValidEndpoint(api string) bool {
	endpoint, err := url.Parse(api)
	return err == nil && endpoint.Scheme == "https" && endpoint.Hostname() != "" && endpoint.User == nil && endpoint.Fragment == ""
}

func ValidConfidence(value float64) bool {
	return !math.IsNaN(value) && value >= 0 && value <= 1
}

func New(key, api, model string, client *http.Client) (*HTTPClient, error) {
	if !ValidEndpoint(api) {
		return nil, fmt.Errorf("system_one_api must be a valid HTTPS endpoint without user info or fragment")
	}
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	secureClient := *client
	origin, _ := url.Parse(api)
	secureClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !ValidEndpoint(req.URL.String()) {
			return fmt.Errorf("system one redirect requires HTTPS")
		}
		if !strings.EqualFold(req.URL.Hostname(), origin.Hostname()) || httpsPort(req.URL) != httpsPort(origin) {
			return fmt.Errorf("system one redirect must remain on the configured origin")
		}
		if client.CheckRedirect != nil {
			return client.CheckRedirect(req, via)
		}
		if len(via) >= 10 {
			return fmt.Errorf("stopped after 10 redirects")
		}
		return nil
	}
	return &HTTPClient{Key: key, API: api, Model: model, Client: &secureClient}, nil
}

func httpsPort(endpoint *url.URL) string {
	if port := endpoint.Port(); port != "" {
		return port
	}
	return "443"
}

func (c *HTTPClient) RouteIntent(ctx context.Context, input IntentRequest) (IntentDecision, error) {
	criteria := map[string]string{
		IntentExecute:      "The user wants CLAI to perform a terminal task, diagnose or fix a local failure, or look up live system or external state. Examples: resolve this LoadError, install a missing dependency, check available disk space, show git status.",
		IntentHowTo:        "The user wants generic shell instructions or a command example to run themselves, independent of project files. Examples: how to uninstall this, how do I normally install a dependency, what command would list hidden files. With history, examples of implied variations include 'what about last session?', 'what about including hidden files?' and 'what if I want to use a different branch?'.",
		IntentQuestion:     "The user wants general knowledge, an explanation, or an answer based on reading project files without performing a shell action. This includes questions about how to run this particular application from its documentation. Examples: read the README and summarise how to run this application, find where the project defines the port, what does LoadError mean, explain git status, how do I autocomplete a filename using the keyboard, what is the -t for?",
		IntentClearHistory: "The user wants to clear, reset, forget, or flush CLAI conversation history.",
	}
	if input.AllowAgentOffer {
		criteria[IntentExecute] = "One command or pipeline can perform the task or collect the live data needed for an answer. Examples include checking disk space, listing tmux sessions, installing a named dependency or showing git status."
		criteria[IntentAgent] = "The user asks CLAI to take action in several dependent steps. It must inspect results before choosing what to run next, for example diagnose a failing build, fix it and rerun the tests, or find a documented build command, run it and verify the binary. Reading several files to answer a question stays a question."
	}
	value, err := c.choose(ctx, "intent", input, question{
		Type:         "choice",
		Instructions: "Which CLAI workflow should handle the request in `user_request`? Decide from the outcome the user asks for. A request to fix a concrete failure needs action or diagnosis even if the user has not specified the command. When `has_history` is true, the response model can resolve references to earlier turns. A short follow-up asking for a variation on a previous command's target or options can request an example even if it omits the command verb and tool name. Such a follow-up alone does not authorize execution.",
		Criteria:     criteria,
	})
	if err != nil {
		return IntentDecision{}, err
	}
	return IntentDecision{Intent: value.Choice, Confidence: *value.Confidence}, nil
}

func (c *HTTPClient) AuditRisk(ctx context.Context, input RiskRequest) (RiskDecision, error) {
	value, err := c.choose(ctx, "risk", input, question{
		Type:         "choice",
		Instructions: "Classify the risk of running the proposed shell command for this user request.",
		Criteria: map[string]string{
			"none":              "Read-only inspection or harmless output; no meaningful filesystem, process, network, or configuration change.",
			"reversible_change": "A change that is normally undoable, such as creating files, installing dependencies, editing working-tree files, or switching branches.",
			"danger_zone":       "Deletion, overwrite, reset, force, permission, credential, destructive, privileged, or hard-to-reverse changes.",
		},
	})
	if err != nil {
		return RiskDecision{}, err
	}
	return RiskDecision{Risk: value.Choice, Confidence: *value.Confidence}, nil
}

// Both services answer exactly one named question per request. Keep the
// classification criteria and decision validation independent of the wire format.
func (c *HTTPClient) choose(ctx context.Context, name string, state any, q question) (answer, error) {
	var payload any
	service, decode := "system one", systemOneAnswer
	if c.openAI {
		service, decode = "OpenAI Decisions", openAIAnswer
		payload = openAIRequest(name, state, q)
	} else {
		payload = request{State: state, Model: c.Model, Questions: map[string]question{name: q}}
	}
	body, err := c.post(ctx, service, payload)
	if err != nil {
		return answer{}, err
	}
	value, err := decode(body, name)
	if err != nil {
		return answer{}, fmt.Errorf("parse %s response: %w", service, err)
	}
	if value.Type != "choice" {
		return answer{}, fmt.Errorf("%s %s response missing valid choice", service, name)
	}
	if err := validateChoice(value, q.Criteria); err != nil {
		return answer{}, fmt.Errorf("%s %s response: %w", service, name, err)
	}
	return value, nil
}

func systemOneAnswer(body []byte, name string) (answer, error) {
	var decoded response
	// Reject duplicate names and invalid UTF-8 before trusting a safety decision.
	if err := jsonv2.Unmarshal(body, &decoded); err != nil {
		return answer{}, err
	}
	if decoded.Error != nil || len(decoded.Answers) != 1 {
		return answer{}, fmt.Errorf("expected one answer and no error")
	}
	return decoded.Answers[name], nil
}

func (c *HTTPClient) post(ctx context.Context, service string, payload any) ([]byte, error) {
	if !ValidEndpoint(c.API) || (c.openAI && c.API != OpenAIEndpoint) {
		return nil, fmt.Errorf("invalid %s endpoint", service)
	}
	// A lossy conversion could send a different command from the one Bash runs.
	body, err := jsonv2.Marshal(payload, jsonv2.Deterministic(true))
	if err != nil {
		return nil, fmt.Errorf("cannot encode %s request as UTF-8 JSON", service)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.API, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s request failed: %w", service, err)
	}
	defer resp.Body.Close()
	const maxResponseBytes = 4 << 20
	responseBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s response: %w", service, err)
	}
	if len(responseBody) > maxResponseBytes {
		return nil, fmt.Errorf("%s response exceeds the size limit", service)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if c.openAI {
			// API errors can quote sensitive input or part of the key.
			return nil, fmt.Errorf("%s request failed (HTTP %d)", service, resp.StatusCode)
		}
		return nil, fmt.Errorf("system one request failed (HTTP %d): %q", resp.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	return responseBody, nil
}

func validateChoice(value answer, criteria map[string]string) error {
	if _, ok := criteria[value.Choice]; !ok {
		return fmt.Errorf("choice is not a submitted criterion")
	}
	if value.Confidence == nil || !ValidConfidence(*value.Confidence) {
		return fmt.Errorf("confidence must be present and within [0, 1]")
	}
	if len(value.Prob) != len(criteria) {
		return fmt.Errorf("probabilities must include exactly the submitted criteria")
	}
	total := 0.0
	twoDecimal := true
	for option := range criteria {
		probability := value.Prob[option]
		if probability == nil || !ValidConfidence(*probability) {
			return fmt.Errorf("probability for %q must be present and within [0, 1]", option)
		}
		total += *probability
		if math.Abs(*probability*100-math.Round(*probability*100)) > 1e-9 {
			twoDecimal = false
		}
	}
	// Two-decimal distributions can lose up to half a hundredth per option.
	tolerance := 1e-6
	if twoDecimal {
		tolerance += 0.005 * float64(len(criteria))
	}
	if math.Abs(total-1) > tolerance {
		return fmt.Errorf("probabilities must sum to 1")
	}
	for _, probability := range value.Prob {
		if *probability > *value.Prob[value.Choice] {
			return fmt.Errorf("choice must have the highest probability")
		}
	}
	return nil
}
