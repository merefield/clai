package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/systemone"
)

func TestInteractiveSetupMigratesExistingJevInstall(t *testing.T) {
	a, out, _ := contextFixture(t)
	t.Setenv("CLAI_SHELL", "bash")
	const main = "https://api.openai.com/v1/responses"
	const jev = "https://review.example/v1/decision?token=private-token"
	// A file from before the decision_provider and openai_decisions_key settings.
	contextFile(t, a.Config.Path, "key=private-main\napi="+main+"\nmodel=gpt-6.2-sol\nrisk_appetite=2\nsystem_one_key=private-jev\nsystem_one_api="+jev+"\nsystem_one_model=custom-jev\n")
	for _, tc := range []struct {
		setup, selection, want, endpoint, key string
	}{
		{"setup", "1", "openai", systemone.OpenAIEndpoint, "private-main"},
		{"--setup", "", "openai", systemone.OpenAIEndpoint, "private-main"},
		{"setup", "0", "off", "", ""},
		{"setup", "2", "system_one", jev, "private-jev"},
	} {
		cfg, err := config.Load(a.Config.Path)
		if err != nil {
			t.Fatal(err)
		}
		a.Config = cfg
		out.Reset()
		master := useTestTerminal(t, a, out)
		if _, err := master.WriteString("\n\n\n\n" + tc.selection + "\n\n"); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		err = a.Run(ctx, []string{tc.setup})
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		saved, err := config.Load(a.Config.Path)
		if err != nil || saved.DecisionProvider != tc.want || saved.OpenAIDecisionsKey != "" ||
			saved.API != main || saved.Model != "gpt-6.2-sol" || saved.Key != "private-main" || saved.RiskAppetite != 2 ||
			saved.SystemOneKey != "private-jev" || saved.SystemOneAPI != jev || saved.SystemOneModel != "custom-jev" {
			t.Fatalf("settings lost switching to %s", tc.want)
		}
		if (a.SystemOne == nil) != (tc.endpoint == "") {
			t.Fatal("wrong active provider state")
		}
		if client, ok := a.SystemOne.(*systemone.HTTPClient); ok && (client.API != tc.endpoint || client.Key != tc.key) {
			t.Fatal("active client used the wrong service or key")
		}
		log := out.String()
		menu, alias := strings.Index(log, "Decision provider ["), strings.Index(log, "Command alias")
		if menu < 0 || alias < menu || strings.Contains(log, "private-") || strings.Contains(log, "Enter to go back") {
			t.Fatal("incorrect setup prompts or exposed credential")
		}
	}
}

type setupOutput func([]byte) (int, error)

func (f setupOutput) Write(b []byte) (int, error) { return f(b) }

func TestInterruptAtDecisionKeyRestoresEchoAndKeepsConfig(t *testing.T) {
	a, out, _ := contextFixture(t)
	before, err := os.ReadFile(a.Config.Path)
	if err != nil {
		t.Fatal(err)
	}
	master := useTestTerminal(t, a, out)
	fd := int(a.UI.In.(*os.File).Fd())
	echo := func() bool {
		mode, err := unix.IoctlGetTermios(fd, unix.TCGETS)
		if err != nil {
			t.Fatal(err)
		}
		return mode.Lflag&unix.ECHO != 0
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	a.UI.Out = setupOutput(func(b []byte) (int, error) {
		if bytes.Contains(b, []byte("OpenAI Decisions API key")) {
			if echo() {
				t.Fatal("key prompt visible before input was hidden")
			}
			cancel()
		}
		return out.Write(b)
	})
	if _, err := master.WriteString("\nhttp://localhost:11434/api/chat\nlocal\n2\n1\n"); err != nil {
		t.Fatal(err)
	}
	defer master.WriteString("\n") // Release the interrupted terminal reader.
	if err := a.Run(ctx, []string{"setup"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if !echo() || a.Config.RiskAppetite != 0 || a.Config.API == "http://localhost:11434/api/chat" {
		t.Fatal("cancellation left echo disabled or changed the active settings")
	}
	if after, err := os.ReadFile(a.Config.Path); err != nil || !bytes.Equal(before, after) {
		t.Fatal("interrupted setup changed saved settings")
	}
}
