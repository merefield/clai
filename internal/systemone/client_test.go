package systemone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestConfiguredRequiresKeyAPIAndModel(t *testing.T) {
	if Configured("", "https://api.typesafe.ai/v1/systemone", "jev-latest") {
		t.Fatal("empty key should not be configured")
	}
	if !Configured("key", "https://api.typesafe.ai/v1/systemone", "jev-latest") {
		t.Fatal("complete system one config should be configured")
	}
}

func TestRejectsInsecureEndpoints(t *testing.T) {
	for _, endpoint := range []string{"http://example.test/v1/systemone", "http://localhost:8080", "", "example.test", "/v1/systemone", "https:///missing-host", "https://user:pass@example.test", "https://example.test/#fragment", "https://example.test:bad"} {
		t.Run(endpoint, func(t *testing.T) {
			if Configured("key", endpoint, "model") {
				t.Fatal("insecure endpoint enabled")
			}
			if _, err := New("key", endpoint, "model", nil); err == nil {
				t.Fatal("constructor accepted insecure endpoint")
			}
			client := &HTTPClient{Key: "key", API: endpoint}
			if _, err := client.AuditRisk(context.Background(), RiskRequest{}); err == nil {
				t.Fatal("request accepted insecure endpoint")
			}
		})
	}
}

func TestRedirectRequiresHTTPS(t *testing.T) {
	for _, scheme := range []string{"http", "https"} {
		t.Run(scheme, func(t *testing.T) {
			calls := 0
			httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{scheme + "://example.test/next"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
				}
				return jsonResponse(`{"answers":{"risk":{"type":"choice","choice":"none","confidence":1,"probabilities":{"none":1,"reversible_change":0,"danger_zone":0}}}}`), nil
			})}
			client, err := New("secret", "https://example.test/start", "model", httpClient)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.AuditRisk(context.Background(), RiskRequest{})
			if scheme == "http" && (err == nil || calls != 1) {
				t.Fatalf("plaintext redirect: calls=%d error=%v", calls, err)
			}
			if scheme == "https" && (err != nil || calls != 2) {
				t.Fatalf("HTTPS redirect: calls=%d error=%v", calls, err)
			}
			if httpClient.CheckRedirect != nil {
				t.Fatal("modified caller's HTTP client")
			}
		})
	}
}

func TestRedirectRequiresConfiguredOrigin(t *testing.T) {
	for _, tc := range []struct {
		location string
		allowed  bool
	}{
		{"/next", true},
		{"https://example.test/next", true},
		{"https://EXAMPLE.test:443/next", true},
		{"https://other.test/next", false},
		{"https://sub.example.test/next", false},
		{"https://example.test:8443/next", false},
	} {
		t.Run(tc.location, func(t *testing.T) {
			calls := 0
			policyCalls := 0
			httpClient := &http.Client{
				CheckRedirect: func(*http.Request, []*http.Request) error { policyCalls++; return nil },
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					if calls == 1 {
						return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{tc.location}}, Body: io.NopCloser(strings.NewReader(""))}, nil
					}
					return jsonResponse(`{"answers":{"risk":{"type":"choice","choice":"none","confidence":1,"probabilities":{"none":1,"reversible_change":0,"danger_zone":0}}}}`), nil
				}),
			}
			client, err := New("secret", "https://example.test/start", "model", httpClient)
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.AuditRisk(context.Background(), RiskRequest{})
			if tc.allowed {
				if err != nil || calls != 2 || policyCalls != 1 {
					t.Fatalf("same-origin redirect: calls=%d policy=%d err=%v", calls, policyCalls, err)
				}
			} else if err == nil || calls != 1 || policyCalls != 0 {
				t.Fatalf("cross-origin redirect was not blocked before sending: calls=%d policy=%d err=%v", calls, policyCalls, err)
			}
		})
	}
}

func TestRouteIntentUsesChoiceQuestion(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer system-key" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"answers":{"intent":{"type":"choice","choice":"how_to","confidence":0.88,"probabilities":{"how_to":0.88,"question":0,"execute":0.11,"clear_history":0.01}}}}`
		return jsonResponse(body), nil
	})}
	client, err := New("system-key", "https://system-one.example/v1/systemone", "jev-test", httpClient)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := client.RouteIntent(context.Background(), IntentRequest{UserRequest: "what about last session?", HasHistory: true})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Intent != IntentHowTo || decision.Confidence != 0.88 {
		t.Fatalf("decision = %#v", decision)
	}
	if request["model"] != "jev-test" {
		t.Fatalf("request = %#v", request)
	}
	state := request["state"].(map[string]any)
	if len(state) != 2 || state["user_request"] != "what about last session?" || state["has_history"] != true {
		t.Fatalf("intent state = %#v", state)
	}
	questions := request["questions"].(map[string]any)
	intent := questions["intent"].(map[string]any)
	if intent["type"] != "choice" {
		t.Fatalf("intent question = %#v", intent)
	}
	criteria := intent["criteria"].(map[string]any)
	if _, ok := criteria[IntentAgent]; ok {
		t.Fatal("agent mode should be absent when unavailable")
	}
	if !strings.Contains(criteria[IntentQuestion].(string), "read the README") {
		t.Fatalf("project reading should route to questions: %v", criteria)
	}
	if !strings.Contains(criteria[IntentHowTo].(string), "how to uninstall this") {
		t.Fatalf("missing how-to routing guidance: %v", criteria)
	}
}

