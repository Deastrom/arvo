package cmd

import "testing"

func TestResolveMCPURL_GivenNoOverride_ThenTargetsV2(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ARVO_MCP_URL", "")
	got, err := resolveMCPURL()
	if err != nil {
		t.Fatalf("resolveMCPURL: %v", err)
	}
	if got != "https://mcp.atlassian.com/v2/mcp" {
		t.Errorf("resolveMCPURL = %q, want https://mcp.atlassian.com/v2/mcp", got)
	}
}
