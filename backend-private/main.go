// Command private serves the house: lights, machines, files, git, pages, the
// public store and the account itself. It is the backend the clients talk to
// unless the proxy sends a path somewhere else.
package main

import (
	"log"

	"home-v4/core/auth"
	"home-v4/core/calendar"
	"home-v4/core/integration"
	"home-v4/core/module"
	"home-v4/core/server"
	"home-v4/core/settings"
	"home-v4/private/account"
	"home-v4/private/admin"
	"home-v4/private/appversion"
	"home-v4/private/automation"
	"home-v4/private/explore"
	"home-v4/private/files"
	"home-v4/private/git"
	"home-v4/private/lights"
	"home-v4/private/machine"
	"home-v4/private/notify"
	"home-v4/private/pages"
	"home-v4/private/publicstore"

	"github.com/gofiber/fiber/v3"
)

func main() {
	server.Run("private", []module.Module{
		{
			Name:   "account",
			Path:   "auth",
			Setup:  auth.EnsureAdmin,
			Routes: account.AuthRouter,
			Public: []string{"/api/auth/login", "/api/auth/register"},
		},
		{
			Name:   "settings",
			Path:   "settings",
			Schema: settings.Schema,
			Routes: account.SettingsRouter,
		},
		{Name: "admin", Path: "admin", Routes: admin.Router},
		{Name: "integration", Schema: integration.Schema},
		{
			Name:        "calendar",
			Path:        "calendar",
			Schema:      calendar.Schema,
			Routes:      calendar.Router,
			Integration: calendar.Integration,
		},
		{
			Name:        "lights",
			Path:        "lights",
			Schema:      lights.Schema,
			Routes:      lights.Router,
			Integration: lights.Integration,
		},
		{
			Name:        "machine",
			Path:        "machine",
			Schema:      machine.Schema,
			Routes:      machine.Router,
			Integration: machine.Integration,
			Public:      []string{machine.TerminalConnectPath},
		},
		{
			Name:     "files",
			Path:     "files",
			Schema:   files.Schema,
			Setup:    files.Setup,
			Routes:   files.Router,
			Streamed: []string{files.UploadPath},

			OnDeleteUser: files.ArchiveUser,
		},
		{
			Name:         "git",
			Path:         "git",
			Schema:       git.Schema,
			Setup:        gitSetup,
			Routes:       git.Router,
			Root:         func(app *fiber.App) { app.Use(git.GitHTTP) },
			OnDeleteUser: git.ArchiveUser,
		},
		{
			Name:   "pages",
			Path:   "pages",
			Schema: pages.Schema,
			Setup:  pages.Setup,
			Routes: pages.Router,
			Root:   func(app *fiber.App) { app.Use(pages.PagesHTTP) },
		},
		{
			Name:     "publicstore",
			Path:     "public",
			Schema:   publicstore.Schema,
			Routes:   publicstore.Router,
			Root:     publicstore.Links,
			Open:     publicstore.Unguarded,
			Streamed: []string{publicstore.UploadPath},
		},
		{
			Name:        "notify",
			Path:        "notifications",
			Schema:      notify.Schema,
			Routes:      notify.Router,
			API:         notify.Hook,
			Integration: notify.Integration,
			Public:      []string{notify.NotifyHookPath},
		},
		{
			Name:         "automation",
			Path:         "automation",
			Schema:       automation.Schema,
			Setup:        automation.Setup,
			Routes:       automation.Router,
			OnDeleteUser: automation.RemoveUser,
		},
		{
			Name:   "explore",
			Path:   "explore",
			Routes: explore.Router,
			Public: []string{explore.ExplorePath},
		},
		{
			Name:   "appversion",
			Path:   "app",
			Routes: appversion.Router,
			Public: []string{appversion.AppVersionPath},
		},
	})
}

func gitSetup() error {
	if err := git.Setup(); err != nil {
		return err
	}

	// the ssh transport is optional: a busy port must not stop the server
	if err := git.StartSSH(); err != nil {
		log.Printf("git ssh transport disabled: %v", err)
	}

	return nil
}
