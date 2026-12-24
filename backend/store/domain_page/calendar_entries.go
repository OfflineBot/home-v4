package domainpage

import (
	"database/sql"
)

type CalendarCategory struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Source   string `json:"source,omitempty"`
	Hidden   bool   `json:"hidden"`
	Position int    `json:"-"`
}

type CalendarEntry struct {
	OwnerID     int64
	ID          string
	Title       string
	Start       string
	End         string
	Room        string
	Description string
	Mark        string
}

// CategoryRef names a category across users: ids are only unique per owner.
type CategoryRef struct {
	Owner int64
	ID    string
}

// EntryLink is one category an entry sits in, as far as one user can see it.
type EntryLink struct {
	Ref     CategoryRef
	CanEdit bool
}

// VisibleEntry is an entry as one user sees it: only the categories they can
// see, their own mark, and who the entry belongs to.
type VisibleEntry struct {
	CalendarEntry
	OwnerName  string
	Links      []EntryLink
	ViewerMark *string
}

type SharedCategory struct {
	CalendarCategory
	OwnerID   int64
	OwnerName string
	CanEdit   bool
}

type CalendarShare struct {
	UserID   int64  `json:"-"`
	UserName string `json:"user"`
	CanEdit  bool   `json:"can_edit"`
}

const (
	calendarCategoryColumns = "id, name, color, source, hidden, position"
	calendarEntryColumns    = "owner_id, id, title, start_at, end_at, room, description, mark"
)

func CalendarCategories(conn *sql.DB, ownerID int64) ([]CalendarCategory, error) {
	rows, err := conn.Query(
		"SELECT "+calendarCategoryColumns+" FROM calendar_categories WHERE owner_id = ? ORDER BY position, name",
		ownerID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	categories := []CalendarCategory{}
	for rows.Next() {
		var c CalendarCategory
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.Source, &c.Hidden, &c.Position); err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}

	return categories, rows.Err()
}

func CalendarCategoryByID(conn *sql.DB, ownerID int64, id string) (*CalendarCategory, error) {
	var c CalendarCategory

	err := conn.QueryRow(
		"SELECT "+calendarCategoryColumns+" FROM calendar_categories WHERE owner_id = ? AND id = ?",
		ownerID, id,
	).Scan(&c.ID, &c.Name, &c.Color, &c.Source, &c.Hidden, &c.Position)
	if err != nil {
		return nil, err
	}

	return &c, nil
}

func EnsureCalendarCategory(conn *sql.DB, ownerID int64, c CalendarCategory) error {
	_, err := conn.Exec(`
		INSERT OR IGNORE INTO calendar_categories (owner_id, id, name, color, source, hidden, position)
		VALUES (?, ?, ?, ?, ?, 0, (SELECT coalesce(max(position) + 1, 0) FROM calendar_categories WHERE owner_id = ?))`,
		ownerID, c.ID, c.Name, c.Color, c.Source, ownerID,
	)
	return err
}

func SaveCalendarCategory(conn *sql.DB, ownerID int64, c CalendarCategory) error {
	_, err := conn.Exec(`
		INSERT INTO calendar_categories (owner_id, id, name, color, source, hidden, position)
		VALUES (?, ?, ?, ?, ?, ?, (SELECT coalesce(max(position) + 1, 0) FROM calendar_categories WHERE owner_id = ?))
		ON CONFLICT (owner_id, id) DO UPDATE SET
			name = excluded.name,
			color = excluded.color,
			hidden = excluded.hidden`,
		ownerID, c.ID, c.Name, c.Color, c.Source, c.Hidden, ownerID,
	)
	return err
}

// DeleteCalendarCategory removes the category, its links and its shares, and
// then every entry that is left in no category at all.
func DeleteCalendarCategory(conn *sql.DB, ownerID int64, id string) error {
	result, err := conn.Exec("DELETE FROM calendar_categories WHERE owner_id = ? AND id = ?", ownerID, id)
	if err != nil {
		return err
	}
	if err := affectedOne(result); err != nil {
		return err
	}

	return DeleteOrphanCalendarEntries(conn)
}

// CalendarEntries are the entries a user owns, whatever category they are in.
func CalendarEntries(conn *sql.DB, ownerID int64, from, to string) ([]CalendarEntry, error) {
	rows, err := conn.Query(
		"SELECT "+calendarEntryColumns+" FROM calendar_entries WHERE owner_id = ? AND start_at < ? AND end_at > ? ORDER BY start_at, end_at, title",
		ownerID, to, from,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []CalendarEntry{}
	for rows.Next() {
		e, err := scanCalendarEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *e)
	}

	return entries, rows.Err()
}

