package settings

import (
	_ "embed"
	"errors"
	"slices"
	"strings"

	"home-v4/core/db"
	store "home-v4/core/settings/store"
)

//go:embed schema.sql
var Schema string

type Settings = store.Settings

var ErrInvalidTheme = errors.New("invalid theme")

// The names both clients use for `data-theme` and for their own flavour. Mocha
// is the default and the one a new account starts with.
const (
	ThemeDark   = "dark"
	ThemeLight  = "light"
	ThemeMellow = "mellow"

	DefaultTheme = ThemeDark
)

var Themes = []string{ThemeDark, ThemeLight, ThemeMellow}

func ByUser(userID int64) (*Settings, error) {
	settings, err := store.ByUser(db.DB, userID)
	if err != nil {
		return nil, err
	}

	settings.Theme = known(settings.Theme)
	return settings, nil
}

func SetTheme(userID int64, theme string) error {
	theme = strings.TrimSpace(theme)
	if !slices.Contains(Themes, theme) {
		return ErrInvalidTheme
	}

	return store.SetTheme(db.DB, userID, theme)
}

// The column was written with flavour names before the clients agreed on the
// role names, and a schema file cannot change a default that already exists,
// so the old spellings are read as what they meant.
func known(theme string) string {
	switch theme {
	case ThemeDark, ThemeLight, ThemeMellow:
		return theme
	case "mocha":
		return ThemeDark
	case "latte":
		return ThemeLight
	default:
		return DefaultTheme
	}
}
