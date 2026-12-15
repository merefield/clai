package systemone

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const openAIRisk = `{"answers":[{"name":"risk","type":"choice","choice":"danger_zone","confidence":0.85,
"probabilities":[{"value":"none","probability":0.02},{"value":"danger_zone","probability":0.91},{"value":"reversible_change","probability":0.07}]}],"model":"gpt-6-luna","usage":{"total_tokens":82}}`

func TestOpenAIChoices(t *testing.T) {
	for _, tc := range []struct {
		name    string
		agent   bool
		choices []string
		input   map[string]any
		result  string
	}{
		{"intent", false, []string{"clear_history", "execute", "how_to", "question"},
			map[string]any{"user_request": "how do I list files?", "has_history": true},
			`{"answers":[{"type":"choice","name":"intent","choice":"how_to","confidence":0.85,"probabilities":[{"value":"execute","probability":0.1},{"value":"how_to","probability":0.9},{"value":"question","probability":0},{"value":"clear_history","probability":0}]}]}`},
		{"intent", true, []string{"agent", "clear_history", "execute", "how_to", "question"},
			map[string]any{"user_request": "build and test", "has_history": false},
			`{"answers":[{"type":"choice","name":"intent","choice":"agent","confidence":0.85,"probabilities":[{"value":"agent","probability":1},{"value":"execute","probability":0},{"value":"how_to","probability":0},{"value":"question","probability":0},{"value":"clear_history","probability":0}]}]}`},
		{"risk", false, []string{"danger_zone", "none", "reversible_change"},
			map[string]any{"user_request": "remove it", "command": "rm -- old", "info": "Delete old", "llm_risk": "none"},
			openAIRisk},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client, err := NewOpenAI("openai-test", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "POST" || r.URL.String() != "https://api.openai.com/v1/decisions" || r.Header.Get("Authorization") != "Bearer openai-test" || r.Header.Get("Content-Type") != "application/json" {
					t.Fatal("wrong Decisions endpoint, method or headers")
				}
				var req struct {
					Model string
					Input []struct {
						Role    string
						Content []struct {
							Type string
							Data map[string]any
						}
					}
					Questions []struct {
						Type, Name, Instructions string
						Choices                  []struct{ Value, Description string }
					}
				}
				decoder := json.NewDecoder(r.Body)
				decoder.DisallowUnknownFields()
				if err := decoder.Decode(&req); err != nil {
					t.Fatal(err)
				}
				if req.Model != "gpt-6-luna" || len(req.Input) != 1 || req.Input[0].Role != "user" || len(req.Input[0].Content) != 1 || req.Input[0].Content[0].Type != "input_json" || !maps.Equal(req.Input[0].Content[0].Data, tc.input) || len(req.Questions) != 1 {
					t.Fatalf("unexpected Decisions payload: %+v", req)
				}
				q := req.Questions[0]
				var got []string
				for _, option := range q.Choices {
					if option.Description == "" {
						t.Fatal("missing choice criteria")
					}
					got = append(got, option.Value)
				}
				if q.Type != "choice" || q.Name != tc.name || q.Instructions == "" || !slices.Equal(got, tc.choices) {
					t.Fatalf("unexpected choices: %+v", q)
				}
				return jsonResponse(tc.result), nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "intent" {
				decision, err := client.RouteIntent(t.Context(), IntentRequest{UserRequest: tc.input["user_request"].(string), HasHistory: !tc.agent, AllowAgentOffer: tc.agent})
				want := IntentHowTo
				if tc.agent {
					want = IntentAgent
				}
				if err != nil || decision.Intent != want || decision.Confidence != 0.85 {
					t.Fatalf("intent: %+v %v", decision, err)
				}
			} else {
				decision, err := client.AuditRisk(t.Context(), RiskRequest{UserRequest: "remove it", Command: "rm -- old", Info: "Delete old", LLMRisk: "none"})
				if err != nil || decision.Risk != "danger_zone" || decision.Confidence != 0.85 {
					t.Fatalf("risk: %+v %v", decision, err)
				}
			}
			if calls != 1 {
				t.Fatalf("%d requests", calls)
			}
		})
	}
}

func TestOpenAIInvalidDecisionsStop(t *testing.T) {
	change := func(from, to string) string { return strings.Replace(openAIRisk, from, to, 1) }
	for name, body := range map[string]string{
		"refusal":               `{"answers":[{"name":"risk","type":"refusal"}]}`,
		"empty":                 `{"answers":[]}`,
		"wrong question":        change(`"risk"`, `"intent"`),
		"extra answer":          change(`"answers":[`, `"answers":[{"name":"risk","type":"refusal"},`),
		"wrong type":            change(`"type":"choice"`, `"type":"score"`),
		"duplicate probability": change(`"probabilities":[`, `"probabilities":[{"value":"none","probability":null},`),
		"duplicate field":       change(`"confidence":`, `"confidence":0,"confidence":`),
		"missing probability":   change(`"probability":0.02`, `"probability":null`),
		"missing confidence":    change(`"confidence":0.85`, `"confidence":null`),
		"invalid probability":   change("0.02", "-0.02"),
		"invalid confidence":    change("0.85", "1.3"),
		"unknown choice":        change(`"choice":"danger_zone"`, `"choice":"danger"`),
		"lower probability":     change(`"choice":"danger_zone"`, `"choice":"none"`),
		"extra option":          change(`"probabilities":[`, `"probabilities":[{"value":"other","probability":0},`),
		"invalid sum":           change("0.91", "0.75"),
		"invalid UTF-8":         change("luna", "\xff"),
		"trailing data":         openAIRisk + `{}`,
		"oversized":             openAIRisk + strings.Repeat(" ", 4<<20),
	} {
		t.Run(name, func(t *testing.T) {
			client, err := NewOpenAI("key", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return jsonResponse(body), nil })})
			if err != nil {
				t.Fatal(err)
			}
			if decision, err := client.AuditRisk(t.Context(), RiskRequest{}); err == nil || decision != (RiskDecision{}) {
				t.Fatalf("unexpected decision: %+v %v", decision, err)
			}
		})
	}
}

func TestOpenAITransportErrors(t *testing.T) {
	if _, err := NewOpenAI(" ", nil); err == nil {
		t.Fatal("accepted empty key")
	}
	calls := 0
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		switch calls {
		case 1:
			return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": []string{"https://other.example/decisions"}}, Body: http.NoBody}, nil
		case 2:
			return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("secret-key and private-input"))}, nil
		default:
			return nil, r.Context().Err()
		}
	})
	c, err := NewOpenAI("secret-key", &http.Client{Transport: transport})
	if err != nil {
		t.Fatal(err)
	}
	input := IntentRequest{UserRequest: "private-input"}
	if _, err := c.RouteIntent(t.Context(), input); err == nil || calls != 1 {
		t.Fatal("followed redirect")
	}
	if _, err := c.RouteIntent(t.Context(), input); err == nil || !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "private") {
		t.Fatalf("unexpected API error: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.RouteIntent(ctx, input); !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancellation: %v", err)
	}
}
