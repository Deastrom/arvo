package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Issuer is the authorization server that /v2/mcp's protected-resource
// metadata names. Tokens and client_ids from any other issuer (e.g. the
// retired v1 server at mcp.atlassian.com) are not accepted by v2.
const Issuer = "https://auth.atlassian.com/VCeDsk8ZHncYF1g234fKtc4lNipbBhu3"

// DefaultScopes is v2's advertised scopes_supported, requested in full
// because a standard MCP client does so when WWW-Authenticate names none.
var DefaultScopes = []string{
	"read:me",
	"read:account",
	"offline_access",
	"email",
	"read:jira:agent-interface",
	"write:jira:agent-interface",
	"search:jira:agent-interface",
	"delete:jira:agent-interface",
	"manage:jira:agent-interface",
	"read:confluence:agent-interface",
	"write:confluence:agent-interface",
	"search:confluence:agent-interface",
	"search:rovo:agent-interface",
	"search:code:agent-interface",
	"read:jsm:agent-interface",
	"write:jsm:agent-interface",
	"read:all:twg",
	"write:all:twg",
	"read:goals:agent-interface",
	"write:goals:agent-interface",
	"read:projects:agent-interface",
	"write:projects:agent-interface",
	"read:bitbucket:agent-interface",
	"write:bitbucket:agent-interface",
	"read:loom:agent-interface",
	"write:loom:agent-interface",
	"read:talent:agent-interface",
	"write:talent:agent-interface",
	"read:jira-align:agent-interface",
	"write:jira-align:agent-interface",
	"read:teams:agent-interface",
	"write:teams:agent-interface",
	"read:artifacts:agent-interface",
	"write:artifacts:agent-interface",
	"read:capacity-planning:agent-interface",
	"write:capacity-planning:agent-interface",
	"read:focus:agent-interface",
	"write:focus:agent-interface",
	"read:assets:agent-interface",
	"write:assets:agent-interface",
}

const (
	tokenURL     = "https://auth.atlassian.com/oauth/token"
	registerURL  = Issuer + "/dcr/register"
	authorizeURL = "https://auth.atlassian.com/authorize"
	callbackPort = "19876"
	callbackPath = "/mcp/oauth/callback"
	redirectURI  = "http://127.0.0.1:19876/mcp/oauth/callback"
)

// AuthorizeURL builds the browser authorization URL. Empty scopes means
// DefaultScopes.
func AuthorizeURL(clientID, challenge, state string, scopes []string) string {
	if len(scopes) == 0 {
		scopes = DefaultScopes
	}
	return fmt.Sprintf(
		"%s?response_type=code&client_id=%s&redirect_uri=%s&code_challenge=%s&code_challenge_method=S256&state=%s&scope=%s",
		authorizeURL,
		url.QueryEscape(clientID),
		url.QueryEscape(redirectURI),
		challenge,
		state,
		url.QueryEscape(strings.Join(scopes, " ")),
	)
}

// ReusableClientID returns the saved client_id when it was registered with
// Issuer, or "" so that login registers a fresh one.
func ReusableClientID(existing *Tokens) string {
	if existing == nil || existing.Issuer != Issuer {
		return ""
	}
	return existing.ClientID
}

