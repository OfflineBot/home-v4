package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"home-v4/backend/services/db"
	store "home-v4/backend/store/auth"
)

// Single sign-on through an OpenID Connect provider (Pocket ID). The backend
// is a confidential client: it runs the authorization code flow with PKCE,
// reads the user from the provider's userinfo endpoint over TLS and matches
// preferred_username to an existing account. Nobody is created here: an
// account has to exist and be approved before it can sign in this way.
//
// The flow ends in a one-time code instead of the session token, so the token
// never shows up in a URL: the website or the app trades the code for it.

const (
	SSOTargetWeb = "web"
	SSOTargetApp = "app"

	// the app registers this scheme for its sign-in callback
	appCallback = "offlinebot-home://sso"

	ssoFlowTTL     = 10 * time.Minute
	ssoExchangeTTL = time.Minute
	ssoHTTPTimeout = 10 * time.Second
)

var (
	ErrSSODisabled   = errors.New("single sign-on is not configured")
	ErrSSOState      = errors.New("unknown or expired sign-in")
	ErrSSOProvider   = errors.New("identity provider failed")
	ErrSSONoAccount  = errors.New("no account for this identity")
	ErrSSOBadCode    = errors.New("unknown or expired code")
	ErrSSOBadTarget  = errors.New("unknown sign-in target")
	errSSONoUsername = errors.New("userinfo carries no preferred_username")
)

type ssoConfig struct {
	issuer       string
	clientID     string
	clientSecret string
	redirectURL  string
	label        string
}

type ssoEndpoints struct {
	Authorization string `json:"authorization_endpoint"`
	Token         string `json:"token_endpoint"`
	Userinfo      string `json:"userinfo_endpoint"`
}

type ssoFlow struct {
	verifier string
	target   string
	expires  time.Time
}

type ssoGrant struct {
	token     string
	expiresAt time.Time
	expires   time.Time
}

var (
	sso       *ssoConfig
	ssoClient = &http.Client{Timeout: ssoHTTPTimeout}

	ssoMu        sync.Mutex
	ssoDiscovery *ssoEndpoints
	ssoFlows     = map[string]ssoFlow{}
	ssoGrants    = map[string]ssoGrant{}
)

func setupSSO() {
	ssoMu.Lock()
	sso = nil
	ssoDiscovery = nil
	clear(ssoFlows)
	clear(ssoGrants)
	ssoMu.Unlock()

	cfg := &ssoConfig{
		issuer:       strings.TrimSuffix(os.Getenv("OIDC_ISSUER"), "/"),
		clientID:     os.Getenv("OIDC_CLIENT_ID"),
		clientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
		redirectURL:  os.Getenv("OIDC_REDIRECT_URL"),
		label:        os.Getenv("OIDC_LABEL"),
	}
	if cfg.issuer == "" || cfg.clientID == "" || cfg.clientSecret == "" || cfg.redirectURL == "" {
		return
	}
	if cfg.label == "" {
		cfg.label = "Pocket ID"
	}
	sso = cfg
}

// SSOInfo tells the login pages whether to offer the button and what to call it.
func SSOInfo() (bool, string) {
	if sso == nil {
		return false, ""
	}
	return true, sso.label
}

// SSOStart opens a sign-in and returns the provider URL to send the browser to
// and the state, which the caller also binds to the browser with a cookie.
func SSOStart(ctx context.Context, target string) (string, string, error) {
	if sso == nil {
		return "", "", ErrSSODisabled
	}
	if target != SSOTargetWeb && target != SSOTargetApp {
		return "", "", ErrSSOBadTarget
	}

	endpoints, err := discover(ctx)
	if err != nil {
		return "", "", err
	}

	state, err := randomString()
	if err != nil {
		return "", "", err
	}
	verifier, err := randomString()
	if err != nil {
		return "", "", err
	}

	ssoMu.Lock()
	pruneSSO(time.Now())
	ssoFlows[state] = ssoFlow{verifier: verifier, target: target, expires: time.Now().Add(ssoFlowTTL)}
	ssoMu.Unlock()

	challenge := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {sso.clientID},
		"redirect_uri":          {sso.redirectURL},
		"scope":                 {"openid profile"},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
	}

	return endpoints.Authorization + "?" + query.Encode(), state, nil
}

// SSOTarget reports where a sign-in was started without consuming it, so a
// failed callback can still send its error to the right place.
func SSOTarget(state string) string {
	ssoMu.Lock()
	defer ssoMu.Unlock()

	if flow, ok := ssoFlows[state]; ok {
		return flow.target
	}
	return SSOTargetWeb
}

