package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/history"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/ui"
)

type lunaTestTransport func(*http.Request) (*http.Response, error)

func (f lunaTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestLunaDefaultCLI(t *testing.T) {
	tests := []struct {
		name, flag, query, reply, want string
		jsonMode                       bool
	}{
		{"answer", "--question", "What does ls do?", "It lists files.", "It lists files.", false},
		{"command", "--execute", "List files", `{"cmd":"ls","info":"List files in this directory.","risk":"none","variables":[]}`, "execute command?", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := config.Load(filepath.Join(t.TempDir(), "clai.cfg"))
			if err != nil {
				t.Fatal(err)
			}
			cfg.Key = "test-key"
			cfg.JSONMode = tt.jsonMode
			calls := 0
			transport := lunaTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				var payload map[string]any
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				defer req.Body.Close()
				if req.URL.String() != "https://api.openai.com/v1/chat/completions" || payload["model"] != "gpt-6-luna" || payload["reasoning_effort"] != "none" {
					t.Fatalf("unexpected default request: %s %#v", req.URL, payload)
				}
				if tt.jsonMode {
					format, _ := payload["response_format"].(map[string]any)
					if format["type"] != "json_schema" {
						t.Fatalf("missing JSON schema: %#v", payload)
					}
				}
				reply, err := json.Marshal(tt.reply)
				if err != nil {
					t.Fatal(err)
				}
				body := `{"choices":[{"message":{"content":` + string(reply) + `},"finish_reason":"stop"}]}`
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			var out bytes.Buffer
			runner := &fakeRunner{}
			a := &Application{
				Config:  cfg,
				History: &history.Store{Path: filepath.Join(t.TempDir(), "history.json")},
				Client:  provider.New(cfg, &http.Client{Transport: transport}),
				Tools:   testTools(t),
				Runner:  runner,
				UI:      ui.New(strings.NewReader("n\n"), &out, &out, false),
			}
			if err := a.Run(context.Background(), []string{tt.flag, tt.query}); err != nil {
				t.Fatal(err)
			}
			if calls != 1 || len(runner.calls) != 0 || !strings.Contains(out.String(), tt.want) {
				t.Fatalf("requests = %d, executed = %v, output = %q", calls, runner.calls, out.String())
			}
		})
	}
}
