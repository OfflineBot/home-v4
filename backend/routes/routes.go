package routes

import (
	domainpage "home-v4/backend/routes/domain_page"
	"home-v4/backend/services/access"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
	"github.com/gofiber/fiber/v3/middleware/skip"
)

var publicPaths = []string{
	"/api/health",
	"/api/auth/login",
	"/api/auth/register",
	"/api/auth/sso",
	"/api/auth/sso/start",
	"/api/auth/sso/callback",
	"/api/auth/sso/exchange",
	domainpage.TerminalConnectPath,
	domainpage.NotifyHookPath,
	domainpage.ExplorePath,
	domainpage.AppVersionPath,
}

// / collects all routs from the router and groups them
func CollectRoutes(r fiber.Router) {
	r.Use(bufferBody)
	r.Use(skip.New(authMiddleware, isPublicPath))

	adminRouter(r.Group("/admin", adminMiddleware))
	authRouter(r.Group("/auth"))
	connectionsRouter(r.Group("/connections"))
	syncRouter(r.Group("/sync"))
	// the terminal socket carries no session: its ticket was issued behind the
	// same access check, so the check is skipped for the socket itself
	domainpage.MachineRouter(r.Group("/machine", skip.New(access.Require(access.Machine), isTerminalConnect)))
	domainpage.GradesRouter(r.Group("/grades", access.Require(access.Grades)))
	domainpage.MoodleRouter(r.Group("/moodle", access.Require(access.Moodle)))
	domainpage.MailRouter(r.Group("/mail", access.Require(access.Mail)))
	domainpage.CalendarRouter(r.Group("/calendar"))
	domainpage.AutomationRouter(r.Group("/automation", access.Require(access.Automation)))
	domainpage.LightRouter(r.Group("/lights", access.Require(access.Lights)))
	domainpage.NotifyRouter(r.Group("/notifications"))
	domainpage.ReleasesRouter(r.Group("/releases"))
	domainpage.LinksRouter(r.Group("/links"))
	domainpage.NavRouter(r.Group("/nav"))
	domainpage.ExploreRouter(r.Group("/explore"))
	domainpage.AppRouter(r.Group("/app"))
	domainpage.SettingsRouter(r.Group("/settings"))
	integrationRouter(r.Group("/integration"))

	// the hook carries its key in the URL, so it is rate limited by itself
	r.Add([]string{fiber.MethodGet, fiber.MethodPost}, "/notify-me", limiter.New(limiter.Config{
		Max:        hookRateMax,
		Expiration: time.Minute,
		KeyGenerator: func(c fiber.Ctx) string {
			return c.IP() + ":" + c.Query("user")
		},
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "too_many_requests"})
		},
	}), domainpage.NotifyHook)
}

const hookRateMax = 60

func bufferBody(c fiber.Ctx) error {
	req := c.Request()
	if !req.IsBodyStream() || c.Path() == domainpage.ReleasesUploadPath {
		return c.Next()
	}

	data, err := io.ReadAll(io.LimitReader(req.BodyStream(), fiber.DefaultBodyLimit+1))
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_body"})
	}
	if len(data) > fiber.DefaultBodyLimit {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{"error": "body_too_large"})
	}

	req.SetBody(data)
	return c.Next()
}

func isTerminalConnect(c fiber.Ctx) bool {
	return strings.TrimSuffix(c.Path(), "/") == domainpage.TerminalConnectPath
}

func isPublicPath(c fiber.Ctx) bool {
	return slices.Contains(publicPaths, strings.TrimSuffix(c.Path(), "/")) ||
		isIntegrationPath(c) || domainpage.IsReleasesPath(c)
}
