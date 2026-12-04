package connections

import (
	"errors"
	"strconv"
	"time"

	"home-v4/core/auth"
	"home-v4/core/calendar"
	"home-v4/core/syncer"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const (
	verifyRateMax    = 10
	verifyRateWindow = time.Minute
)

func connectionsRouter(r fiber.Router) {
	verifyLimit := limiter.New(limiter.Config{
		Max:        verifyRateMax,
		Expiration: verifyRateWindow,
		KeyGenerator: func(c fiber.Ctx) string {
			return strconv.FormatInt(fiber.Locals[*auth.User](c, auth.ContextKey).ID, 10)
		},
		LimitReached: func(c fiber.Ctx) error {
			return connectionsError(c, fiber.StatusTooManyRequests, "too_many_attempts", "")
		},
	})

	r.Group("/dhbw").
		Get("/", dhbwStatus).
		Post("/name", verifyLimit, dhbwSetName).
		Post("/name/delete", dhbwDeleteName).
		Post("/passwords/delete", dhbwDeletePasswords).
		Post("/dualis/reset", dualisReset).
		Post("/:module/password", verifyLimit, dhbwSetPassword).
		Post("/:module/password/delete", dhbwDeletePassword)

	r.Group("/timetable").
		Get("/", timetableStatus).
		Post("/", verifyLimit, timetableSet).
		Post("/delete", timetableDelete)
}

type dhbwName struct {
	Name string `json:"name"`
}

type timetableCourse struct {
	Site   string `json:"site"`
	Course string `json:"course"`
}

type dhbwPassword struct {
	Password string `json:"password"`
}

type resetBody struct {
	Confirm bool `json:"confirm"`
}

func connectionsError(c fiber.Ctx, status int, code string, module Module) error {
	body := fiber.Map{"error": code}
	if module != "" {
		body["module"] = module
	}

	return c.Status(status).JSON(body)
}

func connectionsResult(c fiber.Ctx, err error) error {
	var module Module
	var moduleErr *ModuleError
	if errors.As(err, &moduleErr) {
		module = moduleErr.Module
	}

	switch {
	case err == nil:
		return c.SendStatus(fiber.StatusNoContent)
	case errors.Is(err, ErrInvalidName):
		return connectionsError(c, fiber.StatusBadRequest, "invalid_name", "")
	case errors.Is(err, ErrInvalidPassword):
		return connectionsError(c, fiber.StatusBadRequest, "invalid_password", "")
	case errors.Is(err, ErrUnknownModule):
		return connectionsError(c, fiber.StatusNotFound, "unknown_module", "")
	case errors.Is(err, ErrNameMissing):
		return connectionsError(c, fiber.StatusPreconditionFailed, "name_missing", "")
	case errors.Is(err, ErrDualisLocked):
		return connectionsError(c, fiber.StatusLocked, "locked", Dualis)
	case errors.Is(err, ErrDualisBackoff):
		return connectionsError(c, fiber.StatusTooManyRequests, "backoff", Dualis)
	case errors.Is(err, ErrLoginFailed):
		return connectionsError(c, fiber.StatusUnprocessableEntity, "login_failed", module)
	case errors.Is(err, ErrVerifyFailed):
		return connectionsError(c, fiber.StatusBadGateway, "verify_failed", module)
	default:
		return connectionsError(c, fiber.StatusInternalServerError, "internal", "")
	}
}

func dhbwStatus(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	status, err := StatusByUser(user.ID)
	if err != nil {
		return fiber.ErrInternalServerError
	}

	return c.JSON(status)
}

func dhbwSetName(c fiber.Ctx) error {
	var body dhbwName
	if err := c.Bind().JSON(&body); err != nil {
		return connectionsError(c, fiber.StatusBadRequest, "invalid_body", "")
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)
	err := SetName(user.ID, body.Name)
	if err == nil {
		for _, module := range Modules {
			syncer.Trigger(user.ID, string(module))
		}
	}

	return connectionsResult(c, err)
}

func dhbwDeleteName(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)
	return connectionsResult(c, RemoveName(user.ID))
}

func dhbwSetPassword(c fiber.Ctx) error {
	var body dhbwPassword
	if err := c.Bind().JSON(&body); err != nil {
		return connectionsError(c, fiber.StatusBadRequest, "invalid_body", "")
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)
	module := Module(c.Params("module"))
	err := SetPassword(user.ID, module, body.Password)
	if err == nil {
		syncer.Trigger(user.ID, string(module))
	}

	return connectionsResult(c, err)
}

func dhbwDeletePassword(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)
	module := Module(c.Params("module"))
	return connectionsResult(c, RemovePassword(user.ID, module))
}

func dhbwDeletePasswords(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)
	return connectionsResult(c, RemovePasswords(user.ID))
}

func timetableStatus(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	course, err := calendar.TimetableCourse(user.ID)
	if err != nil {
		return fiber.ErrInternalServerError
	}

	return c.JSON(fiber.Map{"course": course})
}

func timetableSet(c fiber.Ctx) error {
	var body timetableCourse
	if err := c.Bind().JSON(&body); err != nil {
		return connectionsError(c, fiber.StatusBadRequest, "invalid_body", "")
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	err := calendar.SetTimetable(user.ID, body.Site, body.Course)
	switch {
	case err == nil:
		syncer.Trigger(user.ID, calendar.Timetable)
		return c.SendStatus(fiber.StatusNoContent)
	case errors.Is(err, calendar.ErrInvalidCourse):
		return connectionsError(c, fiber.StatusBadRequest, "invalid_course", "")
	case errors.Is(err, calendar.ErrUnknownCourse):
		return connectionsError(c, fiber.StatusUnprocessableEntity, "unknown_course", "")
	case errors.Is(err, calendar.ErrVerifyFailed):
		return connectionsError(c, fiber.StatusBadGateway, "verify_failed", "")
	default:
		return connectionsError(c, fiber.StatusInternalServerError, "internal", "")
	}
}

func timetableDelete(c fiber.Ctx) error {
	user := fiber.Locals[*auth.User](c, auth.ContextKey)

	if err := calendar.RemoveTimetable(user.ID); err != nil {
		return connectionsError(c, fiber.StatusInternalServerError, "internal", "")
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func dualisReset(c fiber.Ctx) error {
	var body resetBody
	if err := c.Bind().JSON(&body); err != nil {
		return connectionsError(c, fiber.StatusBadRequest, "invalid_body", "")
	}
	if !body.Confirm {
		return connectionsError(c, fiber.StatusBadRequest, "confirm_required", Dualis)
	}

	user := fiber.Locals[*auth.User](c, auth.ContextKey)
	if err := ResetDualis(user.ID); err != nil {
		return connectionsError(c, fiber.StatusInternalServerError, "internal", "")
	}

	return c.SendStatus(fiber.StatusNoContent)
}
