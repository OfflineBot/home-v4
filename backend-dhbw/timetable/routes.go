package timetable

import (
	"errors"

	"home-v4/libs/timetable"

	"github.com/gofiber/fiber/v3"
)

// The clients ask for these under /api/calendar/timetable, which is where they
// have always been: the proxy sends that one prefix here.
func Router(r fiber.Router) {
	r.
		Get("/sites", listSites).
		Get("/courses", listCourses)
}

func fail(c fiber.Ctx, status int, code string) error {
	return c.Status(status).JSON(fiber.Map{"error": code})
}

func listSites(c fiber.Ctx) error {
	sites, err := Sites()
	if err != nil {
		return fail(c, fiber.StatusBadGateway, "unreachable")
	}

	return c.JSON(fiber.Map{"sites": sites})
}

func listCourses(c fiber.Ctx) error {
	list, err := Courses(c.Query("site"))
	switch {
	case err == nil:
		return c.JSON(list)
	case errors.Is(err, ErrInvalidCourse):
		return fail(c, fiber.StatusBadRequest, "invalid_site")
	case errors.Is(err, timetable.ErrNotFound):
		return fail(c, fiber.StatusNotFound, "unknown_site")
	default:
		return fail(c, fiber.StatusBadGateway, "unreachable")
	}
}
