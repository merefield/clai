package app

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/systemone"
	"github.com/merefield/clai/internal/ui"
)

func TestDecisionWizard(t *testing.T) {
	const local = "http://localhost:11434/api/chat"
	const custom = "https://review.example:8443/private-path?access=private-token"
	for _, tc := range []struct {
		name, settings, input, prompt, provider, key, asks string
	}{
		{"fresh install", "", "\n", "[0]", "system_one", "", ""},
		{"reuse main", "", "1\n", "[0]", "openai", "private-main", ""},
		{"saved override", "openai_decisions_key=private-override", "openai\n", "[0]", "openai", "private-override", ""},
		{"keep Decisions", "decision_provider=openai", "\n", "[1]", "openai", "private-main", ""},
		{"local main", "api=" + local, "1\nprivate-extra\n", "[0]", "openai", "private-extra", "OpenAI Decisions"},
		{"keep local override", "api=" + local + "\ndecision_provider=openai\nopenai_decisions_key=private-extra", "\n", "[1]", "openai", "private-extra", ""},
		{"new Jev", "", "2\nprivate-jev\n", "[0]", "system_one", "private-jev", "TypeSafe Jev"},
		{"keep legacy Jev", "system_one_key=private-jev", "\n", "[2]", "system_one", "private-jev", ""},
		{"re-enable Jev", "decision_provider=off\nsystem_one_key=private-jev", "Jev\n", "[0]", "system_one", "private-jev", ""},
		{"disabled with keys", "decision_provider=off\nsystem_one_key=private-jev\nopenai_decisions_key=private-extra", "\n", "[0]", "off", "", ""},
		{"cancel key and go back", "api=" + local, "1\n\n0\n", "[0]", "off", "", "OpenAI Decisions"},
		{"invalid choice", "decision_provider=private-typo", "\nxyz\n1\n", "(0, 1 or 2)", "openai", "private-main", ""},
		{"invalid Jev endpoint", "system_one_api=http://invalid.example", "2\n0\n", "[0]", "off", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, out, _ := contextFixture(t)
			contextFile(t, a.Config.Path, "key=private-main\nsystem_one_api="+custom+"\n"+tc.settings+"\n")
			cfg, err := config.Load(a.Config.Path)
			if err != nil {
				t.Fatal(err)
			}
			console := ui.New(strings.NewReader(tc.input), out, out, true)
			if err := setupDecisionProvider(t.Context(), console, cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.DecisionProvider != tc.provider || cfg.Key != "private-main" {
				t.Fatal("wrong provider or changed main key")
			}
			client, err := newDecisionClient(cfg, nil)
			if err != nil || (client == nil) != (tc.key == "") {
				t.Fatalf("wrong enabled state: %v", err)
			}
			if client != nil && client.(*systemone.HTTPClient).Key != tc.key {
				t.Fatal("wrong decision credential")
			}
			log := out.String()
			if strings.Contains(log, "private-") || !strings.Contains(log, "Decision provider "+tc.prompt) ||
				!strings.Contains(log, "proposed commands") || !strings.Contains(log, "cost money") ||
				!strings.Contains(log, systemone.OpenAIModel+" · api.openai.com") ||
				(cfg.SystemOneAPI == custom && !strings.Contains(log, cfg.SystemOneModel+" · review.example:8443")) {
				t.Fatal("missing default, sharing notice or host, or exposed private details")
			}
			if strings.Contains(log, "API key") != (tc.asks != "") || (tc.asks != "" && !strings.Contains(log, tc.asks+" API key")) {
				t.Fatal("wrong key prompt")
			}
		})
	}
}

func TestDecisionWizardEOFLeavesSelectionUntouched(t *testing.T) {
	for _, input := range []string{"", "1\n", "2\n", "1\n\n"} {
		a, out, _ := contextFixture(t)
		a.Config.Set("api", "http://localhost:11434/api/chat")
		a.Config.Set("decision_provider", "off")
		console := ui.New(strings.NewReader(input), out, out, true)
		err := setupDecisionProvider(t.Context(), console, a.Config)
		if !errors.Is(err, io.EOF) || a.Config.DecisionProvider != "off" || a.Config.SystemOneKey != "" || a.Config.OpenAIDecisionsKey != "" {
			t.Fatalf("unexpected settings after EOF with %q: %v", input, err)
		}
	}
}

func TestScriptedSetupDoesNotConsumeDecisionInputOrApplyFailedChanges(t *testing.T) {
	a, out, _ := contextFixture(t)
	a.Config.Set("decision_provider", "openai")
	if err := a.Config.Save(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(a.Config.Path)
	if err != nil {
		t.Fatal(err)
	}
	a.UI = ui.New(strings.NewReader("new-key\nhttp://localhost:11434/api/chat\nlocal\n2\n"), out, out, true)
	err = a.Run(t.Context(), []string{"setup"})
	if err == nil || !strings.Contains(err.Error(), "openai_decisions_key") || strings.Contains(out.String(), "Decision provider") {
		t.Fatalf("unexpected setup result: %v", err)
	}
	if a.Config.Key != "test" || a.Config.DecisionProvider != "openai" || a.Config.RiskAppetite != 0 {
		t.Fatal("failed setup mutated active settings")
	}
	if after, err := os.ReadFile(a.Config.Path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("failed setup changed saved settings")
	}
	// A future save must not persist any of the pending edits either.
	if err := a.Config.Save(); err != nil {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(a.Config.Path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("pending edits leaked into a later save")
	}
}
