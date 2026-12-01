package auth_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Deastrom/arvo/internal/auth"
)

func authorizeQuery(t *testing.T, scopes []string) url.Values {
	t.Helper()
	u, err := url.Parse(auth.AuthorizeURL("cid", "challenge", "state", scopes))
	if err != nil {
		t.Fatalf("parse authorize URL: %v", err)
	}
	return u.Query()
}

func TestAuthorizeURL_GivenV2_WhenBuilt_ThenTargetsV2AuthorizeEndpoint(t *testing.T) {
	u, err := url.Parse(auth.AuthorizeURL("cid", "challenge", "state", nil))
	if err != nil {
		t.Fatalf("parse authorize URL: %v", err)
	}
	got := u.Scheme + "://" + u.Host + u.Path
	if got != "https://auth.atlassian.com/authorize" {
		t.Errorf("authorize endpoint = %q, want https://auth.atlassian.com/authorize", got)
	}
}

func TestAuthorizeURL_GivenNoConfiguredScopes_WhenBuilt_ThenRequestsDefaultScopes(t *testing.T) {
	got := authorizeQuery(t, nil).Get("scope")
	want := strings.Join(auth.DefaultScopes, " ")
	if got != want {
		t.Errorf("scope = %q, want %q", got, want)
	}
}

func TestDefaultScopes_GivenV2ScopesSupported_ThenListsAll40(t *testing.T) {
	if len(auth.DefaultScopes) != 40 {
		t.Errorf("len(DefaultScopes) = %d, want 40", len(auth.DefaultScopes))
	}
}

func TestAuthorizeURL_GivenConfiguredScopes_WhenBuilt_ThenRequestsExactlyThose(t *testing.T) {
	got := authorizeQuery(t, []string{"offline_access", "read:jira:agent-interface"}).Get("scope")
	if got != "offline_access read:jira:agent-interface" {
		t.Errorf("scope = %q, want %q", got, "offline_access read:jira:agent-interface")
	}
}

func TestReusableClientID_GivenV2Issuer_ThenReusesSavedClientID(t *testing.T) {
	got := auth.ReusableClientID(&auth.Tokens{ClientID: "cid", Issuer: auth.Issuer})
	if got != "cid" {
		t.Errorf("ReusableClientID = %q, want cid", got)
	}
}

func TestReusableClientID_GivenNoIssuer_ThenForcesRegistration(t *testing.T) {
	got := auth.ReusableClientID(&auth.Tokens{ClientID: "v1-cid"})
	if got != "" {
		t.Errorf("ReusableClientID = %q, want empty", got)
	}
}

func TestEnsureValid_GivenUnexpiredV1Token_ThenRequiresRelogin(t *testing.T) {
	tok := &auth.Tokens{AccessToken: "v1", ExpiresAt: time.Now().Add(time.Hour)}
	_, _, err := auth.EnsureValid(tok)
	if err == nil || !strings.Contains(err.Error(), "arvo auth login") {
		t.Errorf("EnsureValid error = %v, want one telling the user to run `arvo auth login`", err)
	}
}

func TestEnsureValid_GivenExpiredV1Token_ThenMakesNoRefreshRequest(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()
	tok := &auth.Tokens{
		AccessToken:  "v1",
		RefreshToken: "v1-refresh",
		ExpiresAt:    time.Now().Add(-time.Hour),
		TokenURL:     srv.URL,
	}
	_, _, _ = auth.EnsureValid(tok)
	if hits.Load() != 0 {
		t.Errorf("token endpoint hit %d times, want 0", hits.Load())
	}
}
