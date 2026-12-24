package domainpage

import (
	"slices"

	"errors"
	"home-v4/backend/services/access"
	"log/slog"

	"home-v4/backend/services/auth"
	"home-v4/backend/services/connections"
	"home-v4/backend/services/domain_page/links"
	"home-v4/backend/services/domain_page/machine"

	"github.com/gofiber/fiber/v3"
)

func LinksRouter(r fiber.Router) {
	r.Get("/", listLinks)
}

// LinksManageRouter sits behind the admin check.
func LinksManageRouter(r fiber.Router) {
	r.
		Get("/", listAllLinks).
		Post("/create", createLink).
		Post("/update", updateLink).
		Post("/delete", deleteLink)
}

// NavRouter tells the sidebar what this user has set up, so it only offers
// pages that can show something.
func NavRouter(r fiber.Router) {
	r.Get("/", navState)
}

func linkUser(c fiber.Ctx) *auth.User {
	return fiber.Locals[*auth.User](c, auth.ContextKey)
}

func linkError(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, links.ErrInvalid):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_link"})
	case errors.Is(err, links.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "not_found"})
	case errors.Is(err, links.ErrFull):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "too_many_links"})
	default:
		slog.Warn("links: request failed", "err", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal"})
	}
}

func listLinks(c fiber.Ctx) error {
	list, err := links.List(linkUser(c).IsAdmin)
	if err != nil {
		return linkError(c, err)
	}

	return c.JSON(fiber.Map{"links": list})
}

func listAllLinks(c fiber.Ctx) error {
	list, err := links.List(true)
	if err != nil {
		return linkError(c, err)
	}

	return c.JSON(fiber.Map{"links": list, "colors": links.Colors})
}

func createLink(c fiber.Ctx) error {
	var body links.Link
	if err := c.Bind().JSON(&body); err != nil {
		return linkError(c, links.ErrInvalid)
	}

	link, err := links.Create(body)
	if err != nil {
		return linkError(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(link)
}

func updateLink(c fiber.Ctx) error {
	var body links.Link
	if err := c.Bind().JSON(&body); err != nil || body.ID == 0 {
		return linkError(c, links.ErrInvalid)
	}

	link, err := links.Update(body)
	if err != nil {
		return linkError(c, err)
	}

	return c.JSON(link)
}

func deleteLink(c fiber.Ctx) error {
	var body struct {
		ID int64 `json:"id"`
	}
	if err := c.Bind().JSON(&body); err != nil || body.ID == 0 {
		return linkError(c, links.ErrInvalid)
	}

	if err := links.Delete(body.ID); err != nil {
		return linkError(c, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func navState(c fiber.Ctx) error {
	user := linkUser(c)

	features, err := access.Of(user)
	if err != nil {
		return linkError(c, err)
	}
	can := func(feature string) bool { return slices.Contains(features, feature) }

	status, err := connections.StatusByUser(user.ID)
	if err != nil {
		return linkError(c, err)
	}

	machines, err := machine.List(user.ID)
	if err != nil {
		return linkError(c, err)
	}

	list, err := links.List(user.IsAdmin)
	if err != nil {
		return linkError(c, err)
	}

	// a page shows once it is allowed and, where it needs one, connected
	return c.JSON(fiber.Map{
		"grades":     can(access.Grades) && status.Dualis,
		"mail":       can(access.Mail) && status.Mail,
		"moodle":     can(access.Moodle) && status.Moodle,
		"machine":    can(access.Machine) && len(machines) > 0,
		"lights":     can(access.Lights),
		"automation": can(access.Automation),
		"apps":       len(list) > 0,
		"features":   features,
	})
}
