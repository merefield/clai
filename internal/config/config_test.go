package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestInspectUsesLoadDefaultsWithoutCreatingFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	path := filepath.Join(dir, "clai.cfg")
	inspected, exists, err := Inspect(path)
	if err != nil || exists {
		t.Fatalf("inspect missing file: exists=%t, error=%v", exists, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("inspection created a configuration directory")
	}
	loaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(loaded, inspected) {
		t.Fatalf("inspection differs from first-run defaults: %v", err)
	}
}

func TestInspectPreservesExistingConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.cfg")
	const settings = "api=https://example.test\nagent_max_actions=2 \nagent_appetite=1\nfoo=bar\n"
	if err := os.WriteFile(path, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, exists, err := Inspect(path)
	if err != nil || !exists || cfg.Model != "gpt-4.1" || cfg.AgentMaxActions != 2 || cfg.AgentAppetite != 1 {
		t.Fatalf("incorrect settings: exists=%t, error=%v", exists, err)
	}
	after, err := os.Stat(path)
	if err != nil || before.Mode() != after.Mode() || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("inspection changed file metadata: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != settings {
		t.Fatalf("inspection changed the config: %v", err)
	}
	if _, _, err := Inspect(dir); err == nil {
		t.Fatal("directory treated as a configuration file")
	}
}

func TestLoadCreatesCompatibleDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".config", "clai.cfg")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.API != "https://api.openai.com/v1/chat/completions" {
		t.Fatalf("unexpected API: %s", cfg.API)
	}
	if cfg.Model != "gpt-6-luna" || cfg.Tokens != 500 || cfg.MaxHistoryTurns != 10 {
		t.Fatalf("unexpected defaults: %#v", cfg)
	}
	if !cfg.Markdown {
		t.Fatal("Markdown must be enabled by default")
	}
	if cfg.UseTools {
		t.Fatal("tools must be disabled by default")
	}
	if !cfg.AgentsEnabled || cfg.AgentsMaxBytes != 32768 || cfg.AgentsFileMaxBytes != 16384 || !cfg.SkillsEnabled || !cfg.SkillsAutoActivate || cfg.SkillsMaxActive != 2 || cfg.SkillsMaxIndexChars != 8000 || cfg.SkillsFileMaxBytes != 24576 || cfg.SkillsReferenceMaxBytes != 16384 || cfg.SkillsQuiet {
		t.Fatalf("unexpected local context defaults: %+v", cfg)
	}
	if cfg.SystemOneKey != "" || cfg.SystemOneAPI != "https://api.typesafe.ai/v1/systemone" || cfg.SystemOneModel != "jev-latest" {
		t.Fatalf("unexpected system one defaults: %#v", cfg)
	}
	if cfg.DecisionProvider != "system_one" || cfg.OpenAIDecisionsKey != "" {
		t.Fatal("OpenAI Decisions must be opt-in")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "use_tools=false\n") {
		t.Fatalf("shipped config does not disable tools: %q", contents)
	}
	if cfg.Temperature != nil || !strings.Contains(string(contents), "\ntemp=\n") {
		t.Fatal("the generated config should leave temperature blank")
	}
}

func TestTemperatureSurvivesConfigChangesAndReload(t *testing.T) {
	for _, tc := range []struct {
		line string
		want *float64
	}{
		{"", nil},
		{"temp=", nil},
		{"temp=  \t", nil},
		{"temp=0", new(0.0)},
		{"temp= 0.25 ", new(0.25)},
		{"temp=NaN", new(0.1)},
	} {
		t.Run(tc.line, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "clai.cfg")
			if err := os.WriteFile(path, []byte("key=test\n"+tc.line+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg.Set("model", "gpt-6.2-sol")
			if err := cfg.Save(); err != nil {
				t.Fatal(err)
			}
			cfg, err = Load(path)
			if err != nil {
				t.Fatal(err)
			}
			got := cfg.Temperature
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("temperature changed on save and reload for %q", tc.line)
			}
		})
	}
}

func TestAgentMaxActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clai.cfg")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AgentMaxActions != 10 || cfg.values["agent_max_actions"] != "10" {
		t.Fatal("new config should specify ten agent actions")
	}
	for _, value := range []string{"", "-1", "0", "51", "unlimited", "1.5", "99999999999999999999"} {
		cfg.Set("agent_max_actions", value)
		if cfg.AgentMaxActions != 10 {
			t.Errorf("invalid limit %q gave %d", value, cfg.AgentMaxActions)
		}
	}
	for _, value := range []string{"1", " 1", "1 ", "\t1\t"} {
		cfg.Set("agent_max_actions", value)
		if cfg.AgentMaxActions != 1 {
			t.Errorf("minimum action limit %q was ignored", value)
		}
	}
	cfg.Set("agent_max_actions", "50")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil || reloaded.AgentMaxActions != 50 || reloaded.AgentAppetite != 0 || reloaded.RiskAppetite != 0 {
		t.Fatalf("changing the action limit affected approval policy: %v / %v", reloaded, err)
	}
}

func TestAgentAppetiteRequiresExplicitOptIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.cfg")
	if err := os.WriteFile(path, []byte("key=test\nrisk_appetite=2\nshare_command_results=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.AgentAppetite != 0 || !cfg.AgentAutoOffer || cfg.AgentMaxActions != 10 {
		t.Fatalf("legacy settings enabled automatic tasks: %v / %v", cfg, err)
	}
	for _, invalid := range []string{"", "-1", "2", "true", "auto"} {
		cfg.Set("agent_appetite", invalid)
		if cfg.AgentAppetite != 0 {
			t.Errorf("unexpected opt-in via %q", invalid)
		}
	}
	cfg.Set("agent_appetite", "1")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil || reloaded.AgentAppetite != 1 || reloaded.RiskAppetite != 2 || !reloaded.ShareCommandResults {
		t.Fatalf("agent opt-in altered other policies: %v / %v", reloaded, err)
	}
}

func TestMarkdownSettingSupportsExistingConfigsAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.cfg")
	if err := os.WriteFile(path, []byte("key=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || !cfg.Markdown {
		t.Fatalf("existing configuration did not enable Markdown: %+v, %v", cfg, err)
	}
	cfg.Set("markdown", "false")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(path)
	if err != nil || cfg.Markdown {
		t.Fatalf("Markdown opt-out did not persist: %+v, %v", cfg, err)
	}
	cfg.Set("markdown", "invalid")
	if !cfg.Markdown {
		t.Fatal("invalid setting did not fall back to the default")
	}
}

func TestLocalContextSettingsAreOptionalAndBounded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.cfg")
	if err := os.WriteFile(path, []byte("key=test\nuse_tools=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AgentsEnabled || !cfg.SkillsEnabled || !cfg.ProjectFilesEnabled || !cfg.AgentAutoOffer || cfg.UseTools {
		t.Fatal("old configuration needs a migration or enables external tools")
	}
	for _, key := range []string{"agents_max_bytes", "agents_file_max_bytes", "skills_max_index_chars", "skills_max_active", "skills_file_max_bytes", "skills_reference_max_bytes"} {
		cfg.Set(key, "999999999")
	}
	if cfg.AgentsMaxBytes != 4<<20 || cfg.AgentsFileMaxBytes != 1<<20 || cfg.SkillsMaxIndexChars != 65536 || cfg.SkillsMaxActive != 8 || cfg.SkillsFileMaxBytes != 1<<20 || cfg.SkillsReferenceMaxBytes != 16384 {
		t.Fatal("hard context limits were not applied")
	}
	cfg.Set("agents_enabled", "false")
	cfg.Set("project_files_enabled", "false")
	cfg.Set("agent_auto_offer", "false")
	cfg.Set("skills_enabled", "false")
	cfg.Set("skills_max_active", "0")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil || reloaded.AgentsEnabled || reloaded.ProjectFilesEnabled || reloaded.AgentAutoOffer || reloaded.SkillsEnabled || reloaded.SkillsMaxActive != 0 {
		t.Fatalf("local context settings did not persist: %+v, %v", reloaded, err)
	}
}

func TestSetSavePreservesEqualsInValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clai.cfg")
	if err := os.WriteFile(path, []byte("key=a=b=c\nrisk_appetite=9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Key != "a=b=c" || cfg.RiskAppetite != 0 {
		t.Fatalf("normalization failed: %#v", cfg)
	}
	cfg.Set("model", "gpt-test")
	cfg.Set("use_tools", "true")
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Key != "a=b=c" || reloaded.Model != "gpt-test" || !reloaded.UseTools {
		t.Fatalf("save mismatch: %#v", reloaded)
	}
}

func TestEnsureSecuresAnExistingRegularConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clai.cfg")
	if err := os.WriteFile(path, []byte("key=secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}

func TestEnsureRejectsNonRegularConfigPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clai.cfg")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(path); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("Ensure error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o755) {
		t.Fatalf("directory was modified: mode=%v", info.Mode())
	}
}

func TestEnsureRejectsConfigSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.cfg")
	path := filepath.Join(dir, "clai.cfg")
	if err := os.WriteFile(target, []byte("key=secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(path); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("Ensure error = %v", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Fatalf("symlink target mode changed to %o", info.Mode().Perm())
	}
}

func TestFloatValueRejectsNonFiniteValues(t *testing.T) {
	for _, value := range []string{"NaN", "+Inf", "-Inf", "Infinity"} {
		if got := floatValue(value, 0.1); got != 0.1 {
			t.Errorf("floatValue(%q) = %v, want fallback", value, got)
		}
	}
	if got := floatValue("0.25", 0.1); got != 0.25 {
		t.Fatalf("finite value = %v", got)
	}
}

func TestDecisionSettingsAllowSpaceAroundEquals(t *testing.T) {
	for _, tc := range []struct{ input, provider, override string }{
		{"decision_provider = off\n", "off", ""},
		{"\tdecision_provider = openai\n", "openai", ""},
		{"decision_provider=openai\nopenai_decisions_key = test-key\n", "openai", "test-key"},
	} {
		path := filepath.Join(t.TempDir(), "clai.cfg")
		if err := os.WriteFile(path, []byte("system_one_key=saved\ndecision_provider=system_one\n"+tc.input), 0o600); err != nil {
			t.Fatal(err)
		}
		for n := range 2 {
			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if cfg.DecisionProvider != tc.provider || cfg.OpenAIDecisionsKey != tc.override {
				t.Errorf("got wrong provider or key source on read %d for %q", n+1, tc.input)
			}
			if err := cfg.Save(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
