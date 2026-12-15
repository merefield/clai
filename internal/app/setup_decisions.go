package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/systemone"
	"github.com/merefield/clai/internal/ui"
)

func decisionDefault(cfg *config.Config) string {
	switch cfg.DecisionProvider {
	case "off":
		return "0"
	case "openai":
		return "1"
	case "", "system_one":
		// Fresh and older configs select System One but only use it with a key.
		if strings.TrimSpace(cfg.SystemOneKey) == "" {
			return "0"
		}
		return "2"
	default:
		return ""
	}
}

func setupDecisionProvider(ctx context.Context, console *ui.Console, cfg *config.Config) error {
	_, openAIErr := openAIDecisionsKey(cfg)
	openAIKey := "main OpenAI key"
	if openAIErr != nil {
		openAIKey = "OpenAI key required"
	} else if cfg.OpenAIDecisionsKey != "" {
		openAIKey = "saved separate key"
	}
	jevKey := "saved Jev key"
	needJevKey := strings.TrimSpace(cfg.SystemOneKey) == ""
	validJev := systemone.ValidEndpoint(cfg.SystemOneAPI) && strings.TrimSpace(cfg.SystemOneModel) != ""
	if needJevKey {
		jevKey = "Jev key required"
	}
	jev := cfg.SystemOneModel + " · " + providerHost(cfg.SystemOneAPI) + " · " + jevKey
	if !validJev {
		jev = "check system_one_api and system_one_model"
	}
	console.Notice("Intent routing and risk review · optional",
		"If enabled, the service receives your request, proposed commands, risk labels and explanations. Extra API calls may cost money.\n\n"+
			"0  Off · keep saved keys\n"+
			"1  OpenAI Decisions · "+systemone.OpenAIModel+" · "+providerHost(systemone.OpenAIEndpoint)+" · "+openAIKey+"\n"+
			"2  TypeSafe Jev · "+jev)

	current := decisionDefault(cfg)
	prompt := "Decision provider (0, 1 or 2): "
	if current != "" {
		prompt = "Decision provider [" + current + "]: "
	}
	for {
		choice, err := console.PromptContext(ctx, prompt)
		if err != nil {
			return fmt.Errorf("select decision provider: %w", err)
		}
		if choice == "" {
			if current == "0" {
				// Keep legacy activation by system_one_key on an untouched config.
				return nil
			}
			choice = current
		}
		var provider, keyName, label string
		switch strings.ToLower(choice) {
		case "0", "off":
			provider = "off"
		case "1", "openai", "decisions", "openai decisions":
			provider = "openai"
			if openAIErr != nil {
				keyName, label = "openai_decisions_key", "OpenAI Decisions API key"
			}
		case "2", "system_one", "jev", "typesafe jev":
			if !validJev {
				console.Error("Check system_one_api and system_one_model in your config or choose another provider.")
				continue
			}
			provider = "system_one"
			if needJevKey {
				keyName, label = "system_one_key", "TypeSafe Jev API key"
			}
		default:
			console.Error("Choose 0 for Off, 1 for OpenAI Decisions or 2 for TypeSafe Jev.")
			continue
		}
		if keyName != "" {
			key, err := console.Secret(ctx, label+" (Enter to go back): ")
			if err != nil {
				return fmt.Errorf("read %s: %w", label, err)
			}
			if key == "" {
				continue
			}
			cfg.Set(keyName, key)
		}
		cfg.Set("decision_provider", provider)
		return nil
	}
}
