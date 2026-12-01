package cmd

import "testing"

func TestParseSites_GivenOneV2Resource_ThenCloudIDAndURL(t *testing.T) {
	sites, err := parseSites(`{"data":{"resources":[{"cloudId":"c1","url":"https://example.atlassian.net","products":[]}]}}`)
	if err != nil {
		t.Fatalf("parseSites: %v", err)
	}
	want := `[{"cloudId":"c1","url":"https://example.atlassian.net"}]`
	if got := asJSON(t, sites); got != want {
		t.Errorf("sites = %s, want %s", got, want)
	}
}

func TestParseSites_GivenNoResources_ThenEmpty(t *testing.T) {
	sites, err := parseSites(`{"data":{"resources":[]}}`)
	if err != nil {
		t.Fatalf("parseSites: %v", err)
	}
	if len(sites) != 0 {
		t.Errorf("sites = %v, want none", sites)
	}
}

func TestParseSites_GivenNoDataEnvelope_ThenFails(t *testing.T) {
	if _, err := parseSites(`[{"id":"c1"}]`); err == nil {
		t.Error("expected an error for a response without the v2 data envelope")
	}
}