func CalendarEntryByID(conn *sql.DB, ownerID int64, id string) (*CalendarEntry, error) {
	return scanCalendarEntry(conn.QueryRow(
		"SELECT "+calendarEntryColumns+" FROM calendar_entries WHERE owner_id = ? AND id = ?",
		ownerID, id,
	))
}

// CalendarEntryOwners lists who has an entry of this id. Ids are random, so
// it is one owner in practice; the caller still checks access for each.
func CalendarEntryOwners(conn *sql.DB, id string) ([]int64, error) {
	rows, err := conn.Query("SELECT owner_id FROM calendar_entries WHERE id = ? ORDER BY owner_id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	owners := []int64{}
	for rows.Next() {
		var owner int64
		if err := rows.Scan(&owner); err != nil {
			return nil, err
		}
		owners = append(owners, owner)
	}

	return owners, rows.Err()
}

func SaveCalendarEntry(conn *sql.DB, ownerID int64, e CalendarEntry) error {
	_, err := conn.Exec(`
		INSERT INTO calendar_entries (owner_id, id, title, start_at, end_at, room, description, mark)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (owner_id, id) DO UPDATE SET
			title = excluded.title,
			start_at = excluded.start_at,
			end_at = excluded.end_at,
			room = excluded.room,
			description = excluded.description,
			mark = excluded.mark,
			updated_at = datetime('now')`,
		ownerID, e.ID, e.Title, e.Start, e.End, e.Room, e.Description, e.Mark,
	)
	return err
}

func DeleteCalendarEntry(conn *sql.DB, ownerID int64, id string) error {
	result, err := conn.Exec("DELETE FROM calendar_entries WHERE owner_id = ? AND id = ?", ownerID, id)
	if err != nil {
		return err
	}

	return affectedOne(result)
}

func DeleteOrphanCalendarEntries(conn *sql.DB) error {
	_, err := conn.Exec(`
		DELETE FROM calendar_entries WHERE NOT EXISTS (
			SELECT 1 FROM calendar_entry_categories l
			WHERE l.entry_owner = calendar_entries.owner_id AND l.entry_id = calendar_entries.id
		)`)
	return err
}

func SetCalendarEntryMark(conn *sql.DB, ownerID int64, id, mark string) error {
	result, err := conn.Exec(
		"UPDATE calendar_entries SET mark = ?, updated_at = datetime('now') WHERE owner_id = ? AND id = ?",
		mark, ownerID, id,
	)
	if err != nil {
		return err
	}

	return affectedOne(result)
}

// SetViewerEntryMark keeps the mark of someone who sees an entry through a
// shared category; nil goes back to the default.
func SetViewerEntryMark(conn *sql.DB, userID, entryOwner int64, id string, mark *string) error {
	if mark == nil {
		_, err := conn.Exec(
			"DELETE FROM calendar_entry_marks WHERE user_id = ? AND entry_owner = ? AND entry_id = ?",
			userID, entryOwner, id,
		)
		return err
	}

	_, err := conn.Exec(`
		INSERT INTO calendar_entry_marks (user_id, entry_owner, entry_id, mark) VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id, entry_owner, entry_id) DO UPDATE SET mark = excluded.mark`,
		userID, entryOwner, id, *mark,
	)
	return err
}

func CalendarEntryLinks(conn *sql.DB, entryOwner int64, id string) ([]CategoryRef, error) {
	rows, err := conn.Query(
		`SELECT category_owner, category_id FROM calendar_entry_categories
			WHERE entry_owner = ? AND entry_id = ? ORDER BY category_owner, category_id`,
		entryOwner, id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	refs := []CategoryRef{}
	for rows.Next() {
		var ref CategoryRef
		if err := rows.Scan(&ref.Owner, &ref.ID); err != nil {
			return nil, err
		}
		refs = append(refs, ref)
	}

	return refs, rows.Err()
}

// ReplaceCalendarEntryLinks sets the categories of an entry in one go.
func ReplaceCalendarEntryLinks(conn *sql.DB, entryOwner int64, id string, refs []CategoryRef) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(
		"DELETE FROM calendar_entry_categories WHERE entry_owner = ? AND entry_id = ?",
		entryOwner, id,
	); err != nil {
		return err
	}

	for _, ref := range refs {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO calendar_entry_categories (entry_owner, entry_id, category_owner, category_id)
				VALUES (?, ?, ?, ?)`,
			entryOwner, id, ref.Owner, ref.ID,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// VisibleCalendarEntries are the entries in any category the user owns or
// that was shared with them, each with only the categories they can see.
func VisibleCalendarEntries(conn *sql.DB, userID int64, from, to string) ([]VisibleEntry, error) {
	rows, err := conn.Query(`
		SELECT e.owner_id, e.id, e.title, e.start_at, e.end_at, e.room, e.description, e.mark,
			l.category_owner, l.category_id,
			CASE WHEN l.category_owner = ? THEN 1 ELSE s.can_edit END,
			m.mark, u.name
		FROM calendar_entries e
		JOIN calendar_entry_categories l ON l.entry_owner = e.owner_id AND l.entry_id = e.id
		LEFT JOIN calendar_shares s
			ON s.owner_id = l.category_owner AND s.category_id = l.category_id AND s.user_id = ?
		LEFT JOIN calendar_entry_marks m
			ON m.user_id = ? AND m.entry_owner = e.owner_id AND m.entry_id = e.id
		JOIN users u ON u.id = e.owner_id
		WHERE e.start_at < ? AND e.end_at > ? AND (l.category_owner = ? OR s.user_id IS NOT NULL)
		ORDER BY e.start_at, e.end_at, e.title, e.owner_id, e.id, l.category_owner, l.category_id`,
		userID, userID, userID, to, from, userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []VisibleEntry{}
	for rows.Next() {
		var e VisibleEntry
		var link EntryLink
		if err := rows.Scan(&e.OwnerID, &e.ID, &e.Title, &e.Start, &e.End, &e.Room, &e.Description, &e.Mark,
			&link.Ref.Owner, &link.Ref.ID, &link.CanEdit, &e.ViewerMark, &e.OwnerName); err != nil {
			return nil, err
		}

		last := len(entries) - 1
		if last >= 0 && entries[last].OwnerID == e.OwnerID && entries[last].ID == e.ID {
			entries[last].Links = append(entries[last].Links, link)
			continue
		}

		e.Links = []EntryLink{link}
		entries = append(entries, e)
	}

	return entries, rows.Err()
}

// SharedCalendarCategories are the categories other users share with userID.
func SharedCalendarCategories(conn *sql.DB, userID int64) ([]SharedCategory, error) {
	rows, err := conn.Query(`
		SELECT c.id, c.name, c.color, c.source, s.hidden, c.position, c.owner_id, u.name, s.can_edit
		FROM calendar_shares s
		JOIN calendar_categories c ON c.owner_id = s.owner_id AND c.id = s.category_id
		JOIN users u ON u.id = s.owner_id
		WHERE s.user_id = ?
		ORDER BY u.name, c.position, c.name`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []SharedCategory{}
	for rows.Next() {
		var c SharedCategory
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.Source, &c.Hidden, &c.Position,
			&c.OwnerID, &c.OwnerName, &c.CanEdit); err != nil {
			return nil, err
		}
		list = append(list, c)
	}

	return list, rows.Err()
}

func CalendarShares(conn *sql.DB, ownerID int64, categoryID string) ([]CalendarShare, error) {
	rows, err := conn.Query(`
		SELECT s.user_id, u.name, s.can_edit FROM calendar_shares s
		JOIN users u ON u.id = s.user_id
		WHERE s.owner_id = ? AND s.category_id = ?
		ORDER BY u.name`,
		ownerID, categoryID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []CalendarShare{}
	for rows.Next() {
		var share CalendarShare
		if err := rows.Scan(&share.UserID, &share.UserName, &share.CanEdit); err != nil {
			return nil, err
		}
		list = append(list, share)
	}

	return list, rows.Err()
}

// CalendarShareFor answers whether userID may see the category and whether
// they may change what is in it.
func CalendarShareFor(conn *sql.DB, ownerID int64, categoryID string, userID int64) (*CalendarShare, error) {
	share := CalendarShare{UserID: userID}

	err := conn.QueryRow(
		"SELECT can_edit FROM calendar_shares WHERE owner_id = ? AND category_id = ? AND user_id = ?",
		ownerID, categoryID, userID,
	).Scan(&share.CanEdit)
	if err != nil {
		return nil, err
	}

	return &share, nil
}

func SetCalendarShare(conn *sql.DB, ownerID int64, categoryID string, userID int64, canEdit bool) error {
	_, err := conn.Exec(`
		INSERT INTO calendar_shares (owner_id, category_id, user_id, can_edit) VALUES (?, ?, ?, ?)
		ON CONFLICT (owner_id, category_id, user_id) DO UPDATE SET can_edit = excluded.can_edit`,
		ownerID, categoryID, userID, canEdit,
	)
	return err
}

func DeleteCalendarShare(conn *sql.DB, ownerID int64, categoryID string, userID int64) error {
	result, err := conn.Exec(
		"DELETE FROM calendar_shares WHERE owner_id = ? AND category_id = ? AND user_id = ?",
		ownerID, categoryID, userID,
	)
	if err != nil {
		return err
	}

	return affectedOne(result)
}

func SetCalendarShareHidden(conn *sql.DB, ownerID int64, categoryID string, userID int64, hidden bool) error {
	result, err := conn.Exec(
		"UPDATE calendar_shares SET hidden = ? WHERE owner_id = ? AND category_id = ? AND user_id = ?",
		hidden, ownerID, categoryID, userID,
	)
	if err != nil {
		return err
	}

	return affectedOne(result)
}

func CalendarEventExists(conn *sql.DB, ownerID int64, id string) (bool, error) {
	var exists bool
	err := conn.QueryRow(
		"SELECT EXISTS (SELECT 1 FROM calendar_events WHERE owner_id = ? AND id = ?)",
		ownerID, id,
	).Scan(&exists)
	return exists, err
}

func SetCalendarMark(conn *sql.DB, ownerID int64, eventID string, mark *string) error {
	if mark == nil {
		_, err := conn.Exec("DELETE FROM calendar_marks WHERE owner_id = ? AND event_id = ?", ownerID, eventID)
		return err
	}

	_, err := conn.Exec(`
		INSERT INTO calendar_marks (owner_id, event_id, mark) VALUES (?, ?, ?)
		ON CONFLICT (owner_id, event_id) DO UPDATE SET mark = excluded.mark`,
		ownerID, eventID, *mark,
	)
	return err
}

// MigrateCalendarEntries moves an entry's single category_id into the link
// table, once. It rebuilds calendar_entries without the column because
// SQLite cannot drop a column that a foreign key uses. Everything runs in one
// transaction: either every entry keeps its category or nothing changed.
func MigrateCalendarEntries(conn *sql.DB) error {
	var legacy bool
	if err := conn.QueryRow(
		"SELECT EXISTS (SELECT 1 FROM pragma_table_info('calendar_entries') WHERE name = 'category_id')",
	).Scan(&legacy); err != nil || !legacy {
		return err
	}

	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	steps := []string{
		`CREATE TEMP TABLE calendar_entry_moves AS
			SELECT owner_id, id, category_id FROM calendar_entries`,
		`CREATE TABLE calendar_entries_next (
			owner_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			id          TEXT    NOT NULL,
			title       TEXT    NOT NULL,
			start_at    TEXT    NOT NULL,
			end_at      TEXT    NOT NULL,
			room        TEXT    NOT NULL,
			description TEXT    NOT NULL,
			mark        TEXT    NOT NULL CHECK (mark IN ('normal', 'important', 'hidden')),
			updated_at  TEXT    NOT NULL DEFAULT (datetime('now')),
			PRIMARY KEY (owner_id, id)
		)`,
		`INSERT INTO calendar_entries_next
			(owner_id, id, title, start_at, end_at, room, description, mark, updated_at)
			SELECT owner_id, id, title, start_at, end_at, room, description, mark, updated_at
			FROM calendar_entries`,
		// the link table is still empty here, so dropping its parent takes nothing with it
		`DELETE FROM calendar_entry_categories`,
		`DROP TABLE calendar_entries`,
		`ALTER TABLE calendar_entries_next RENAME TO calendar_entries`,
		`CREATE INDEX IF NOT EXISTS idx_calendar_entries_range ON calendar_entries(owner_id, start_at)`,
		`INSERT OR IGNORE INTO calendar_entry_categories (entry_owner, entry_id, category_owner, category_id)
			SELECT owner_id, id, owner_id, category_id FROM calendar_entry_moves`,
		`DROP TABLE calendar_entry_moves`,
	}

	for _, step := range steps {
		if _, err := tx.Exec(step); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func scanCalendarEntry(row rowScanner) (*CalendarEntry, error) {
	var e CalendarEntry
	err := row.Scan(&e.OwnerID, &e.ID, &e.Title, &e.Start, &e.End, &e.Room, &e.Description, &e.Mark)
	if err != nil {
		return nil, err
	}

	return &e, nil
}

func affectedOne(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}

	return nil
}
