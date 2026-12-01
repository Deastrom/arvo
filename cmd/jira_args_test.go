package cmd

import (
	"encoding/json"
	"testing"
)

func asJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCreateIssueArgs_GivenType_ThenSendsIssueType(t *testing.T) {
	got := asJSON(t, createIssueArgs("cloud", "P", "S", "Bug", ""))
	want := `{"cloudId":"cloud","issueType":"Bug","projectKey":"P","summary":"S"}`
	if got != want {
		t.Errorf("args = %s, want %s", got, want)
	}
}

func TestTransitionArgs_GivenID_ThenSendsTopLevelTransitionID(t *testing.T) {
	got := asJSON(t, transitionArgs("cloud", "P-1", "31", ""))
	want := `{"cloudId":"cloud","issueIdOrKey":"P-1","transitionId":"31"}`
	if got != want {
		t.Errorf("args = %s, want %s", got, want)
	}
}

func TestTransitionArgs_GivenResolution_ThenSendsResolutionField(t *testing.T) {
	got := asJSON(t, transitionArgs("cloud", "P-1", "31", "Done")["fields"])
	if got != `{"resolution":{"name":"Done"}}` {
		t.Errorf("fields = %s", got)
	}
}