func TestRouteIntentOffersAgentForDependentActions(t *testing.T) {
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var payload struct {
			State     map[string]any
			Questions map[string]struct{ Criteria map[string]string }
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		criteria := payload.Questions["intent"].Criteria
		if len(payload.State) != 2 || !strings.Contains(criteria[IntentAgent], "dependent steps") || !strings.Contains(criteria[IntentQuestion], "read the README") {
			t.Fatalf("bad routing question: %+v", payload)
		}
		return jsonResponse(`{"answers":{"intent":{"type":"choice","choice":"agent","confidence":0.92,"probabilities":{"agent":0.92,"execute":0.06,"question":0.02,"how_to":0,"clear_history":0}}}}`), nil
	})}
	client, err := New("key", "https://example.test", "model", httpClient)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := client.RouteIntent(t.Context(), IntentRequest{UserRequest: "fix the failing build and retest", AllowAgentOffer: true})
	if err != nil || decision.Intent != IntentAgent {
		t.Fatalf("expected an offer: %+v %v", decision, err)
	}
}

func TestAuditRiskUsesChoiceQuestion(t *testing.T) {
	var request map[string]any
	httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
		}
		body := `{"answers":{"risk":{"type":"choice","choice":"danger_zone","confidence":0.93,"probabilities":{"danger_zone":0.93,"reversible_change":0.06,"none":0.01}}}}`
		return jsonResponse(body), nil
	})}
	client, err := New("system-key", "https://system-one.example/v1/systemone", "jev-test", httpClient)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := client.AuditRisk(context.Background(), RiskRequest{UserRequest: "remove it", Command: "rm -rf tmp", LLMRisk: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if decision.Risk != "danger_zone" || decision.Confidence != 0.93 {
		t.Fatalf("decision = %#v", decision)
	}
	state := request["state"].(map[string]any)
	if state["command"] != "rm -rf tmp" || state["llm_risk"] != "none" {
		t.Fatalf("state = %#v", state)
	}
}

func jsonResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestConfidenceValidation(t *testing.T) {
	for _, value := range []float64{-1, 2, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if ValidConfidence(value) {
			t.Errorf("accepted invalid confidence %v", value)
		}
	}
	for _, value := range []float64{0, 0.65, 1} {
		if !ValidConfidence(value) {
			t.Errorf("rejected valid confidence %v", value)
		}
	}
}

func TestResponseConfidenceRange(t *testing.T) {
	for _, kind := range []string{"intent", "risk"} {
		for _, confidence := range []string{"-0.1", "2", "0", "1"} {
			t.Run(kind+"/"+confidence, func(t *testing.T) {
				choice, probabilities := "none", `{"none":1,"reversible_change":0,"danger_zone":0}`
				if kind == "intent" {
					choice, probabilities = "execute", `{"execute":1,"question":0,"how_to":0,"clear_history":0}`
				}
				httpClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					return jsonResponse(fmt.Sprintf(`{"answers":{"%s":{"type":"choice","choice":%q,"confidence":%s,"probabilities":%s}}}`, kind, choice, confidence, probabilities)), nil
				})}
				client, err := New("key", "https://example.test", "model", httpClient)
				if err != nil {
					t.Fatal(err)
				}
				if kind == "intent" {
					_, err = client.RouteIntent(context.Background(), IntentRequest{})
				} else {
					_, err = client.AuditRisk(context.Background(), RiskRequest{})
				}
				invalid := confidence == "-0.1" || confidence == "2"
				if (err != nil) != invalid {
					t.Fatalf("confidence %s: error = %v", confidence, err)
				}
			})
		}
	}
}

