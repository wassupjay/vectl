package wirepod

import (
	"encoding/json"
	"fmt"
	"strings"
)

// CustomIntent mirrors wire-pod's vars.CustomIntent JSON schema.
type CustomIntent struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Utterances  []string     `json:"utterances"`
	Intent      string       `json:"intent"`
	Params      IntentParams `json:"params"`
	Exec        string       `json:"exec"`
	ExecArgs    []string     `json:"execargs"`
	LuaScript   string       `json:"luascript"`
}

// IntentParams mirrors wire-pod's vars.IntentParams.
type IntentParams struct {
	ParamName  string `json:"paramname"`
	ParamValue string `json:"paramvalue"`
}

// numberedIntent wraps a CustomIntent with the 1-based index that
// edit_custom_intent and remove_custom_intent require.
type numberedIntent struct {
	Number int `json:"number"`
	CustomIntent
}

// GetCustomIntents fetches all custom intents. Returns an empty slice when
// none exist yet (wire-pod replies with a plain-text message, not JSON).
func (c *Client) GetCustomIntents() ([]CustomIntent, error) {
	body, err := c.get(c.BaseURL + "/api/get_custom_intents_json")
	if err != nil {
		// wire-pod replies HTTP 400 "you must create an intent first"
		// when no custom intents exist yet.
		if strings.Contains(body, "must create an intent") {
			return []CustomIntent{}, nil
		}
		return nil, err
	}
	if !strings.HasPrefix(body, "[") {
		return []CustomIntent{}, nil
	}
	var intents []CustomIntent
	if err := json.Unmarshal([]byte(body), &intents); err != nil {
		return nil, fmt.Errorf("parsing custom intents: %w", err)
	}
	return intents, nil
}

// AddCustomIntent creates a new custom intent.
func (c *Client) AddCustomIntent(in CustomIntent) error {
	return c.postIntentJSON("/api/add_custom_intent", in)
}

// EditCustomIntent replaces the intent at 1-based index number.
func (c *Client) EditCustomIntent(number int, in CustomIntent) error {
	return c.postIntentJSON("/api/edit_custom_intent", numberedIntent{Number: number, CustomIntent: in})
}

// RemoveCustomIntent deletes the intent at 1-based index number.
// Removal reindexes the list — delete in descending order when batching.
func (c *Client) RemoveCustomIntent(number int) error {
	return c.postIntentJSON("/api/remove_custom_intent", map[string]int{"number": number})
}

func (c *Client) postIntentJSON(path string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	body, err := c.post(c.BaseURL+path, "application/json", strings.NewReader(string(data)))
	if err != nil {
		return err
	}
	lower := strings.ToLower(body)
	if strings.Contains(lower, "error") || strings.Contains(lower, "invalid") {
		return fmt.Errorf("%s: wire-pod replied %q", path, body)
	}
	return nil
}
