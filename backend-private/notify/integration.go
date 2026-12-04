package notify

import (
	"errors"

	"home-v4/core/integration"

	"github.com/gofiber/fiber/v3"
)

const integrationSource = "n8n"

// Integration is how a workflow reaches the phone.
func Integration(r fiber.Router) {
	integration.AddMessages(map[string]string{
		"invalid_body":   "Invalid message",
		"title_required": "A notification needs a title",
	})

	r.Post("/notify", integrationNotify)
}

func integrationNotify(c fiber.Ctx) error {
	var body Message
	if err := c.Bind().JSON(&body); err != nil {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_body")
	}

	body.Source = integrationSource
	message, err := Send(integration.User(c), body)
	if err != nil {
		if errors.Is(err, ErrInvalidMessage) {
			return integration.Fail(c, fiber.StatusBadRequest, "title_required")
		}
		return integration.Fail(c, fiber.StatusInternalServerError, "internal")
	}

	return c.JSON(fiber.Map{"sent": true, "id": message.ID})
}
