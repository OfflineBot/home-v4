package grades

import (
	"home-v4/core/integration"

	"github.com/gofiber/fiber/v3"
)

// Integration feeds the grade trigger: every module, graded or not, so the
// node can tell which ones are new since it last looked.
func Integration(r fiber.Router) {
	r.Get("/grades", integrationGrades)
}

func integrationGrades(c fiber.Ctx) error {
	list, err := ByUser(integration.User(c))
	if err != nil {
		return integration.Fail(c, fiber.StatusInternalServerError, "internal")
	}

	return c.JSON(fiber.Map{"grades": list, "semesters": Semesters(list)})
}
