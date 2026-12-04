// Package server runs a list of modules as one backend: it opens the database,
// applies the schemas, starts what each module needs, mounts the routes and
// listens. Every backend's main is a list of modules and this call.
package server

import (
	"fmt"
	"io"
	"log"
	"os"
	"slices"
	"strings"

	"home-v4/core/auth"
	"home-v4/core/db"
	"home-v4/core/integration"
	"home-v4/core/module"
	"home-v4/core/storage"
	"home-v4/core/syncer"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/skip"
)

const (
	defaultPort  = "8080"
	healthPath   = "/api/health"
	apiPrefix    = "/api"
	maxBodyBytes = fiber.DefaultBodyLimit
)

func Run(name string, modules []module.Module) {
	app, err := build(modules)
	if err != nil {
		panic(name + " setup failed with error: " + err.Error())
	}

	port := os.Getenv("PORT")
	if port == "" {
		fmt.Println("> Running backup port " + defaultPort + "!")
		port = defaultPort
	}

	log.Fatal(app.Listen(":" + port))
}

func build(modules []module.Module) (*fiber.App, error) {
	for _, m := range modules {
		if m.Schema != "" {
			db.AddSchema(m.Name+"/schema.sql", m.Schema)
		}
	}

	if err := db.Setup(); err != nil {
		return nil, fmt.Errorf("database setup failed with error: %w", err)
	}
	if err := storage.Setup(); err != nil {
		return nil, fmt.Errorf("storage setup failed with error: %w", err)
	}

	for _, m := range modules {
		if m.Setup != nil {
			if err := m.Setup(); err != nil {
				return nil, fmt.Errorf("%s setup failed with error: %w", m.Name, err)
			}
		}
		if m.OnDeleteUser != nil {
			auth.OnDelete(m.OnDeleteUser)
		}
	}

	if err := auth.Setup(); err != nil {
		return nil, fmt.Errorf("auth setup failed with error: %w", err)
	}

	public := []string{healthPath}
	open := []func(fiber.Ctx) bool{}
	for _, m := range modules {
		public = append(public, m.Public...)
		if m.Open != nil {
			open = append(open, m.Open)
		}
	}

	app := fiber.New(fiber.Config{StreamRequestBody: true})
	for _, m := range modules {
		if m.Root != nil {
			m.Root(app)
		}
	}

	streamed := []string{}
	for _, m := range modules {
		streamed = append(streamed, m.Streamed...)
	}

	api := app.Group(apiPrefix)
	api.Get("/health", func(c fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	api.Use(bufferBody(streamed))
	api.Use(skip.New(authMiddleware, isPublic(public, open)))

	for _, m := range modules {
		if m.API != nil {
			m.API(api)
		}
		if m.Routes != nil {
			m.Routes(api.Group("/" + m.Path))
		}
	}

	group := api.Group("/integration")
	integration.Guard(group)
	for _, m := range modules {
		if m.Integration != nil {
			m.Integration(group)
		}
	}

	for _, m := range modules {
		for _, job := range m.Jobs {
			syncer.Register(job)
		}
	}
	syncer.Start()

	return app, nil
}

func isPublic(paths []string, open []func(fiber.Ctx) bool) func(fiber.Ctx) bool {
	return func(c fiber.Ctx) bool {
		if slices.Contains(paths, strings.TrimSuffix(c.Path(), "/")) || integration.IsPath(c) {
			return true
		}
		for _, rule := range open {
			if rule(c) {
				return true
			}
		}

		return false
	}
}

func authMiddleware(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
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

// A streamed body cannot be read twice, and most handlers want it whole, so it
// is buffered here once for everything but the upload paths.
func bufferBody(streamed []string) fiber.Handler {
	return func(c fiber.Ctx) error {
		req := c.Request()
		if !req.IsBodyStream() || slices.Contains(streamed, c.Path()) {
			return c.Next()
		}

		data, err := io.ReadAll(io.LimitReader(req.BodyStream(), maxBodyBytes+1))
		if err != nil {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_body"})
		}
		if len(data) > maxBodyBytes {
			return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{"error": "body_too_large"})
		}

		req.SetBody(data)
		return c.Next()
	}
}