// Register performs RFC 7591 dynamic client registration.
// Returns a client_id on success.
func Register(clientName string) (string, error) {
	payload := map[string]any{
		"client_name":                clientName,
		"client_uri":                 "https://github.com/Deastrom/arvo",
		"redirect_uris":              []string{redirectURI},
		"token_endpoint_auth_method": "none",
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
	}
	body, _ := json.Marshal(payload)
	resp, err := http.Post(registerURL, "application/json", strings.NewReader(string(body)))
	if err != nil {
		return "", fmt.Errorf("register: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("register: status %d: %s", resp.StatusCode, b)
	}
	var result struct {
		ClientID string `json:"client_id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("register decode: %w", err)
	}
	if result.ClientID == "" {
		return "", fmt.Errorf("register: empty client_id in response")
	}
	return result.ClientID, nil
}

// Login performs the full OAuth 2.1 + PKCE authorization code flow.
// clientID may be empty — if so, dynamic registration is attempted first.
// Empty scopes means DefaultScopes.
func Login(clientID string, scopes []string) (*Tokens, error) {
	var err error
	if clientID == "" {
		clientID, err = Register("arvo")
		if err != nil {
			return nil, fmt.Errorf("dynamic registration failed (set client_id in ~/.config/arvo/config.json): %w", err)
		}
	}

	// PKCE
	verifier, challenge, err := pkce()
	if err != nil {
		return nil, err
	}

	// Spin up local callback server on the fixed port 127.0.0.1:19876.
	// This must match the redirect_uri registered with Atlassian exactly.
	listener, err := net.Listen("tcp", "127.0.0.1:"+callbackPort)
	if err != nil {
		return nil, fmt.Errorf("callback listener (port %s in use?): %w", callbackPort, err)
	}

	// Build authorization URL.
	state := randomState()
	authURL := AuthorizeURL(clientID, challenge, state, scopes)

	fmt.Printf("Opening browser for Atlassian login...\nIf the browser does not open, visit:\n%s\n", authURL)
	_ = openBrowser(authURL)

	// Wait for callback.
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc(callbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			errCh <- fmt.Errorf("state mismatch")
			http.Error(w, "state mismatch", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			errCh <- fmt.Errorf("no code in callback")
			http.Error(w, "missing code", http.StatusBadRequest)
			return
		}
		fmt.Fprintln(w, "Login successful. You can close this tab.")
		codeCh <- code
	})

	srv := &http.Server{
		Handler:     mux,
		ReadTimeout: 10 * time.Second,
	}
	go func() { _ = srv.Serve(listener) }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var code string
	select {
	case code = <-codeCh:
	case e := <-errCh:
		_ = srv.Shutdown(context.Background())
		return nil, e
	case <-ctx.Done():
		_ = srv.Shutdown(context.Background())
		return nil, fmt.Errorf("login timed out waiting for browser callback")
	}
	_ = srv.Shutdown(context.Background())

	return exchangeCode(clientID, code, verifier, redirectURI)
}

// Refresh exchanges a refresh token for a new access token.
func Refresh(t *Tokens) (*Tokens, error) {
	endpoint := tokenURL
	if t.TokenURL != "" {
		endpoint = t.TokenURL
	}
	vals := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {t.RefreshToken},
		"client_id":     {t.ClientID},
	}
	resp, err := http.PostForm(endpoint, vals)
	if err != nil {
		return nil, fmt.Errorf("refresh: %w", err)
	}
	defer resp.Body.Close()
	return parseTokenResponse(t.ClientID, resp)
}

func exchangeCode(clientID, code, verifier, redirectURI string) (*Tokens, error) {
	vals := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"code_verifier": {verifier},
		"redirect_uri":  {redirectURI},
	}
	resp, err := http.PostForm(tokenURL, vals)
	if err != nil {
		return nil, fmt.Errorf("token exchange: %w", err)
	}
	defer resp.Body.Close()
	return parseTokenResponse(clientID, resp)
}

func parseTokenResponse(clientID string, resp *http.Response) (*Tokens, error) {
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token endpoint: status %d: %s", resp.StatusCode, b)
	}
	var tr struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, fmt.Errorf("token decode: %w", err)
	}
	expiry := time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	if tr.ExpiresIn == 0 {
		expiry = time.Now().Add(3600 * time.Second) // sensible default
	}
	return &Tokens{
		ClientID:     clientID,
		Issuer:       Issuer,
		AccessToken:  tr.AccessToken,
		RefreshToken: tr.RefreshToken,
		ExpiresAt:    expiry,
	}, nil
}

// EnsureValid returns a valid token, refreshing if necessary.
// Callers should SaveTokens after this if the returned token differs.
func EnsureValid(t *Tokens) (*Tokens, bool, error) {
	if t.Issuer != Issuer {
		return nil, false, fmt.Errorf("saved login is from a retired Atlassian auth server — run `arvo auth login`")
	}
	if !t.IsExpired() {
		return t, false, nil
	}
	if t.RefreshToken == "" {
		return nil, false, fmt.Errorf("access token expired and no refresh token — run `arvo auth login`")
	}
	refreshed, err := Refresh(t)
	if err != nil {
		return nil, false, fmt.Errorf("token refresh failed — run `arvo auth login`: %w", err)
	}
	return refreshed, true, nil
}

// pkce generates a code_verifier and S256 code_challenge.
func pkce() (verifier, challenge string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("pkce rand: %w", err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func randomState() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func openBrowser(u string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", u).Start()
	case "linux":
		return exec.Command("xdg-open", u).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
	default:
		return fmt.Errorf("unsupported platform")
	}
}
