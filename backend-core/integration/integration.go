// Package integration is the door an outside tool comes through: n8n holds a
// token of its own, not a session, and every backend verifies it against the
// same table. A module adds its endpoints through its own Integration hook, so
// a new backend can be reached by a workflow without anything here changing.
package integration

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"maps"
	"strconv"
	"strings"
	"time"

	"home-v4/core/db"
	store "home-v4/core/integration/store"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

//go:embed schema.sql
var Schema string

type Access = store.HomeAccess

const (
	// Prefix is the path the token guards, so the session check can step aside.
	Prefix = "/api/integration/"

	TokenPrefix = "hv4_"
	tokenBytes  = 32
	userKey     = "integration_user"
	rateMax     = 240
	rateSpan    = time.Minute
)

var ErrInvalidToken = errors.New("integration token invalid")

// Guard installs the token check and the rate limit on the integration group.
func Guard(r fiber.Router) {
	r.Use(authenticate, limiter.New(limiter.Config{
		Max:        rateMax,
		Expiration: rateSpan,
		KeyGenerator: func(c fiber.Ctx) string {
			return strconv.FormatInt(User(c), 10)
		},
		LimitReached: func(c fiber.Ctx) error {
			return Fail(c, fiber.StatusTooManyRequests, "too_many_requests")
		},
	}))

	r.Get("/me", func(c fiber.Ctx) error { return c.JSON(fiber.Map{"ok": true}) })
}

func IsPath(c fiber.Ctx) bool {
	return strings.HasPrefix(c.Path(), Prefix)
}

func User(c fiber.Ctx) int64 {
	return fiber.Locals[int64](c, userKey)
}

// Fail answers in the shape the n8n nodes read: a code for the workflow and a
// sentence for the person looking at the failed run.
func Fail(c fiber.Ctx, status int, code string) error {
	return c.Status(status).JSON(fiber.Map{"error": code, "message": messages[code]})
}

// AddMessages lets a module explain its own error codes.
func AddMessages(extra map[string]string) {
	maps.Copy(messages, extra)
}

var messages = map[string]string{
	"unauthorized":      "The home-v4 token is not valid",
	"too_many_requests": "Too many requests to home-v4",
	"invalid_id":        "Invalid id",
	"invalid_body":      "Invalid request",
	"not_found":         "Not found in home-v4",
	"internal":          "home-v4 failed",
}

func authenticate(c fiber.Ctx) error {
	token, ok := strings.CutPrefix(c.Get(fiber.HeaderAuthorization), "Bearer ")
	if !ok {
		return Fail(c, fiber.StatusUnauthorized, "unauthorized")
	}

	userID, err := UserByToken(strings.TrimSpace(token))
	if err != nil {
		return Fail(c, fiber.StatusUnauthorized, "unauthorized")
	}

	c.Locals(userKey, userID)
	return c.Next()
}

func UserByToken(token string) (int64, error) {
	if !strings.HasPrefix(token, TokenPrefix) {
		return 0, ErrInvalidToken
	}

	userID, err := store.HomeUser(db.DB, HashToken(token))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrInvalidToken
	}

	return userID, err
}

func AccessByUser(userID int64) (*Access, error) {
	return store.HomeAccessByUser(db.DB, userID)
}

func SaveAccess(access Access, at string) error {
	return store.SaveHomeAccess(db.DB, access, at)
}

func CredentialIDs() ([]string, error) {
	return store.HomeCredentialIDs(db.DB)
}

func NewToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}

	return TokenPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ID reads the :id of a path, which every module's integration routes use the
// same way.
func ID(c fiber.Ctx) (int64, bool) {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	return id, err == nil && id > 0
}
