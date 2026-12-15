package systemone

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
)

// The Decisions API has its own endpoint and model, independent of the one
// generating answers and Bash proposals. Never use the Jev URL for this key.
const (
	OpenAIEndpoint = "https://api.openai.com/v1/decisions"
	OpenAIModel    = "gpt-6-luna"
)

func NewOpenAI(key string, client *http.Client) (*HTTPClient, error) {
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("OpenAI Decisions requires an API key")
	}
	c, err := New(key, OpenAIEndpoint, OpenAIModel, client)
	if err != nil {
		return nil, err
	}
	c.openAI = true
	// This fixed endpoint never needs to redirect. Keep credentials and
	// command details on this exact URL, including for 307 and 308 replies.
	c.Client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c, nil
}

// Send the same small evidence object as Jev. Instructions and choice
// descriptions are fixed by CLAI and separate from the user's data.
func openAIRequest(name string, state any, q question) map[string]any {
	choices := make([]map[string]string, 0, len(q.Criteria))
	for _, value := range slices.Sorted(maps.Keys(q.Criteria)) {
		choices = append(choices, map[string]string{"value": value, "description": q.Criteria[value]})
	}
	return map[string]any{
		"model": OpenAIModel,
		"input": []map[string]any{{
			"role":    "user",
			"content": []map[string]any{{"type": "input_json", "data": state}},
		}},
		"questions": []map[string]any{{
			"name": name, "type": q.Type, "instructions": q.Instructions, "choices": choices,
		}},
	}
}

func openAIAnswer(body []byte, name string) (answer, error) {
	var response struct {
		Error   *json.RawMessage `json:"error"`
		Answers []struct {
			Type          string   `json:"type"`
			Name          string   `json:"name"`
			Choice        string   `json:"choice"`
			Confidence    *float64 `json:"confidence"`
			Probabilities []struct {
				Value       string   `json:"value"`
				Probability *float64 `json:"probability"`
			} `json:"probabilities"`
		} `json:"answers"`
	}
	if err := jsonv2.Unmarshal(body, &response); err != nil {
		return answer{}, errors.New("invalid decision JSON")
	}
	if response.Error != nil {
		return answer{}, errors.New("decision service reported an error")
	}
	if len(response.Answers) != 1 || response.Answers[0].Name != name {
		return answer{}, errors.New("expected one answer matching the submitted question")
	}
	a := response.Answers[0]
	if a.Type == "refusal" {
		return answer{}, errors.New("the decision was refused")
	}
	probabilities := make(map[string]*float64, len(a.Probabilities))
	for _, p := range a.Probabilities {
		if _, duplicate := probabilities[p.Value]; duplicate {
			return answer{}, errors.New("duplicate choice probability")
		}
		probabilities[p.Value] = p.Probability
	}
	return answer{Type: a.Type, Choice: a.Choice, Confidence: a.Confidence, Prob: probabilities}, nil
}