func TestChoiceResponseValidation(t *testing.T) {
	for _, kind := range []string{"risk", "intent"} {
		for _, tc := range []struct {
			name          string
			choice        string
			confidence    string
			probabilities string
			valid         bool
		}{
			{"missing distribution", "selected", "1", "", false},
			{"null distribution", "selected", "1", "null", false},
			{"empty distribution", "selected", "1", `{}`, false},
			{"missing option", "selected", "1", `{"selected":1,"other":0}`, false},
			{"unknown option", "selected", "1", `{"selected":1,"other":0,"unknown":0}`, false},
			{"extra option", "selected", "1", `{"selected":1,"other":0,"last":0,"unknown":0}`, false},
			{"null probability", "selected", "1", `{"selected":1,"other":null,"last":0}`, false},
			{"negative probability", "selected", "1", `{"selected":1,"other":-0.1,"last":0.1}`, false},
			{"large probability", "selected", "1", `{"selected":2,"other":0,"last":0}`, false},
			{"invalid sum", "selected", "1", `{"selected":0.5,"other":0,"last":0}`, false},
			{"unknown choice", "unknown", "1", `{"selected":1,"other":0,"last":0}`, false},
			{"nonwinning choice", "other", "1", `{"selected":1,"other":0,"last":0}`, false},
			{"null confidence", "selected", "null", `{"selected":1,"other":0,"last":0}`, false},
			{"missing confidence", "selected", "", `{"selected":1,"other":0,"last":0}`, false},
			{"valid", "selected", "1", `{"selected":1,"other":0,"last":0}`, true},
			{"tie", "selected", "0", `{"selected":0.5,"other":0.5,"last":0}`, true},
			{"rounding", "selected", "0", `{"selected":0.3333333,"other":0.3333333,"last":0.3333333}`, true},
			{"two decimal sum below one", "selected", "0", `{"selected":0.33,"other":0.33,"last":0.33}`, true},
			{"two decimal sum above one", "selected", "0", `{"selected":0.34,"other":0.34,"last":0.33}`, true},
			{"two decimal sum too low", "selected", "0", `{"selected":0.34,"other":0.31,"last":0.32}`, false},
			{"two decimal sum too high", "selected", "0", `{"selected":0.35,"other":0.34,"last":0.34}`, false},
			{"higher precision stays strict", "selected", "0", `{"selected":0.333,"other":0.333,"last":0.333}`, false},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				replacer := strings.NewReplacer("selected", "none", "other", "reversible_change", "last", "danger_zone")
				probabilities := tc.probabilities
				if kind == "intent" {
					replacer = strings.NewReplacer("selected", "execute", "other", "question", "last", "clear_history")
					if strings.HasPrefix(probabilities, `{"selected":`) {
						probabilities = `{"how_to":0,` + probabilities[1:]
					}
				}
				body := fmt.Sprintf(`{"answers":{"%s":{"type":"choice","choice":%q`, kind, replacer.Replace(tc.choice))
				if tc.confidence != "" {
					body += `,"confidence":` + tc.confidence
				}
				if probabilities != "" {
					body += `,"probabilities":` + replacer.Replace(probabilities)
				}
				body += `}}}`
				client, err := New("key", "https://example.test", "model", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return jsonResponse(body), nil
				})})
				if err != nil {
					t.Fatal(err)
				}
				if kind == "risk" {
					_, err = client.AuditRisk(context.Background(), RiskRequest{})
				} else {
					_, err = client.RouteIntent(context.Background(), IntentRequest{})
				}
				if (err == nil) != tc.valid {
					t.Fatalf("valid=%v error=%v", tc.valid, err)
				}
			})
		}
	}
}

