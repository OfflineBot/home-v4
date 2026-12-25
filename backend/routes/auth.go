package routes

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/url"
	"strings"
	"time"

	"home-v4/backend/services/auth"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const (
	bearerPrefix   = "Bearer "
	authRateMax    = 60
	authRateWindow = time.Minute
)

func authRouter(r fiber.Router) {
	r.Use(limiter.New(limiter.Config{
		Max:        authRateMax,
		Expiration: authRateWindow,
		Next: func(c fiber.Ctx) bool {
			return c.Method() == fiber.MethodGet
		},
	}))

	r.
		Post("/login", authLogin).
		Post("/register", authRegister).
		Post("/logout", authLogout).
		Get("/me", authMe).
		Post("/password", authPassword).
		Post("/2factor/setup", authTwoFactorSetup).
		Post("/2factor/confirm", authTwoFactorConfirm).
		Post("/2factor/disable", authTwoFactorDisable).
		Get("/sso", authSSOInfo).
		Get("/sso/start", authSSOStart).
		Get("/sso/callback", authSSOCallback).
		Post("/sso/exchange", authSSOExchange)
}

// the sign-in state also lives in a cookie, so a callback only completes in
// the browser that started it
const ssoStateCookie = "sso_state"

func authSSOInfo(c fiber.Ctx) error {
	enabled, label := auth.SSOInfo()
	return c.JSON(fiber.Map{"enabled": enabled, "label": label})
}

func authSSOStart(c fiber.Ctx) error {
	target := c.Query("target", auth.SSOTargetWeb)

	location, state, err := auth.SSOStart(c.Context(), target)
	switch {
	case errors.Is(err, auth.ErrSSODisabled):
		return fiber.ErrNotFound
	case errors.Is(err, auth.ErrSSOBadTarget):
		return fiber.ErrBadRequest
	case err != nil:
		log.Printf("sso start: %v", err)
		return c.Redirect().To(auth.SSOReturnURL(target, url.Values{"error": {"provider"}}))
	}

	c.Cookie(&fiber.Cookie{
		Name:     ssoStateCookie,
		Value:    state,
		Path:     "/api/auth/sso",
		MaxAge:   int((10 * time.Minute).Seconds()),
		HTTPOnly: true,
		Secure:   true,
		SameSite: fiber.CookieSameSiteLaxMode,
	})
	return c.Redirect().To(location)
}

func authSSOCallback(c fiber.Ctx) error {
	state := c.Query("state")
	target := auth.SSOTarget(state)

	c.Cookie(&fiber.Cookie{
		Name:     ssoStateCookie,
		Path:     "/api/auth/sso",
		MaxAge:   -1,
		HTTPOnly: true,
		Secure:   true,
		SameSite: fiber.CookieSameSiteLaxMode,
	})

	finish := func(values url.Values) error {
		location := auth.SSOReturnURL(target, values)
		if target == auth.SSOTargetApp {
			return appReturnPage(c, location, values.Get("error") == "")
		}
		return c.Redirect().To(location)
	}
	fail := func(reason string) error {
		return finish(url.Values{"error": {reason}})
	}

	if c.Query("error") != "" {
		return fail("denied")
	}
	if state == "" || c.Cookies(ssoStateCookie) != state {
		return fail("state")
	}

	code, err := auth.SSOFinish(c.Context(), state, c.Query("code"))
	switch {
	case errors.Is(err, auth.ErrSSONoAccount):
		return fail("no_account")
	case errors.Is(err, auth.ErrNotApproved):
		return fail("not_approved")
	case errors.Is(err, auth.ErrSSOState):
		return fail("state")
	case err != nil:
		log.Printf("sso callback: %v", err)
		return fail("provider")
	}

	return finish(url.Values{"code": {code}})
}

