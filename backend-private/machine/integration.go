package machine

import (
	"errors"

	"home-v4/core/integration"

	"github.com/gofiber/fiber/v3"
)

// Integration lets a workflow wake a machine and ask whether it answers.
func Integration(r fiber.Router) {
	integration.AddMessages(map[string]string{
		"invalid_id":  "Invalid id",
		"not_found":   "Not found in home-v4",
		"wake_failed": "Wake on LAN failed",
	})

	r.
		Get("/machines", integrationList).
		Post("/machines/:id/wake", integrationWake).
		Get("/machines/:id/status", integrationStatus)
}

type integrationMachine struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
	MAC  string `json:"mac"`
}

func integrationFail(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return integration.Fail(c, fiber.StatusNotFound, "not_found")
	case errors.Is(err, ErrWakeFailed):
		return integration.Fail(c, fiber.StatusBadGateway, "wake_failed")
	}

	return integration.Fail(c, fiber.StatusInternalServerError, "internal")
}

func integrationList(c fiber.Ctx) error {
	list, err := List(integration.User(c))
	if err != nil {
		return integrationFail(c, err)
	}

	machines := make([]integrationMachine, 0, len(list))
	for _, m := range list {
		machines = append(machines, integrationMachine{ID: m.ID, Name: m.Name, IP: m.IP, MAC: m.MAC})
	}

	return c.JSON(fiber.Map{"machines": machines})
}

func integrationWake(c fiber.Ctx) error {
	id, ok := integration.ID(c)
	if !ok {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_id")
	}

	if err := Wake(integration.User(c), id); err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(fiber.Map{"id": id, "woken": true})
}

func integrationStatus(c fiber.Ctx) error {
	id, ok := integration.ID(c)
	if !ok {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_id")
	}

	status, err := CheckOnline(integration.User(c), id)
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(status)
}