// SSOFinish completes the sign-in the provider redirected back with and
// returns the one-time code for the target to exchange.
func SSOFinish(ctx context.Context, state, code string) (string, error) {
	if sso == nil {
		return "", ErrSSODisabled
	}

	ssoMu.Lock()
	flow, ok := ssoFlows[state]
	delete(ssoFlows, state)
	ssoMu.Unlock()
	if !ok || time.Now().After(flow.expires) {
		return "", ErrSSOState
	}

	endpoints, err := discover(ctx)
	if err != nil {
		return "", err
	}

	accessToken, err := redeemCode(ctx, endpoints.Token, code, flow.verifier)
	if err != nil {
		return "", err
	}

	username, err := fetchUsername(ctx, endpoints.Userinfo, accessToken)
	if err != nil {
		return "", err
	}

	user, err := store.UserByNameFold(db.DB, username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrSSONoAccount
	}
	if err != nil {
		return "", err
	}
	if !user.Approved {
		return "", ErrNotApproved
	}

	token, expiresAt, err := startSession(user.ID)
	if err != nil {
		return "", err
	}

	grant, err := randomString()
	if err != nil {
		return "", err
	}

	ssoMu.Lock()
	ssoGrants[grant] = ssoGrant{token: token, expiresAt: expiresAt, expires: time.Now().Add(ssoExchangeTTL)}
	ssoMu.Unlock()

	return grant, nil
}

// SSOExchange trades a one-time code for the session token, exactly once.
func SSOExchange(code string) (string, time.Time, error) {
	ssoMu.Lock()
	grant, ok := ssoGrants[code]
	delete(ssoGrants, code)
	ssoMu.Unlock()

	if !ok || time.Now().After(grant.expires) {
		return "", time.Time{}, ErrSSOBadCode
	}
	return grant.token, grant.expiresAt, nil
}

// SSOReturnURL is where the callback sends the browser: the website's own
// finishing page or the app's registered scheme. Only these two exist, so the
// callback can never be turned into an open redirect.
func SSOReturnURL(target string, values url.Values) string {
	base := "/login/sso"
	if target == SSOTargetApp {
		base = appCallback
	}
	return base + "?" + values.Encode()
}

func discover(ctx context.Context) (*ssoEndpoints, error) {
	ssoMu.Lock()
	cached := ssoDiscovery
	ssoMu.Unlock()
	if cached != nil {
		return cached, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sso.issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return nil, err
	}

	var endpoints ssoEndpoints
	if err := doJSON(req, &endpoints); err != nil {
		return nil, err
	}
	if endpoints.Authorization == "" || endpoints.Token == "" || endpoints.Userinfo == "" {
		return nil, fmt.Errorf("%w: discovery document is incomplete", ErrSSOProvider)
	}

	ssoMu.Lock()
	ssoDiscovery = &endpoints
	ssoMu.Unlock()
	return &endpoints, nil
}

func redeemCode(ctx context.Context, endpoint, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {sso.redirectURL},
		"code_verifier": {verifier},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(url.QueryEscape(sso.clientID), url.QueryEscape(sso.clientSecret))

	var body struct {
		AccessToken string `json:"access_token"`
	}
	if err := doJSON(req, &body); err != nil {
		return "", err
	}
	if body.AccessToken == "" {
		return "", fmt.Errorf("%w: no access token", ErrSSOProvider)
	}
	return body.AccessToken, nil
}

func fetchUsername(ctx context.Context, endpoint, accessToken string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)

	var info struct {
		PreferredUsername string `json:"preferred_username"`
	}
	if err := doJSON(req, &info); err != nil {
		return "", err
	}

	name := strings.TrimSpace(info.PreferredUsername)
	if name == "" {
		return "", errSSONoUsername
	}
	return name, nil
}

func doJSON(req *http.Request, into any) error {
	req.Header.Set("Accept", "application/json")

	res, err := ssoClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSSOProvider, err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s %s", ErrSSOProvider, req.URL.Path, res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(into); err != nil {
		return fmt.Errorf("%w: %v", ErrSSOProvider, err)
	}
	return nil
}

// pruneSSO drops abandoned sign-ins; the caller holds ssoMu.
func pruneSSO(now time.Time) {
	for key, flow := range ssoFlows {
		if now.After(flow.expires) {
			delete(ssoFlows, key)
		}
	}
	for key, grant := range ssoGrants {
		if now.After(grant.expires) {
			delete(ssoGrants, key)
		}
	}
}

func randomString() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
