package appversion

import (
	"log/slog"


	"github.com/gofiber/fiber/v3"
)

const AppVersionPath = "/api/app/version"

func AppRouter(r fiber.Router) {
	r.Get("/version", latestAppVersion)
}

func latestAppVersion(c fiber.Ctx) error {
	release, err := Latest()
	if err != nil {
		slog.Warn("appversion: request failed", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal"})
	}

	return c.JSON(fiber.Map{"release": release})
}
