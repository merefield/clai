package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/provider"
	"github.com/merefield/clai/internal/runner"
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
				{"clai setup", "Change your key, provider, model or command approvals."},
				{"clai context show", "Inspect local guidance and skills."},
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
		if runner.InsideCLAI() {
			return errors.New(runner.NestedAgentError)
		}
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
	audit := "Off"
	if systemone.Configured(cfg.SystemOneKey, cfg.SystemOneAPI, cfg.SystemOneModel) {
		audit = "System One · " + providerHost(cfg.SystemOneAPI)
	} else if strings.TrimSpace(cfg.SystemOneKey) != "" && strings.TrimSpace(cfg.SystemOneModel) != "" {
		audit = "Invalid system_one_api"
	}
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
	return console.Guide(title, cfg.Path,
		ui.Group{Title: "Provider", Rows: [][2]string{
			{"Host", providerHost(cfg.API)},
			{"Model", cfg.Model},
			{"API key", key},
			{"Risk audit", audit},
		}},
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

func onOff(enabled bool) string {
	if enabled {
		return "On"
	}
	return "Off"
}
