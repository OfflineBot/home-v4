package domainpage

import (
	"errors"

	"home-v4/backend/services/auth"
	"home-v4/backend/services/settings"

	"github.com/gofiber/fiber/v3"
)

func SettingsRouter(r fiber.Router) {
	r.
		Get("/", readSettings).
		Post("/theme", setTheme)
}

func settingsUser(c fiber.Ctx) int64 {
	return fiber.Locals[*auth.User](c, auth.ContextKey).ID
}

func readSettings(c fiber.Ctx) error {
	current, err := settings.ByUser(settingsUser(c))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal"})
	}

	return c.JSON(fiber.Map{"theme": current.Theme, "themes": settings.Themes})
}

// The theme a device picks is the account's default from then on, so a new
// browser or a fresh install starts in the right one.
func setTheme(c fiber.Ctx) error {
	var body struct {
		Theme string `json:"theme"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_body"})
	}

	err := settings.SetTheme(settingsUser(c), body.Theme)
	switch {
	case errors.Is(err, settings.ErrInvalidTheme):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_theme"})
	case err != nil:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal"})
	}

	return c.JSON(fiber.Map{"theme": body.Theme})
}
