package lights

import (
	"errors"

	"home-v4/core/integration"

	"github.com/gofiber/fiber/v3"
)

// Integration is what a workflow drives the room with: it reads the scene
// first, then changes one light or the whole room.
func Integration(r fiber.Router) {
	integration.AddMessages(map[string]string{
		"invalid_id":     "Invalid id",
		"not_found":      "Not found in home-v4",
		"invalid_change": "Invalid light change",
		"unknown_scene":  "Unknown light scene",
		"invalid_sleep":  "A sleep timer runs 1 to 255 minutes",
		"unreachable":    "The device is not reachable",
	})

	r.
		Get("/lights", integrationList).
		Get("/lights/scene", integrationScene).
		Post("/lights/scene", integrationApplyScene).
		Post("/lights/sleep", integrationStartSleep).
		Post("/lights/sleep/cancel", integrationCancelSleep).
		Get("/lights/:id/state", integrationState).
		Post("/lights/:id/state", integrationSetState).
		Get("/lights/:id/presets", integrationPresets)
}

func integrationFail(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return integration.Fail(c, fiber.StatusNotFound, "not_found")
	case errors.Is(err, ErrInvalidChange):
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_change")
	case errors.Is(err, ErrUnknownScene):
		return integration.Fail(c, fiber.StatusBadRequest, "unknown_scene")
	case errors.Is(err, ErrInvalidSleep):
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_sleep")
	case errors.Is(err, ErrUnreachable), errors.Is(err, ErrNotWLED):
		return integration.Fail(c, fiber.StatusBadGateway, "unreachable")
	}

	return integration.Fail(c, fiber.StatusInternalServerError, "internal")
}

func integrationList(c fiber.Ctx) error {
	list, err := List(integration.User(c))
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(fiber.Map{"lights": list})
}

// integrationScene reports which scene the room is in and what countdowns are
// running, so a workflow can decide before it switches anything.
func integrationScene(c fiber.Ctx) error {
	status, err := Current(integration.User(c))
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(status)
}

func integrationApplyScene(c fiber.Ctx) error {
	var body struct {
		Scene string `json:"scene"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return integration.Fail(c, fiber.StatusBadRequest, "unknown_scene")
	}

	result, err := Apply(integration.User(c), body.Scene)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(result)
}

func integrationStartSleep(c fiber.Ctx) error {
	var body struct {
		Minutes int    `json:"minutes"`
		Fade    bool   `json:"fade"`
		Shelly  string `json:"shelly"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_sleep")
	}

	result, err := StartSleep(integration.User(c), body.Minutes, body.Fade, body.Shelly)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(result)
}

func integrationCancelSleep(c fiber.Ctx) error {
	result, err := CancelSleep(integration.User(c), nil)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(result)
}

func integrationState(c fiber.Ctx) error {
	id, ok := integration.ID(c)
	if !ok {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_id")
	}

	state, err := CurrentState(integration.User(c), id)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(state)
}

func integrationSetState(c fiber.Ctx) error {
	id, ok := integration.ID(c)
	if !ok {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_id")
	}

	var change Change
	if err := c.Bind().JSON(&change); err != nil {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_change")
	}

	state, err := SetState(integration.User(c), id, change)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(state)
}

func integrationPresets(c fiber.Ctx) error {
	id, ok := integration.ID(c)
	if !ok {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_id")
	}

	presets, err := Presets(integration.User(c), id)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(fiber.Map{"presets": presets})
}