// Browsers differ on following a redirect into an app: Chrome mostly does,
// Firefox does not. The app's sign-in therefore ends on a small page that
// tries the jump itself and otherwise offers a link, which every browser
// hands to the app when tapped.
var appReturnTemplate = template.Must(template.New("return").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="dark light">
<title>{{.Title}}</title>
<style>
body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,sans-serif;background:#161617;color:#c9c7cd}
main{text-align:center;padding:24px;max-width:320px}
h1{font-size:20px;margin:0 0 8px}
p{margin:0 0 24px;color:#9998a8;font-size:14px}
a{display:block;padding:14px 20px;border-radius:12px;background:#e29eca;color:#131314;font-weight:600;text-decoration:none}
</style>
</head>
<body>
<main>
<h1>{{.Title}}</h1>
<p>{{.Text}}</p>
<a id="back" href="{{.Location}}">Return to the app</a>
</main>
<script>location.replace(document.getElementById("back").href)</script>
</body>
</html>
`))

func appReturnPage(c fiber.Ctx, location string, ok bool) error {
	data := struct {
		Title, Text string
		Location    template.URL
	}{
		Title:    "Signed in",
		Text:     "If the app does not open by itself, tap the button.",
		Location: template.URL(location),
	}
	if !ok {
		data.Title = "Sign-in failed"
		data.Text = "Return to the app to see why."
	}

	var page bytes.Buffer
	if err := appReturnTemplate.Execute(&page, data); err != nil {
		return err
	}

	c.Set(fiber.HeaderCacheControl, "no-store")
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return c.Send(page.Bytes())
}

func authSSOExchange(c fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	token, expiresAt, err := auth.SSOExchange(body.Code)
	if err != nil {
		return fiber.ErrUnauthorized
	}

	return c.JSON(fiber.Map{"token": token, "expires_at": expiresAt})
}

func authMiddleware(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), bearerPrefix)
	if !ok || token == "" {
		return fiber.ErrUnauthorized
	}

	user, err := auth.UserByToken(token)
	if err != nil || !user.Approved {
		return fiber.ErrUnauthorized
	}

	fiber.Locals(c, auth.ContextKey, user)
	return c.Next()
}

type credentials struct {
	Name     string `json:"name"`
	Password string `json:"passwordHash"`
	Code     string `json:"code"`
}

type twoFactorCode struct {
	Password string `json:"passwordHash"`
	Code     string `json:"code"`
}

// ===============================================================
// ==================== ROUTES  ==================================
// ===============================================================

func authLogin(c fiber.Ctx) error {
	var body credentials
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	token, expiresAt, err := auth.Login(body.Name, body.Password, body.Code)
	switch {
	case errors.Is(err, auth.ErrTwoFactorRequired):
		return c.Status(fiber.StatusUnauthorized).
			JSON(fiber.Map{"two_factor_required": true})
	case errors.Is(err, auth.ErrTooManyAttempts):
		return fiber.ErrTooManyRequests
	case errors.Is(err, auth.ErrAccountLocked):
		return fiber.ErrLocked
	case errors.Is(err, auth.ErrNotApproved):
		return c.Status(fiber.StatusForbidden).
			JSON(fiber.Map{"not_approved": true})
	case errors.Is(err, auth.ErrTwoFactorInvalid):
		return c.Status(fiber.StatusUnauthorized).
			JSON(fiber.Map{"two_factor_required": true, "invalid_code": true})
	case errors.Is(err, auth.ErrInvalidCredentials):
		return fiber.ErrUnauthorized
	case err != nil:
		return fiber.ErrInternalServerError
	}

	return c.JSON(fiber.Map{"token": token, "expires_at": expiresAt})
}

func authTwoFactorSetup(c fiber.Ctx) error {
	var body twoFactorCode
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	secret, uri, err := auth.TwoFactorSetup(user, body.Password)
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return fiber.ErrUnauthorized
	case errors.Is(err, auth.ErrTwoFactorConfirmed):
		return fiber.ErrConflict
	case err != nil:
		return fiber.ErrInternalServerError
	}

	return c.JSON(fiber.Map{"secret": secret, "uri": uri})
}

func authTwoFactorConfirm(c fiber.Ctx) error {
	var body twoFactorCode
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	switch err := auth.TwoFactorConfirm(user.ID, body.Code); {
	case errors.Is(err, auth.ErrTwoFactorInvalid):
		return fiber.ErrUnauthorized
	case errors.Is(err, auth.ErrTwoFactorMissing):
		return fiber.ErrNotFound
	case errors.Is(err, auth.ErrTwoFactorConfirmed):
		return fiber.ErrConflict
	case err != nil:
		return fiber.ErrInternalServerError
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func authTwoFactorDisable(c fiber.Ctx) error {
	var body twoFactorCode
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	switch err := auth.TwoFactorDisable(user, body.Password, body.Code); {
	case errors.Is(err, auth.ErrInvalidCredentials),
		errors.Is(err, auth.ErrTwoFactorInvalid):
		return fiber.ErrUnauthorized
	case errors.Is(err, auth.ErrTwoFactorMissing):
		return fiber.ErrNotFound
	case err != nil:
		return fiber.ErrInternalServerError
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func authRegister(c fiber.Ctx) error {
	var body credentials
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	switch err := auth.Register(body.Name, body.Password, false); {
	case errors.Is(err, auth.ErrNameTaken):
		return fiber.ErrConflict
	case errors.Is(err, auth.ErrInvalidCredentials),
		errors.Is(err, auth.ErrNotClientHashed):
		return fiber.ErrBadRequest
	case err != nil:
		return fiber.ErrInternalServerError
	}

	return c.SendStatus(fiber.StatusCreated)
}

func authPassword(c fiber.Ctx) error {
	var body struct {
		PasswordHash    string `json:"passwordHash"`
		NewPasswordHash string `json:"newPasswordHash"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return fiber.ErrBadRequest
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	switch err := auth.ChangePassword(user, body.PasswordHash, body.NewPasswordHash); {
	case errors.Is(err, auth.ErrInvalidCredentials):
		return fiber.ErrUnauthorized
	case errors.Is(err, auth.ErrNotClientHashed):
		return fiber.ErrBadRequest
	case err != nil:
		return fiber.ErrInternalServerError
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func authMe(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	twoFactor, err := auth.TwoFactorConfirmed(user.ID)
	if err != nil {
		return fiber.ErrInternalServerError
	}

	return c.JSON(fiber.Map{
		"name":       user.Name,
		"is_admin":   user.IsAdmin,
		"two_factor": twoFactor,
	})
}

func authLogout(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), bearerPrefix)
	if !ok || token == "" {
		return fiber.ErrUnauthorized
	}

	if err := auth.Logout(token); err != nil {
		return fiber.ErrInternalServerError
	}

	return c.SendStatus(fiber.StatusNoContent)
}
