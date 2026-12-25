package routes

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"home-v4/backend/services/auth"
	"home-v4/backend/services/db"

	"github.com/gofiber/fiber/v3"
)

type fakeProvider struct {
	server    *httptest.Server
	challenge string
	username  string
}

func newFakeProvider(t *testing.T) *fakeProvider {
	t.Helper()
	p := &fakeProvider{username: "OfflineBot"}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"authorization_endpoint": p.server.URL + "/authorize",
			"token_endpoint":         p.server.URL + "/token",
			"userinfo_endpoint":      p.server.URL + "/userinfo",
		})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		if !ok || id != "home" || secret != "s3cret" || r.FormValue("code") != "good-code" {
			http.Error(w, "bad client", http.StatusUnauthorized)
			return
		}
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != p.challenge {
			http.Error(w, "bad verifier", http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"access_token": "at", "token_type": "Bearer"})
	})
	mux.HandleFunc("/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"sub": "1", "preferred_username": p.username})
	})

	p.server = httptest.NewServer(mux)
	t.Cleanup(p.server.Close)
	return p
}

func setupSSO(t *testing.T) (*fiber.App, *fakeProvider) {
	t.Helper()
	provider := newFakeProvider(t)

	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "home.db"))
	t.Setenv("SESSION_TTL_MINUTES", "60")
	t.Setenv("TOTP_SECRET_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("ADMIN_USER", "admin")
	t.Setenv("ADMIN_PASSWORD", "admin-password")
	t.Setenv("OIDC_ISSUER", provider.server.URL)
	t.Setenv("OIDC_CLIENT_ID", "home")
	t.Setenv("OIDC_CLIENT_SECRET", "s3cret")
	t.Setenv("OIDC_REDIRECT_URL", "https://home.test/api/auth/sso/callback")

	if err := db.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.DB.Close() })
	if err := auth.Setup(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB.Exec(`INSERT INTO users (name, password_hash, is_admin, approved_at)
		VALUES ('offlinebot', 'x', 1, datetime('now'))`); err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	CollectRoutes(app.Group("/api"))
	return app, provider
}

func do(t *testing.T, app *fiber.App, req *http.Request) *http.Response {
	t.Helper()
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// start runs /sso/start and returns the state and its cookie
func start(t *testing.T, app *fiber.App, provider *fakeProvider, target string) (string, *http.Cookie) {
	t.Helper()
	res := do(t, app, httptest.NewRequest(http.MethodGet, "/api/auth/sso/start?target="+target, nil))
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil || !strings.HasPrefix(location.String(), provider.server.URL+"/authorize?") {
		t.Fatalf("start redirected to %q (status %d)", res.Header.Get("Location"), res.StatusCode)
	}
	query := location.Query()
	if query.Get("client_id") != "home" || query.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize query %v", query)
	}
	provider.challenge = query.Get("code_challenge")

	for _, cookie := range res.Cookies() {
		if cookie.Name == "sso_state" {
			return query.Get("state"), cookie
		}
	}
	t.Fatal("no state cookie")
	return "", nil
}

var appLink = regexp.MustCompile(`href="(offlinebot-home://[^"]+)"`)

func callback(t *testing.T, app *fiber.App, state string, cookie *http.Cookie) *url.URL {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/sso/callback?code=good-code&state="+url.QueryEscape(state), nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	res := do(t, app, req)
	target := res.Header.Get("Location")
	if target == "" {
		// the app's sign-in ends on a page with a link into the app
		body, _ := io.ReadAll(res.Body)
		match := appLink.FindSubmatch(body)
		if match == nil {
			t.Fatalf("no redirect and no app link (status %d): %s", res.StatusCode, body)
		}
		target = html.UnescapeString(string(match[1]))
	}
	location, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	return location
}

func exchange(t *testing.T, app *fiber.App, code string) (*http.Response, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/sso/exchange", strings.NewReader(`{"code":"`+code+`"}`))
	req.Header.Set("Content-Type", "application/json")
	res := do(t, app, req)
	var body struct {
		Token string `json:"token"`
	}
	json.NewDecoder(res.Body).Decode(&body)
	return res, body.Token
}