func TestHTTPErrorEscapesTerminalControls(t *testing.T) {
	for _, body := range []string{
		"service unavailable",
		"failure\x1b[2J\x1b[Hforged success",
		"failure\x1b]52;c;c2VjcmV0\a",
		"failure\rforged\nmessage\b\t\x00",
		"failure\u009b2J\u009d52;c;data\u009c",
	} {
		t.Run(fmt.Sprintf("%q", body), func(t *testing.T) {
			client, err := New("key", "https://example.test", "model", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				response := jsonResponse(body)
				response.StatusCode = http.StatusBadGateway
				return response, nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.AuditRisk(context.Background(), RiskRequest{})
			want := fmt.Sprintf("system one request failed (HTTP 502): %q", strings.TrimSpace(body))
			if err == nil || err.Error() != want {
				t.Fatalf("error = %v; want %s", err, want)
			}
			for _, r := range err.Error() {
				if r < 32 || (r >= 127 && r <= 159) {
					t.Fatalf("raw terminal control %U in error", r)
				}
			}
		})
	}
}

func TestStrictResponseJSON(t *testing.T) {
	for _, kind := range []string{"risk", "intent"} {
		choice, other, last := "none", "reversible_change", "danger_zone"
		extraProbability := ""
		if kind == "intent" {
			choice, other, last = "execute", "question", "clear_history"
			extraProbability = `,"how_to":0`
		}
		validAnswer := fmt.Sprintf(`{"type":"choice","choice":%q,"confidence":1,"probabilities":{%q:1,%q:0,%q:0%s}}`, choice, choice, other, last, extraProbability)
		validBody := fmt.Sprintf(`{"answers":{%q:%s}}`, kind, validAnswer)
		for _, tc := range []struct {
			name, body string
			valid      bool
		}{
			{"valid", validBody, true},
			{"metadata", strings.TrimSuffix(validBody, "}") + `,"model":"jev-latest","usage":{"input_tokens":10},"note":"caf\u00e9"}`, true},
			{"duplicate answers", strings.TrimSuffix(validBody, "}") + fmt.Sprintf(`,"answers":{%q:%s}}`, kind, validAnswer), false},
			{"duplicate decision", fmt.Sprintf(`{"answers":{%q:%s,%q:%s}}`, kind, validAnswer, kind, validAnswer), false},
			{"duplicate choice", strings.Replace(validBody, `"choice":`, `"choice":"unknown","choice":`, 1), false},
			{"duplicate confidence", strings.Replace(validBody, `"confidence":1`, `"confidence":0,"confidence":1`, 1), false},
			{"duplicate probability", strings.Replace(validBody, fmt.Sprintf(`%q:1`, choice), fmt.Sprintf(`%q:0,%q:1`, choice, choice), 1), false},
			{"escaped duplicate name", strings.Replace(validBody, `"confidence":1`, `"confidenc\u0065":0,"confidence":1`, 1), false},
			{"invalid UTF8 metadata", strings.TrimSuffix(validBody, "}") + ",\"note\":\"\xff\"}", false},
			{"invalid UTF8 name", strings.TrimSuffix(validBody, "}") + ",\"\xff\":0}", false},
			{"trailing JSON", validBody + `{}`, false},
		} {
			t.Run(kind+"/"+tc.name, func(t *testing.T) {
				client, err := New("key", "https://example.test", "model", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
					return jsonResponse(tc.body), nil
				})})
				if err != nil {
					t.Fatal(err)
				}
				if kind == "risk" {
					decision, callErr := client.AuditRisk(context.Background(), RiskRequest{})
					err = callErr
					if !tc.valid && decision != (RiskDecision{}) {
						t.Fatal("malformed response returned a risk decision")
					}
				} else {
					decision, callErr := client.RouteIntent(context.Background(), IntentRequest{})
					err = callErr
					if !tc.valid && decision != (IntentDecision{}) {
						t.Fatal("malformed response returned an intent decision")
					}
				}
				if tc.valid && err != nil {
					t.Fatal(err)
				}
				if !tc.valid && (err == nil || !strings.Contains(err.Error(), "parse system one response:")) {
					t.Fatalf("expected JSON parsing error, got %v", err)
				}
			})
		}
	}
}

func auditClientForTest(t *testing.T, openAI bool, transport roundTripFunc) *HTTPClient {
	t.Helper()
	httpClient := &http.Client{Transport: transport}
	var client *HTTPClient
	var err error
	if openAI {
		client, err = NewOpenAI("fixture", httpClient)
	} else {
		client, err = New("fixture", "https://jev.example", "jev-latest", httpClient)
	}
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestAuditRejectsInvalidUTF8BeforeSending(t *testing.T) {
	for _, openAI := range []bool{true, false} {
		calls := 0
		client := auditClientForTest(t, openAI, func(r *http.Request) (*http.Response, error) {
			calls++
			return jsonResponse("{}"), nil
		})
		if _, err := client.AuditRisk(t.Context(), RiskRequest{Command: "printf 'private-marker\xff'"}); err == nil || calls != 0 || strings.Contains(err.Error(), "private-marker") {
			t.Errorf("expected local rejection of invalid UTF-8, OpenAI=%t, requests=%d", openAI, calls)
		}
	}
}

func TestAuditRejectsErrorsAndExtraAnswers(t *testing.T) {
	const green = `{"type":"choice","choice":"none","confidence":1,"probabilities":{"none":1,"reversible_change":0,"danger_zone":0}}`
	const other = `{"type":"choice","choice":"danger_zone","confidence":1,"probabilities":{"none":0,"reversible_change":0,"danger_zone":1}}`
	for _, tc := range []struct {
		label, body string
		openAI      bool
	}{
		{"extra Jev result", `{"answers":{"risk":` + green + `,"Risk":` + other + "}}", false},
		{"Jev reports error", `{"error":{"message":"failed"},"answers":{"risk":` + green + "}}", false},
		{"OpenAI reports error", `{"error":{"message":"failed"},` + openAIRisk[1:], true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			client := auditClientForTest(t, tc.openAI, func(*http.Request) (*http.Response, error) {
				return jsonResponse(tc.body), nil
			})
			if _, err := client.AuditRisk(t.Context(), RiskRequest{Command: "pwd"}); err == nil {
				t.Fatal("accepted a contradictory response")
			}
		})
	}
}
