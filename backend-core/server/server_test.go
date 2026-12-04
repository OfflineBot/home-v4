package server

import (
	"strings"
	"testing"

	"home-v4/core/module"

	"github.com/gofiber/fiber/v3"
	"github.com/valyala/fasthttp"
)

// A module that answers nowhere is a module nobody notices, so the seam is
// checked here once instead of in every backend.
func TestModuleRoutesAreMounted(t *testing.T) {
	app := fiber.New()
	api := app.Group("/api")

	ok := func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) }
	mod := module.Module{
		Path:        "demo",
		Routes:      func(r fiber.Router) { r.Get("/thing", ok) },
		Integration: func(r fiber.Router) { r.Get("/demo/thing", ok) },
		API:         func(r fiber.Router) { r.Get("/demo-hook", ok) },
	}

	mod.Routes(api.Group("/" + mod.Path))
	mod.API(api)
	mod.Integration(api.Group("/integration"))

	want := []string{
		"GET /api/demo/thing",
		"GET /api/demo-hook",
		"GET /api/integration/demo/thing",
	}
	have := map[string]bool{}
	for _, route := range app.GetRoutes() {
		have[route.Method+" "+route.Path] = true
	}

	for _, path := range want {
		if !have[path] {
			t.Errorf("%s is not registered", path)
		}
	}
}

func TestPublicPathsSkipTheSessionCheck(t *testing.T) {
	open := isPublic([]string{"/api/auth/login"}, []func(fiber.Ctx) bool{
		func(c fiber.Ctx) bool { return strings.HasPrefix(c.Path(), "/api/public/") },
	})

	app := fiber.New()
	cases := map[string]bool{
		"/api/auth/login":     true,
		"/api/auth/login/":    true,
		"/api/public/files":   true,
		"/api/integration/me": true,
		"/api/lights":         false,
	}

	for path, want := range cases {
		fctx := &fasthttp.RequestCtx{}
		fctx.Request.SetRequestURI(path)
		ctx := app.AcquireCtx(fctx)
		if got := open(ctx); got != want {
			t.Errorf("%s: public = %v, want %v", path, got, want)
		}
		app.ReleaseCtx(ctx)
	}
}
