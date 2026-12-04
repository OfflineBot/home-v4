package mail

import (
	"errors"

	"home-v4/core/integration"

	"github.com/gofiber/fiber/v3"
)

const integrationLimit = 25

// Integration lets a workflow look into the mailbox without holding the
// password itself.
func Integration(r fiber.Router) {
	r.Get("/mail/recent", integrationRecent)
}

func integrationRecent(c fiber.Ctx) error {
	messages, total, err := Messages(
		integration.User(c),
		c.Query("folder", "inbox"),
		Filter{UnreadOnly: c.Query("unread") == "true"},
		fiber.Query(c, "limit", integrationLimit),
		0,
	)
	// a trigger may poll long before the mailbox is connected
	if errors.Is(err, ErrUnknownFolder) {
		return c.JSON(fiber.Map{"messages": []any{}, "total": 0})
	}
	if err != nil {
		return integration.Fail(c, fiber.StatusInternalServerError, "internal")
	}

	return c.JSON(fiber.Map{"messages": messages, "total": total})
}
