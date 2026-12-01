package format

import (
	"fmt"
	"io"
)

// Transition is a single valid Jira workflow transition.
type Transition struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ParseTransitions extracts transitions from an executeRead
// listJiraIssueTransitions response.
func ParseTransitions(text string) ([]Transition, error) {
	data, err := decodeV2(text, "transitions")
	if err != nil {
		return nil, err
	}
	items, err := requireArray(data, "transitions", "transitions")
	if err != nil {
		return nil, err
	}
	out := make([]Transition, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id := strVal(m, "id")
		if id == "" {
			continue // skip malformed transitions with no ID
		}
		out = append(out, Transition{
			ID:   id,
			Name: strVal(m, "name"),
		})
	}
	return out, nil
}

// PrintTransitions writes a simple ID → Name table to w.
func PrintTransitions(w io.Writer, transitions []Transition) {
	fmt.Fprintf(w, "%-8s  %s\n", "ID", "NAME")
	fmt.Fprintf(w, "%-8s  %s\n", "--------", "----")
	for _, t := range transitions {
		fmt.Fprintf(w, "%-8s  %s\n", t.ID, t.Name)
	}
}
