package app

import (
	"fmt"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/systemone"
	"github.com/merefield/clai/internal/ui"
)

// ConfigCommand runs before normal startup so even a missing API key, an
// invalid auditor setting or an unreadable history cannot start setup or
// prevent inspection. In an interactive session use the settings in memory.
func ConfigCommand(console *ui.Console, cfg *config.Config, args []string) error {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help")) ||
		(len(args) == 2 && args[0] == "show" && (args[1] == "--help" || args[1] == "-h")) {
		return console.Guide("CLAI configuration", "Inspect settings locally. No API key or network connection required.",
			ui.Group{Title: "Commands", Rows: [][2]string{
				{"clai config show", "Find the config file and see active settings."},
				{"clai setup", "Change your key, model, command approvals or decision provider."},
				{"clai context show", "Inspect local guidance and skills."},
			}},
			ui.Group{Title: "Intent and risk review", Rows: [][2]string{
				{"decision_provider", "Choose system_one (Jev), openai (Decisions) or off."},
				{"openai_decisions_key", "Optional with OpenAI as the main provider. Required for other providers using Decisions."},
				{"system_one_key", "Enable Jev with a separate System One key."},
			}},
			ui.Group{Title: "Settings", Rows: [][2]string{
				{"risk_appetite", "0 asks every time. 1 runs green. 2 runs green and amber."},
				{"agent_auto_offer", "Offer agent mode for multi-step requests."},
				{"agent_appetite", "0 asks first. 1 starts tasks and shares results."},
				{"agent_max_actions", "Allow 1 to 50 actions per task. The default is 10."},
			}})
	}
	if len(args) != 1 || args[0] != "show" {
		return fmt.Errorf("usage: clai config show or clai config --help")
	}
	title := "CLAI configuration"
	if cfg == nil {
		path, err := config.DefaultPath()
		if err != nil {
			return err
		}
		var exists bool
		cfg, exists, err = config.Inspect(path)
		if err != nil {
			return fmt.Errorf("read configuration: %w", err)
		}
		if !exists {
			title += " · defaults (no file yet)"
		}
	}
	return showConfig(console, title, cfg)
}

// Only display explicitly chosen fields. Configs can contain credentials in
// both endpoint URLs, custom prompts and unrecognised third-party settings.
func showConfig(console *ui.Console, title string, cfg *config.Config) error {
	key := "Not set · run clai setup"
	if cfg.Key != "" {
		key = "Set"
	}
	providerGroup := ui.Group{Title: "Provider", Rows: [][2]string{
		{"Host", providerHost(cfg.API)},
		{"Model", cfg.Model},
		{"API key", key},
	}}
	providerGroup.Rows = append(providerGroup.Rows, decisionRows(cfg)...)
	consent := "Ask before starting and sharing results"
	if cfg.AgentAppetite == 1 {
		consent = "Start and share results automatically"
	}
	danger := "Confirm once"
	if cfg.ConfirmDangerousCommands {
		danger = "Confirm twice"
	}
	project := "Off"
	tools := onOff(cfg.UseTools)
	supportsTools := provider.New(cfg, nil).SupportsTools()
	if cfg.ProjectFilesEnabled {
		switch {
		case supportsTools:
			project = "Ask first or use --project"
		case config.IsOpenAIEndpoint(cfg.API):
			project = "Unavailable · switch to the Responses API"
		default:
			project = "Unavailable with this provider"
		}
	}
	if cfg.UseTools && !supportsTools {
		tools = "Unavailable with this provider"
	}
	skills := "Off"
	if cfg.SkillsEnabled {
		skills = "Explicit selection"
		if cfg.SkillsAutoActivate && cfg.SkillsMaxActive > 0 {
			skills = "Automatic"
		}
	}
	return console.Guide(title, cfg.Path, providerGroup,
		ui.Group{Title: "Commands and agent mode", Rows: [][2]string{
			{"Risk appetite", fmt.Sprintf("%d · %s", cfg.RiskAppetite, commandPolicy(cfg.RiskAppetite))},
			{"Danger zone", danger},
			{"Agent offers", onOff(cfg.AgentAutoOffer)},
			{"Agent consent", consent},
			{"Action limit", actionCount(cfg.AgentMaxActions) + " per task"},
			{"Final check", "Always ask"},
		}},
		ui.Group{Title: "Access and sharing", Rows: [][2]string{
			{"Project files", project},
			{"AGENTS.md", onOff(cfg.AgentsEnabled)},
			{"Skills", skills},
			{"External tools", tools},
			{"Send folder path", onOff(cfg.ExposeCurrentDir)},
			{"Result sharing", onOff(cfg.ShareCommandResults) + " for ordinary commands · on for agent tasks"},
		}})
}

func decisionRows(cfg *config.Config) [][2]string {
	if cfg.DecisionProvider == "openai" {
		source := "Reuses main OpenAI key"
		if _, err := openAIDecisionsKey(cfg); err != nil {
			source = "Missing · " + err.Error()
		} else if cfg.OpenAIDecisionsKey != "" {
			source = "Separate OpenAI key"
		}
		return [][2]string{
			{"Risk audit", decisionLabel(cfg)},
			{"Decision model", systemone.OpenAIModel},
			{"Decision key", source},
		}
	}
	client, err := newDecisionClient(cfg, nil)
	switch {
	case err != nil && cfg.DecisionProvider == "system_one":
		return [][2]string{{"Risk audit", "Invalid system_one_api"}}
	case err != nil:
		return [][2]string{{"Risk audit", "Invalid decision_provider"}}
	case client == nil:
		return [][2]string{{"Risk audit", "Off"}}
	default:
		return [][2]string{{"Risk audit", decisionLabel(cfg)}}
	}
}

func onOff(enabled bool) string {
	if enabled {
		return "On"
	}
	return "Off"
}
