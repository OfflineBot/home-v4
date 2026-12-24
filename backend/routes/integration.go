package routes

import (
	"errors"
	"home-v4/backend/services/access"
	"strconv"
	"strings"
	"time"

	"home-v4/backend/services/domain_page/automation"
	"home-v4/backend/services/domain_page/calendar"
	"home-v4/backend/services/domain_page/grades"
	"home-v4/backend/services/domain_page/lights"
	"home-v4/backend/services/domain_page/machine"
	"home-v4/backend/services/domain_page/mail"
	"home-v4/backend/services/domain_page/notify"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

const (
	integrationPrefix   = "/api/integration/"
	integrationUserKey  = "integration_user"
	integrationRateMax  = 240
	integrationRateSpan = time.Minute
)

func integrationRouter(r fiber.Router) {
	r.Use(integrationAuth, limiter.New(limiter.Config{
		Max:        integrationRateMax,
		Expiration: integrationRateSpan,
		KeyGenerator: func(c fiber.Ctx) string {
			return strconv.FormatInt(integrationUser(c), 10)
		},
		LimitReached: func(c fiber.Ctx) error {
			return integrationError(c, fiber.StatusTooManyRequests, "too_many_requests")
		},
	}))

	need := func(feature string) fiber.Handler {
		return access.RequireID(feature, integrationUser)
	}
	machines := need(access.Machine)
	lightsOn := need(access.Lights)

	r.
		Get("/me", integrationMe).
		Get("/calendar/day", integrationDay).
		Get("/calendar/upcoming", integrationUpcoming).
		Get("/calendar/series", integrationSeries).
		Get("/calendar/categories", integrationCategories).
		Get("/calendar/events", integrationEvents).
		Post("/calendar/events", integrationCreateEvent).
		Get("/machines", machines, integrationMachines).
		Post("/machines/:id/wake", machines, integrationWake).
		Get("/machines/:id/status", machines, integrationMachineStatus).
		Get("/lights", lightsOn, integrationLights).
		Get("/lights/scene", lightsOn, integrationLightScene).
		Post("/lights/scene", lightsOn, integrationApplyScene).
		Post("/lights/sleep", lightsOn, integrationStartSleep).
		Post("/lights/sleep/cancel", lightsOn, integrationCancelSleep).
		Get("/lights/:id/state", lightsOn, integrationLightState).
		Post("/lights/:id/state", lightsOn, integrationSetLight).
		Get("/lights/:id/presets", lightsOn, integrationPresets).
		Get("/grades", need(access.Grades), integrationGrades).
		Get("/mail/recent", need(access.Mail), integrationMail).
		Post("/notify", integrationNotify)
}

func isIntegrationPath(c fiber.Ctx) bool {
	return strings.HasPrefix(c.Path(), integrationPrefix)
}

func integrationAuth(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
	if !ok {
		return integrationError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	userID, err := automation.UserByToken(strings.TrimSpace(token))
	if err != nil {
		return integrationError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	c.Locals(integrationUserKey, userID)
	return c.Next()
}

func integrationUser(c fiber.Ctx) int64 {
	return fiber.Locals[int64](c, integrationUserKey)
}

func integrationError(c fiber.Ctx, status int, code string) error {
	return c.Status(status).JSON(fiber.Map{"error": code, "message": integrationMessages[code]})
}

var integrationMessages = map[string]string{
	"unauthorized":      "The home-v4 token is not valid",
	"too_many_requests": "Too many requests to home-v4",
	"invalid_query":     "Invalid day or filter",
	"invalid_event":     "Check the title, start and end of the event",
	"invalid_category":  "No calendar category with this id or name that you may write to",
	"invalid_id":        "Invalid id",
	"invalid_change":    "Invalid light change",
	"unknown_scene":     "Unknown light scene",
	"invalid_sleep":     "A sleep timer runs 1 to 255 minutes",
	"not_found":         "Not found in home-v4",
	"unreachable":       "The device is not reachable",
	"wake_failed":       "Wake on LAN failed",
	"internal":          "home-v4 failed",
}

func integrationResult(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, calendar.ErrInvalidDay), errors.Is(err, calendar.ErrInvalidFilter):
		return integrationError(c, fiber.StatusBadRequest, "invalid_query")
	case errors.Is(err, calendar.ErrInvalidEvent), errors.Is(err, calendar.ErrInvalidMark):
		return integrationError(c, fiber.StatusBadRequest, "invalid_event")
	case errors.Is(err, calendar.ErrInvalidCategory):
		return integrationError(c, fiber.StatusBadRequest, "invalid_category")
	case errors.Is(err, machine.ErrNotFound), errors.Is(err, lights.ErrNotFound):
		return integrationError(c, fiber.StatusNotFound, "not_found")
	case errors.Is(err, lights.ErrInvalidChange):
		return integrationError(c, fiber.StatusBadRequest, "invalid_change")
	case errors.Is(err, lights.ErrUnknownScene):
		return integrationError(c, fiber.StatusBadRequest, "unknown_scene")
	case errors.Is(err, lights.ErrInvalidSleep):
		return integrationError(c, fiber.StatusBadRequest, "invalid_sleep")
	case errors.Is(err, lights.ErrUnreachable), errors.Is(err, lights.ErrNotWLED):
		return integrationError(c, fiber.StatusBadGateway, "unreachable")
	case errors.Is(err, machine.ErrWakeFailed):
		return integrationError(c, fiber.StatusBadGateway, "wake_failed")
	}

	return integrationError(c, fiber.StatusInternalServerError, "internal")
}

func integrationID(c fiber.Ctx) (int64, bool) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	return id, err == nil && id > 0
}

