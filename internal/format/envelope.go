package format

import (
	"encoding/json"
	"fmt"
)

// decodeV2 parses an Atlassian MCP v2 tool response and returns its "data"
// payload. A missing envelope is an error rather than an empty result, so a
// future shape change surfaces on the first run instead of as blank output.
func decodeV2(text, what string) (map[string]any, error) {
	var raw map[string]any
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return nil, fmt.Errorf("parse %s: %w", what, err)
	}
	data, ok := raw["data"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("parse %s: v2 response missing \"data\" envelope", what)
	}
	return data, nil
}

// requireArray returns data[key] as a slice, or an error naming the path.
func requireArray(data map[string]any, key, what string) ([]any, error) {
	items, ok := data[key].([]any)
	if !ok {
		return nil, fmt.Errorf("parse %s: v2 response missing %q", what, "data."+key)
	}
	return items, nil
}
