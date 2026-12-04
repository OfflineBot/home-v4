// Package module describes one feature a backend serves. A backend is nothing
// but a list of these: what tables it needs, what to start, what to answer,
// and what to run in the background. Adding a backend means picking modules,
// not wiring middleware again.
package module

import (
	"home-v4/core/syncer"

	"github.com/gofiber/fiber/v3"
)

type Module struct {
	// Name is what a failed setup is reported under.
	Name string

	// Path is where Routes are mounted under /api, without slashes.
	Path string

	// Schema is applied at startup, before any Setup runs.
	Schema string

	// Setup runs once the database is open.
	Setup func() error

	// Routes answer under /api/<Path>, behind the session check.
	Routes func(fiber.Router)

	// Integration answers under /api/integration, behind an automation token.
	Integration func(fiber.Router)

	// API answers directly under /api, for a path that is no group of its
	// own, such as a webhook.
	API func(fiber.Router)

	// Root is for what lives outside /api: a served page, a git clone, a
	// public file link.
	Root func(*fiber.App)

	// Streamed are this module's paths whose body is too large to buffer, so
	// an upload goes straight to disk.
	Streamed []string

	// Public are full paths that need no session, such as a login.
	Public []string

	// Open is for what a list of paths cannot say, such as a whole prefix
	// being readable without an account.
	Open func(fiber.Ctx) bool

	// Jobs run in the background on their own interval.
	Jobs []syncer.Job

	// OnDeleteUser cleans up what the database cannot cascade, such as files
	// on disk.
	OnDeleteUser func(int64) error
}