func dayQuery(c fiber.Ctx) calendar.DayQuery {
	flag := func(name string) bool { return c.Query(name) == "true" }

	return calendar.DayQuery{
		Day:       c.Query("day"),
		Source:    c.Query("source"),
		Cancelled: flag("cancelled"),
		Hidden:    flag("hidden"),
		Important: flag("important"),
	}
}

func integrationMe(c fiber.Ctx) error {
	features := []string{}
	for _, feature := range access.Features {
		if ok, err := access.AllowedID(integrationUser(c), feature); err == nil && ok {
			features = append(features, feature)
		}
	}

	return c.JSON(fiber.Map{"ok": true, "features": features})
}

func integrationCategories(c fiber.Ctx) error {
	list, err := calendar.Categories(integrationUser(c))
	if err != nil {
		return integrationResult(c, err)
	}

	type entry struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Color     string `json:"color"`
		CanEdit   bool   `json:"can_edit"`
		SharedBy  string `json:"shared_by,omitempty"`
		Timetable bool   `json:"timetable"`
	}

	out := make([]entry, 0, len(list))
	for _, category := range list {
		out = append(out, entry{
			ID: category.ID, Name: category.Name, Color: category.Color,
			CanEdit: category.CanEdit && category.Source == "", SharedBy: category.SharedBy,
			Timetable: category.Source != "",
		})
	}

	return c.JSON(fiber.Map{"categories": out})
}

// integrationEvents lists the events between two days, "from" and "to" as
// YYYY-MM-DD; without them the next seven days.
func integrationEvents(c fiber.Ctx) error {
	fromDay, toDay := c.Query("from"), c.Query("to")
	if fromDay == "" && toDay == "" {
		today := time.Now().In(calendar.Location())
		fromDay = today.Format(time.DateOnly)
		toDay = today.AddDate(0, 0, 7).Format(time.DateOnly)
	}

	from, to, err := calendar.ParseRange(fromDay, toDay)
	if err != nil {
		return integrationError(c, fiber.StatusBadRequest, "invalid_query")
	}

	filter, err := calendar.ParseFilter(c.Query("categories"), c.Query("marks"), c.Query("sources"), c.Query("visible"))
	if err != nil {
		return integrationError(c, fiber.StatusBadRequest, "invalid_query")
	}

	events, err := calendar.Events(integrationUser(c), from, to, filter)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"events": events})
}