func TestSSOSignsInAnExistingAccount(t *testing.T) {
	app, provider := setupSSO(t)

	res := do(t, app, httptest.NewRequest(http.MethodGet, "/api/auth/sso", nil))
	var info struct {
		Enabled bool `json:"enabled"`
	}
	json.NewDecoder(res.Body).Decode(&info)
	if !info.Enabled {
		t.Fatal("sso not reported as enabled")
	}

	state, cookie := start(t, app, provider, "web")
	back := callback(t, app, state, cookie)
	if back.Path != "/login/sso" || back.Query().Get("code") == "" {
		t.Fatalf("callback went to %s", back)
	}

	res, token := exchange(t, app, back.Query().Get("code"))
	if res.StatusCode != http.StatusOK || token == "" {
		t.Fatalf("exchange: %d", res.StatusCode)
	}

	me := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
	me.Header.Set("Authorization", "Bearer "+token)
	var who struct {
		Name string `json:"name"`
	}
	json.NewDecoder(do(t, app, me).Body).Decode(&who)
	if who.Name != "offlinebot" {
		t.Fatalf("signed in as %q", who.Name)
	}

	if res, _ := exchange(t, app, back.Query().Get("code")); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a code worked twice: %d", res.StatusCode)
	}
}

func TestSSOAppTargetUsesTheAppScheme(t *testing.T) {
	app, provider := setupSSO(t)

	state, cookie := start(t, app, provider, "app")
	back := callback(t, app, state, cookie)
	if back.Scheme != "offlinebot-home" || back.Host != "sso" || back.Query().Get("code") == "" {
		t.Fatalf("callback went to %s", back)
	}
}

func TestSSORefusesForeignBrowsersAndUnknownUsers(t *testing.T) {
	app, provider := setupSSO(t)

	state, _ := start(t, app, provider, "web")
	if back := callback(t, app, state, nil); back.Query().Get("error") != "state" {
		t.Fatalf("callback without the cookie went to %s", back)
	}

	provider.username = "stranger"
	state, cookie := start(t, app, provider, "web")
	if back := callback(t, app, state, cookie); back.Query().Get("error") != "no_account" {
		t.Fatalf("unknown user went to %s", back)
	}

	if back := callback(t, app, state, cookie); back.Query().Get("error") != "state" {
		t.Fatalf("a state worked twice: %s", back)
	}
}

func TestRenameLetsSSOFindTheAccount(t *testing.T) {
	app, provider := setupSSO(t)

	admin, err := auth.FindUser("admin")
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.Repeat("ab", 32)

	if err := auth.RenameUser(admin, "admin", "OFFLINEBOT", hash); !errors.Is(err, auth.ErrNameTaken) {
		t.Fatalf("rename onto a taken name: %v", err)
	}
	if _, err := db.DB.Exec("DELETE FROM users WHERE name = 'offlinebot'"); err != nil {
		t.Fatal(err)
	}
	if err := auth.RenameUser(admin, "admin", "offlinebot", "short"); !errors.Is(err, auth.ErrNotClientHashed) {
		t.Fatalf("rename without a proper hash: %v", err)
	}
	if err := auth.RenameUser(admin, "admin", "offlinebot", hash); err != nil {
		t.Fatal(err)
	}

	state, cookie := start(t, app, provider, "web")
	back := callback(t, app, state, cookie)
	if back.Query().Get("code") == "" {
		t.Fatalf("renamed account not found: %s", back)
	}

	login := httptest.NewRequest(http.MethodPost, "/api/auth/login",
		strings.NewReader(`{"name":"offlinebot","passwordHash":"`+hash+`"}`))
	login.Header.Set("Content-Type", "application/json")
	if res := do(t, app, login); res.StatusCode != http.StatusOK {
		t.Fatalf("password login after rename: %d", res.StatusCode)
	}
}
