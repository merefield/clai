package app

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/merefield/clai/internal/config"
	"github.com/merefield/clai/internal/systemone"
)

// Reuse the main key only for the official HTTPS origin. A compatible API,
// local model or System One server may have a completely unrelated secret.
func openAIDecisionsKey(cfg *config.Config) (string, error) {
	if cfg.OpenAIDecisionsKey != "" {
		return cfg.OpenAIDecisionsKey, nil
	}
	u, err := url.Parse(cfg.API)
	if err != nil || u.Scheme != "https" || u.User != nil ||
		(!strings.EqualFold(u.Host, "api.openai.com") && !strings.EqualFold(u.Host, "api.openai.com:443")) {
		return "", errors.New("set openai_decisions_key for this main endpoint")
	}
	if strings.TrimSpace(cfg.Key) == "" {
		return "", errors.New("run clai setup or set openai_decisions_key")
	}
	return cfg.Key, nil
}

// Build exactly one router and auditor. Never fall back to another service
// (or disable auditing) if the selected provider cannot be configured.
func newDecisionClient(cfg *config.Config, client *http.Client) (systemone.Client, error) {
	switch cfg.DecisionProvider {
	case "off":
		return nil, nil
	case "openai":
		key, err := openAIDecisionsKey(cfg)
		if err != nil {
			return nil, err
		}
		return systemone.NewOpenAI(key, client)
	case "", "system_one":
		if strings.TrimSpace(cfg.SystemOneKey) == "" || strings.TrimSpace(cfg.SystemOneModel) == "" {
			return nil, nil
		}
		return systemone.New(cfg.SystemOneKey, cfg.SystemOneAPI, cfg.SystemOneModel, client)
	default:
		return nil, errors.New("invalid decision_provider. Choose system_one, openai or off")
	}
}

func decisionName(cfg *config.Config) string {
	if cfg.DecisionProvider == "openai" {
		return "OpenAI Decisions"
	}
	return "System One"
}

func decisionError(cfg *config.Config, action string, err error) error {
	// Preserve existing Jev diagnostics. Decisions errors already identify the service.
	if cfg.DecisionProvider != "openai" {
		action += " with system one"
	}
	return fmt.Errorf("%s: %w", action, err)
}

func decisionHost(cfg *config.Config) string {
	if cfg.DecisionProvider == "openai" {
		return providerHost(systemone.OpenAIEndpoint)
	}
	return providerHost(cfg.SystemOneAPI)
}

func decisionLabel(cfg *config.Config) string {
	return decisionName(cfg) + " · " + decisionHost(cfg)
}
