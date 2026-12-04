package calendar

import (
	"errors"
	"time"

	"home-v4/core/integration"

	"github.com/gofiber/fiber/v3"
)

// Integration answers the calendar questions a workflow asks before it decides
// anything: what the day holds, what comes next, which series exist.
func Integration(r fiber.Router) {
	integration.AddMessages(map[string]string{"invalid_query": "Invalid day or filter"})

	r.
		Get("/calendar/day", integrationDay).
		Get("/calendar/upcoming", integrationUpcoming).
		Get("/calendar/series", integrationSeries)
}

func integrationFail(c fiber.Ctx, err error) error {
	if errors.Is(err, ErrInvalidDay) || errors.Is(err, ErrInvalidFilter) {
		return integration.Fail(c, fiber.StatusBadRequest, "invalid_query")
	}

	return integration.Fail(c, fiber.StatusInternalServerError, "internal")
}

func integrationQuery(c fiber.Ctx) DayQuery {
	flag := func(name string) bool { return c.Query(name) == "true" }

	return DayQuery{
		Day:       c.Query("day"),
		Source:    c.Query("source"),
		Cancelled: flag("cancelled"),
		Hidden:    flag("hidden"),
		Important: flag("important"),
	}
}

func integrationDay(c fiber.Ctx) error {
	summary, err := Day(integration.User(c), integrationQuery(c), time.Now())
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(summary)
}

func integrationUpcoming(c fiber.Ctx) error {
	event, err := Upcoming(integration.User(c), integrationQuery(c), time.Now())
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(fiber.Map{"event": event})
}

func integrationSeries(c fiber.Ctx) error {
	list, err := SeriesList(integration.User(c), time.Now())
	if err != nil {
		return integrationFail(c, err)
	}

	return c.JSON(fiber.Map{"series": list})
}