type integrationEventBody struct {
	Title       string   `json:"title"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Category    string   `json:"category"`
	Categories  []string `json:"categories"`
	Room        string   `json:"room"`
	Description string   `json:"description"`
	Mark        string   `json:"mark"`
}

// integrationCreateEvent adds an event; categories may be named by id or by
// name, so a workflow does not need to know the ids.
func integrationCreateEvent(c fiber.Ctx) error {
	var body integrationEventBody
	if err := c.Bind().JSON(&body); err != nil {
		return integrationError(c, fiber.StatusBadRequest, "invalid_event")
	}

	userID := integrationUser(c)
	names := body.Categories
	if body.Category != "" {
		names = append([]string{body.Category}, names...)
	}
	if len(names) == 0 {
		return integrationError(c, fiber.StatusBadRequest, "invalid_category")
	}

	keys := make([]string, 0, len(names))
	for _, name := range names {
		key, err := calendar.ResolveCategory(userID, name)
		if err != nil {
			return integrationResult(c, err)
		}
		keys = append(keys, key)
	}

	item, err := calendar.SaveEvent(userID, calendar.EventInput{
		CategoryIDs: keys,
		Title:       body.Title,
		Start:       body.Start,
		End:         body.End,
		Room:        body.Room,
		Description: body.Description,
		Mark:        body.Mark,
	})
	if err != nil {
		return integrationResult(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(item)
}

func integrationDay(c fiber.Ctx) error {
	summary, err := calendar.Day(integrationUser(c), dayQuery(c), time.Now())
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(summary)
}

func integrationSeries(c fiber.Ctx) error {
	list, err := calendar.SeriesList(integrationUser(c), time.Now())
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"series": list})
}

func integrationUpcoming(c fiber.Ctx) error {
	event, err := calendar.Upcoming(integrationUser(c), dayQuery(c), time.Now())
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"event": event})
}

type integrationMachine struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	IP   string `json:"ip"`
	MAC  string `json:"mac"`
}

func integrationMachines(c fiber.Ctx) error {
	list, err := machine.List(integrationUser(c))
	if err != nil {
		return integrationResult(c, err)
	}

	machines := make([]integrationMachine, 0, len(list))
	for _, m := range list {
		machines = append(machines, integrationMachine{ID: m.ID, Name: m.Name, IP: m.IP, MAC: m.MAC})
	}

	return c.JSON(fiber.Map{"machines": machines})
}

func integrationWake(c fiber.Ctx) error {
	id, ok := integrationID(c)
	if !ok {
		return integrationError(c, fiber.StatusBadRequest, "invalid_id")
	}

	if err := machine.Wake(integrationUser(c), id); err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"id": id, "woken": true})
}

func integrationMachineStatus(c fiber.Ctx) error {
	id, ok := integrationID(c)
	if !ok {
		return integrationError(c, fiber.StatusBadRequest, "invalid_id")
	}

	status, err := machine.CheckOnline(integrationUser(c), id)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(status)
}

func integrationLights(c fiber.Ctx) error {
	list, err := lights.List(integrationUser(c))
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"lights": list})
}

func integrationLightState(c fiber.Ctx) error {
	id, ok := integrationID(c)
	if !ok {
		return integrationError(c, fiber.StatusBadRequest, "invalid_id")
	}

	state, err := lights.CurrentState(integrationUser(c), id)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(state)
}

func integrationSetLight(c fiber.Ctx) error {
	id, ok := integrationID(c)
	if !ok {
		return integrationError(c, fiber.StatusBadRequest, "invalid_id")
	}

	var change lights.Change
	if err := c.Bind().JSON(&change); err != nil {
		return integrationError(c, fiber.StatusBadRequest, "invalid_change")
	}

	state, err := lights.SetState(integrationUser(c), id, change)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(state)
}

// integrationLightScene reports which scene the room is in and what countdowns
// are running, so a workflow can decide before it switches anything.
func integrationLightScene(c fiber.Ctx) error {
	status, err := lights.Current(integrationUser(c))
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(status)
}

func integrationApplyScene(c fiber.Ctx) error {
	var body struct {
		Scene string `json:"scene"`
	}
	if err := c.Bind().JSON(&body); err != nil {
		return integrationError(c, fiber.StatusBadRequest, "unknown_scene")
	}

	result, err := lights.Apply(integrationUser(c), body.Scene)
	if err != nil {
		return integrationResult(c, err)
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
		return integrationError(c, fiber.StatusBadRequest, "invalid_sleep")
	}

	result, err := lights.StartSleep(integrationUser(c), body.Minutes, body.Fade, body.Shelly)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(result)
}

func integrationCancelSleep(c fiber.Ctx) error {
	result, err := lights.CancelSleep(integrationUser(c), nil)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(result)
}

func integrationPresets(c fiber.Ctx) error {
	id, ok := integrationID(c)
	if !ok {
		return integrationError(c, fiber.StatusBadRequest, "invalid_id")
	}

	presets, err := lights.Presets(integrationUser(c), id)
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"presets": presets})
}

// integrationGrades feeds the grade trigger: every module, graded or not, so
// the node can tell which ones are new since it last looked.
func integrationGrades(c fiber.Ctx) error {
	list, err := grades.ByUser(integrationUser(c))
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"grades": list, "semesters": grades.Semesters(list)})
}

func integrationMail(c fiber.Ctx) error {
	messages, total, err := mail.Messages(
		integrationUser(c),
		c.Query("folder", "inbox"),
		mail.Filter{UnreadOnly: c.Query("unread") == "true"},
		fiber.Query(c, "limit", 25),
		0,
	)
	// a trigger may poll long before the mailbox is connected
	if errors.Is(err, mail.ErrUnknownFolder) {
		return c.JSON(fiber.Map{"messages": []any{}, "total": 0})
	}
	if err != nil {
		return integrationResult(c, err)
	}

	return c.JSON(fiber.Map{"messages": messages, "total": total})
}

func integrationNotify(c fiber.Ctx) error {
	var body notify.Message
	if err := c.Bind().JSON(&body); err != nil {
		return integrationError(c, fiber.StatusBadRequest, "invalid_body")
	}

	body.Source = "n8n"
	message, err := notify.Send(integrationUser(c), body)
	if err != nil {
		if errors.Is(err, notify.ErrInvalidMessage) {
			return integrationError(c, fiber.StatusBadRequest, "title_required")
		}
		return integrationError(c, fiber.StatusInternalServerError, "internal")
	}

	return c.JSON(fiber.Map{"sent": true, "id": message.ID})
}
