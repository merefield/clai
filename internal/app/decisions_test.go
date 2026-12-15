package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/model"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/systemone"
	"github.com/merefield/clai/internal/ui"
)

func TestDecisionProviderSelection(t *testing.T) {
	const official = "https://api.openai.com/v1/responses"
	const local = "http://localhost:11434/api/chat"
	for _, tc := range []struct {
		name, selection, api, override, wantKey, wantLabel string
	}{
		{"legacy", "", official, "", "secret-jev", "System One"},
		{"explicit Jev", "system_one", official, "secret-override", "secret-jev", "System One"},
		{"shared", "openai", official, "", "secret-main", "Reuses main OpenAI key"},
		{"official port", " OpenAI ", "https://API.OPENAI.COM:443/v1/chat/completions", "", "secret-main", "Reuses main OpenAI key"},
		{"override", "openai", official, "secret-override", "secret-override", "Separate OpenAI key"},
		{"local", "openai", local, "secret-override", "secret-override", "Separate OpenAI key"},
		{"opt out", "off", official, "secret-override", "", "Off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			cfg := a.Config
			cfg.Set("key", "secret-main")
			cfg.Set("api", tc.api)
			cfg.Set("model", "another-model")
			cfg.Set("system_one_key", "secret-jev")
			cfg.Set("decision_provider", tc.selection)
			cfg.Set("openai_decisions_key", tc.override)
			if err := cfg.Save(); err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Load(cfg.Path)
			if err != nil {
				t.Fatal(err)
			}
			client, err := newDecisionClient(cfg, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantKey == "" {
				if client != nil {
					t.Fatal("off still uses a decision provider")
				}
			} else {
				actual := client.(*systemone.HTTPClient)
				if actual.Key != tc.wantKey {
					t.Fatal("wrong decision credential")
				}
				if tc.wantKey == "secret-jev" {
					if actual.API != cfg.SystemOneAPI || actual.Model != "jev-latest" {
						t.Fatal("Jev settings changed")
					}
				} else if actual.API != systemone.OpenAIEndpoint || actual.Model != "gpt-6-luna" {
					t.Fatal("decision endpoint or model incorrect")
				}
			}
			if err := ConfigCommand(a.UI, cfg, []string{"show"}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), tc.wantLabel) || strings.Contains(out.String(), "secret-") {
				t.Fatal("incorrect key source or exposed key")
			}
			if cfg.Key != "secret-main" || cfg.SystemOneKey != "secret-jev" || cfg.OpenAIDecisionsKey != tc.override || cfg.Model != "another-model" {
				t.Fatal("switching provider changed saved credentials or main model")
			}
		})
	}
}

func TestOpenAIDecisionsNeverBorrowOtherCredentials(t *testing.T) {
	for _, api := range []string{"http://api.openai.com/v1/responses", "https://api.openai.com:8443/", "https://api.openai.com.example/", "https://api.openai.com@proxy.invalid", "https://user@api.openai.com/", "https://compatible.test/v1/chat/completions", "http://localhost:11434/api/chat", ":bad-url"} {
		t.Run(api, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			a.Config.Set("api", api)
			a.Config.Set("key", "secret-other")
			a.Config.Set("system_one_key", "secret-jev")
			a.Config.Set("decision_provider", "openai")
			if c, err := newDecisionClient(a.Config, nil); c != nil || err == nil || !strings.Contains(err.Error(), "openai_decisions_key") {
				t.Fatal("accepted unrelated credentials")
			}
			if err := ConfigCommand(a.UI, a.Config, []string{"show"}); err != nil || !strings.Contains(out.String(), "openai_decisions_key") || strings.Contains(out.String(), "secret-") {
				t.Fatal("missing key not reported safely")
			}
		})
	}
}

