// Package links holds the other services of the server that the apps page
// points to, such as OpenCloud or Forgejo. An admin keeps the list; every
// user sees it, except the entries marked for admins only.
package links

import (
	_ "embed"
	"errors"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"home-v4/backend/services/db"
)

//go:embed schema.sql
var Schema string

const (
	maxName        = 40
	maxDescription = 160
	maxURL         = 300
	maxLinks       = 50
)

var Colors = []string{
	"rosewater", "flamingo", "pink", "mauve", "red", "maroon", "peach",
	"yellow", "green", "teal", "sky", "sapphire", "blue", "lavender",
}

var (
	ErrInvalid  = errors.New("invalid link")
	ErrNotFound = errors.New("not found")
	ErrFull     = errors.New("too many links")
)

type Link struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Color       string `json:"color"`
	AdminOnly   bool   `json:"admin_only"`
	Position    int    `json:"position"`
}

func clean(value string, max int) (string, bool) {
	value = strings.TrimSpace(value)
	return value, utf8.RuneCountInString(value) <= max
}

// Validate trims the fields and checks them. Only http and https are let
// through, so a link can never run script in the page that shows it.
func Validate(link *Link) error {
	var ok bool
	if link.Name, ok = clean(link.Name, maxName); !ok || link.Name == "" {
		return ErrInvalid
	}
	if link.Description, ok = clean(link.Description, maxDescription); !ok {
		return ErrInvalid
	}
	if link.URL, ok = clean(link.URL, maxURL); !ok {
		return ErrInvalid
	}

	parsed, err := url.Parse(link.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return ErrInvalid
	}

	if link.Color == "" {
		link.Color = "blue"
	}
	if !slices.Contains(Colors, link.Color) {
		return ErrInvalid
	}

	return nil
}

// List returns the links a user may see, in the order the admin set.
func List(isAdmin bool) ([]Link, error) {
	rows, err := db.DB.Query(
		`SELECT id, name, url, description, color, admin_only, position
			FROM app_links WHERE admin_only = 0 OR ?
			ORDER BY position, id`,
		isAdmin,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []Link{}
	for rows.Next() {
		var link Link
		if err := rows.Scan(&link.ID, &link.Name, &link.URL, &link.Description,
			&link.Color, &link.AdminOnly, &link.Position); err != nil {
			return nil, err
		}
		list = append(list, link)
	}

	return list, rows.Err()
}

func Create(link Link) (*Link, error) {
	if err := Validate(&link); err != nil {
		return nil, err
	}

	var count int
	if err := db.DB.QueryRow("SELECT count(*) FROM app_links").Scan(&count); err != nil {
		return nil, err
	}
	if count >= maxLinks {
		return nil, ErrFull
	}

	result, err := db.DB.Exec(
		`INSERT INTO app_links (name, url, description, color, admin_only, position)
			VALUES (?, ?, ?, ?, ?, ?)`,
		link.Name, link.URL, link.Description, link.Color, link.AdminOnly, link.Position,
	)
	if err != nil {
		return nil, err
	}

	if link.ID, err = result.LastInsertId(); err != nil {
		return nil, err
	}

	return &link, nil
}

func Update(link Link) (*Link, error) {
	if err := Validate(&link); err != nil {
		return nil, err
	}

	result, err := db.DB.Exec(
		`UPDATE app_links SET name = ?, url = ?, description = ?, color = ?,
			admin_only = ?, position = ?, updated_at = datetime('now')
			WHERE id = ?`,
		link.Name, link.URL, link.Description, link.Color, link.AdminOnly, link.Position, link.ID,
	)
	if err != nil {
		return nil, err
	}

	if affected, err := result.RowsAffected(); err != nil {
		return nil, err
	} else if affected == 0 {
		return nil, ErrNotFound
	}

	return &link, nil
}

func Delete(id int64) error {
	result, err := db.DB.Exec("DELETE FROM app_links WHERE id = ?", id)
	if err != nil {
		return err
	}

	if affected, err := result.RowsAffected(); err != nil {
		return err
	} else if affected == 0 {
		return ErrNotFound
	}

	return nil
}
