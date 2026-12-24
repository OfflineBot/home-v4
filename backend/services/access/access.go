// Package access decides which parts of home-v4 a user may use. An admin
// grants them per user; admins themselves may use everything.
package access

import (
	_ "embed"
	"errors"
	"slices"

	"home-v4/backend/services/auth"
	"home-v4/backend/services/db"

	"github.com/gofiber/fiber/v3"
)

//go:embed schema.sql
var Schema string

const (
	Grades     = "grades"
	Moodle     = "moodle"
	Mail       = "mail"
	Machine    = "machine"
	Lights     = "lights"
	Automation = "automation"
)

// Features are the parts an admin can switch per user, in the order the
// admin page lists them. The calendar and the apps page are always there.
var Features = []string{Grades, Moodle, Mail, Machine, Lights, Automation}

var ErrUnknownFeature = errors.New("unknown feature")

// ForModule maps a connection module or sync job to the feature it serves;
// "" means it is not limited.
func ForModule(name string) string {
	switch name {
	case "dualis", "grades":
		return Grades
	case "moodle":
		return Moodle
	case "mail":
		return Mail
	}

	return ""
}

// Seed gives every user that existed before features were introduced every
// feature, once.
func Seed() error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var seeded bool
	if err := tx.QueryRow("SELECT EXISTS (SELECT 1 FROM user_features_seeded)").Scan(&seeded); err != nil || seeded {
		return err
	}

	for _, feature := range Features {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO user_features (user_id, feature) SELECT id, ? FROM users",
			feature,
		); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("INSERT INTO user_features_seeded (id) VALUES (1)"); err != nil {
		return err
	}

	return tx.Commit()
}

// Granted lists the features stored for the user, admin or not.
func Granted(userID int64) ([]string, error) {
	rows, err := db.DB.Query("SELECT feature FROM user_features WHERE user_id = ?", userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stored := map[string]bool{}
	for rows.Next() {
		var feature string
		if err := rows.Scan(&feature); err != nil {
			return nil, err
		}
		stored[feature] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	list := []string{}
	for _, feature := range Features {
		if stored[feature] {
			list = append(list, feature)
		}
	}

	return list, nil
}

// Of is what the user may use: everything for an admin.
func Of(user *auth.User) ([]string, error) {
	if user.IsAdmin {
		return slices.Clone(Features), nil
	}

	return Granted(user.ID)
}

func Allowed(user *auth.User, feature string) (bool, error) {
	if user == nil {
		return false, nil
	}
	if user.IsAdmin || !slices.Contains(Features, feature) {
		return true, nil
	}

	return has(user.ID, feature)
}

// AllowedID answers for a user known only by id, as the integration API is.
func AllowedID(userID int64, feature string) (bool, error) {
	if !slices.Contains(Features, feature) {
		return true, nil
	}

	var allowed bool
	err := db.DB.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND is_admin = 1)
			OR EXISTS (SELECT 1 FROM user_features WHERE user_id = ? AND feature = ?)`,
		userID, userID, feature,
	).Scan(&allowed)

	return allowed, err
}

func has(userID int64, feature string) (bool, error) {
	var allowed bool
	err := db.DB.QueryRow(
		"SELECT EXISTS (SELECT 1 FROM user_features WHERE user_id = ? AND feature = ?)",
		userID, feature,
	).Scan(&allowed)

	return allowed, err
}

// Set replaces the features of a user.
func Set(userID int64, features []string) error {
	for _, feature := range features {
		if !slices.Contains(Features, feature) {
			return ErrUnknownFeature
		}
	}

	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM user_features WHERE user_id = ?", userID); err != nil {
		return err
	}
	for _, feature := range features {
		if _, err := tx.Exec(
			"INSERT OR IGNORE INTO user_features (user_id, feature) VALUES (?, ?)",
			userID, feature,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func forbidden(c fiber.Ctx, feature string) error {
	return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "feature_disabled", "feature": feature})
}

// Require lets a signed-in request through only if the user may use feature.
func Require(feature string) fiber.Handler {
	return func(c fiber.Ctx) error {
		ok, err := Allowed(fiber.Locals[*auth.User](c, auth.ContextKey), feature)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal"})
		}
		if !ok {
			return forbidden(c, feature)
		}

		return c.Next()
	}
}

// RequireModule is Require for routes that name their module or job in a
// path parameter.
func RequireModule(param string) fiber.Handler {
	return func(c fiber.Ctx) error {
		feature := ForModule(c.Params(param))
		if feature == "" {
			return c.Next()
		}

		return Require(feature)(c)
	}
}

// RequireID is Require for the integration API, which knows the user by id.
func RequireID(feature string, userOf func(fiber.Ctx) int64) fiber.Handler {
	return func(c fiber.Ctx) error {
		ok, err := AllowedID(userOf(c), feature)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal"})
		}
		if !ok {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error":   "feature_disabled",
				"feature": feature,
				"message": "An admin has not enabled " + feature + " for this account",
			})
		}

		return c.Next()
	}
}