func decisionsStartupFixture(t *testing.T, key, api string) *bytes.Buffer {
	t.Helper()
	a, out, dir := contextFixture(t)
	t.Setenv("CLAI_CONFIG", a.Config.Path)
	t.Setenv("CLAI_HISTORY", filepath.Join(dir, "history.json"))
	t.Setenv("CLAI_TOOLS_DIR", filepath.Join(dir, "tools"))
	a.Config.Set("key", key)
	a.Config.Set("api", api)
	a.Config.Set("decision_provider", "openai")
	a.Config.Set("system_one_key", "unrelated")
	a.Config.Set("system_one_api", "http://inactive.invalid")
	if err := a.Config.Save(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDecisionsConfiguredBySetupAndStartup(t *testing.T) {
	output := decisionsStartupFixture(t, "", "https://api.openai.com/v1/chat/completions")
	for _, key := range []string{"first-key", "updated-key", ""} {
		app, err := New(t.Context(), strings.NewReader(key+"\n\n\n\n\n"), output, output)
		if err != nil {
			t.Fatal(err)
		}
		if key != "" {
			if err := app.Run(t.Context(), []string{"setup"}); err != nil {
				t.Fatal(err)
			}
		} else {
			key = "updated-key"
			app.Client = &fakeClient{responses: []provider.Response{summary()}}
			if err := app.Run(t.Context(), []string{"--question", "explain pwd"}); err != nil {
				t.Fatal(err)
			}
		}
		c, ok := app.SystemOne.(*systemone.HTTPClient)
		if !ok || c.Key != key || c.API != systemone.OpenAIEndpoint || app.Config.OpenAIDecisionsKey != "" || strings.Contains(output.String(), key) {
			t.Fatal("setup did not refresh the shared key safely")
		}
		if err := app.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestIncompleteDecisionsConfigAllowsSetupButBlocksRequests(t *testing.T) {
	out := decisionsStartupFixture(t, "local-key", "http://localhost:11434/api/chat")
	input := strings.NewReader("updated-key\nhttps://api.openai.com/v1/responses\n\n\n\n")
	app, err := New(t.Context(), input, out, out)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	main := &fakeClient{}
	app.Client = main
	for _, args := range [][]string{{"list files"}, {"--execute", "list files"}} {
		if err := app.Run(t.Context(), args); err == nil || !strings.Contains(err.Error(), "openai_decisions_key") {
			t.Fatalf("incomplete credentials should block %v, got %v", args, err)
		}
	}
	if len(main.requests) != 0 || len(app.History.Messages) != 0 {
		t.Fatal("used an unaudited workflow")
	}
	if err := app.Run(t.Context(), []string{"setup"}); err != nil {
		t.Fatal(err)
	}
	client, ok := app.SystemOne.(*systemone.HTTPClient)
	if !ok || client.Key != "updated-key" || client.API != systemone.OpenAIEndpoint {
		t.Fatal("setup did not restore Decisions with the new OpenAI key")
	}
}

type decisionTransport func(*http.Request) (*http.Response, error)

func (f decisionTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Intercept only the decision service. The answer model and shell are fakes.
func useDecisions(t *testing.T, a *Application, replies ...string) *[]string {
	t.Helper()
	a.Config.Set("decision_provider", "openai")
	a.Config.Set("system_one_key", "unused")
	var requests []string
	client, err := newDecisionClient(a.Config, &http.Client{Transport: decisionTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != systemone.OpenAIEndpoint || r.Header.Get("Authorization") != "Bearer test" || len(requests) >= len(replies) {
			t.Fatal("unexpected decision call")
		}
		var data struct {
			Input []struct {
				Content []struct{ Data struct{ Command string } }
			}
			Questions []struct{ Name string }
		}
		if err := json.NewDecoder(r.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		reply := replies[len(requests)]
		value := data.Questions[0].Name
		if value == "risk" {
			value = data.Input[0].Content[0].Data.Command
		}
		requests = append(requests, value)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	a.SystemOne = client
	return &requests
}

const decisionGreen = `{"answers":[{"type":"choice","name":"risk","choice":"none","confidence":1,"probabilities":[{"value":"none","probability":1},{"value":"danger_zone","probability":0},{"value":"reversible_change","probability":0}]}]}`
const decisionRefusal = `{"answers":[{"type":"refusal","name":"risk"}]}`

func TestDecisionsControlRoutingAndApproval(t *testing.T) {
	const execute = `{"answers":[{"type":"choice","name":"intent","choice":"execute","confidence":1,"probabilities":[{"value":"execute","probability":1},{"value":"question","probability":0},{"value":"how_to","probability":0},{"value":"clear_history","probability":0}]}]}`
	for _, tc := range []struct {
		name, risk, audit string
		run, blocked      bool
	}{
		{"approved by policy", model.RiskNone, decisionGreen, true, false},
		{"model risk floor", model.RiskDanger, decisionGreen, false, false},
		{"escalation", model.RiskNone, strings.NewReplacer("danger_zone", "none", "none", "danger_zone").Replace(decisionGreen), false, false},
		{"uncertain", model.RiskNone, strings.Replace(decisionGreen, `"confidence":1`, `"confidence":0.64`, 1), false, false},
		{"refusal", model.RiskNone, decisionRefusal, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			a.Config.Set("risk_appetite", "2")
			a.UI = ui.New(strings.NewReader("n\n"), out, out, true)
			a.Client = &fakeClient{responses: []provider.Response{step("pwd", tc.risk)}}
			calls := useDecisions(t, a, execute, tc.audit)
			err := a.Run(t.Context(), []string{"where am I?"})
			got := a.Runner.(*fakeRunner).calls
			var want []string
			if tc.run {
				want = []string{"pwd"}
			}
			if (err != nil) != tc.blocked || !slices.Equal(*calls, []string{"intent", "pwd"}) || !slices.Equal(got, want) || strings.Contains(out.String(), "execute command?") != (!tc.run && !tc.blocked) {
				t.Fatalf("result: %v, calls %v, ran %v, output %s", err, *calls, got, out)
			}
		})
	}
}

func TestDecisionRoutingRefusalCannotFallBack(t *testing.T) {
	a, _, _ := contextFixture(t)
	calls := useDecisions(t, a, strings.Replace(decisionRefusal, "risk", "intent", 1))
	err := a.Run(t.Context(), []string{"show my current directory"})
	if err == nil || !strings.Contains(err.Error(), "OpenAI Decisions") || !slices.Equal(*calls, []string{"intent"}) || len(a.Client.(*fakeClient).requests) != 0 || len(a.History.Messages) != 0 {
		t.Fatalf("continued after refusal: %v", err)
	}
}
