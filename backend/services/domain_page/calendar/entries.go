package calendar

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"home-v4/backend/services/db"
	store "home-v4/backend/store/domain_page"
	"home-v4/libs/timetable"
)

// Category is a category as one user sees it. A shared one carries the key
// "s:<owner>:<id>" as its id, since category ids are only unique per owner.
type Category struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Source   string  `json:"source,omitempty"`
	Hidden   bool    `json:"hidden"`
	Owned    bool    `json:"owned"`
	CanEdit  bool    `json:"can_edit"`
	SharedBy string  `json:"shared_by,omitempty"`
	Shares   []Share `json:"shares,omitempty"`
}

type Share = store.CalendarShare

type Item struct {
	ID          string   `json:"id"`
	Source      string   `json:"source"`
	CategoryID  string   `json:"category_id"`
	CategoryIDs []string `json:"category_ids"`
	CanEdit     bool     `json:"can_edit"`
	SharedBy    string   `json:"shared_by,omitempty"`
	Title       string   `json:"title"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Room        string   `json:"room"`
	Description string   `json:"description"`
	Mark        string   `json:"mark"`
	Teacher     string   `json:"teacher,omitempty"`
	Type        string   `json:"type,omitempty"`
	Topic       string   `json:"topic,omitempty"`
	Info        string   `json:"info,omitempty"`
	IsOnline    bool     `json:"is_online"`
	IsCancelled bool     `json:"is_cancelled"`
}

type EventInput struct {
	ID          string   `json:"id"`
	CategoryID  string   `json:"category_id"`
	CategoryIDs []string `json:"category_ids"`
	Title       string   `json:"title"`
	Start       string   `json:"start"`
	End         string   `json:"end"`
	Room        string   `json:"room"`
	Description string   `json:"description"`
	Mark        string   `json:"mark"`
	// "weekly" writes the event once a week for RepeatWeeks weeks; the
	// occurrences are plain entries that share title, weekday and time
	Repeat      string `json:"repeat"`
	RepeatWeeks int    `json:"repeat_weeks"`
}

type CategoryInput struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color"`
	Hidden bool   `json:"hidden"`
}

type Filter struct {
	Categories  []string
	Marks       []string
	Sources     []string
	VisibleOnly bool
}

const (
	SourceCustom  = "custom"
	MarkNormal    = "normal"
	MarkImportant = "important"
	MarkHidden    = "hidden"
	RepeatNever   = ""
	RepeatWeekly  = "weekly"

	minRepeatWeeks = 2
	maxRepeatWeeks = 52
	seriesAhead    = 400
	seriesBack     = 30

	timetableCategoryID = "timetable"
	timetableName       = "Uni"
	timetableColor      = "blue"
	localLayout         = "2006-01-02T15:04"
	maxTitle            = 300
	maxName             = 100
	maxText             = 10000
	idBytes             = 16
)

var (
	Marks   = []string{MarkNormal, MarkImportant, MarkHidden}
	Sources = []string{SourceCustom, Timetable}
)

var colorPattern = regexp.MustCompile(`^[a-z0-9#-]{1,32}$`)

var (
	ErrNotFound        = errors.New("calendar item not found")
	ErrInvalidEvent    = errors.New("invalid calendar event")
	ErrInvalidCategory = errors.New("invalid calendar category")
	ErrInvalidMark     = errors.New("invalid calendar mark")
	ErrInvalidFilter   = errors.New("invalid calendar filter")
	ErrProtected       = errors.New("calendar item is managed by a sync")
	ErrInvalidRepeat   = errors.New("invalid repeat")
	ErrForbidden       = errors.New("not allowed")
	ErrUnknownUser     = errors.New("unknown user")
)

func Events(userID int64, from, to time.Time, filter Filter) ([]Item, error) {
	categories, err := Categories(userID)
	if err != nil {
		return nil, err
	}

	visible := map[string]bool{}
	for _, c := range categories {
		visible[c.ID] = !c.Hidden
	}

	synced, err := store.CalendarEvents(db.DB, userID, stamp(from), stamp(to))
	if err != nil {
		return nil, err
	}

	entries, err := store.VisibleCalendarEntries(db.DB, userID, stamp(from), stamp(to))
	if err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(synced)+len(entries))
	for _, e := range synced {
		item := fromSynced(e)
		item.CanEdit = false
		items = append(items, item)
	}
	for _, e := range entries {
		items = append(items, fromEntry(userID, e))
	}

	items = slices.DeleteFunc(items, func(item Item) bool {
		return !filter.allows(item, visible)
	})
	slices.SortStableFunc(items, func(a, b Item) int {
		return strings.Compare(a.Start+a.End+a.Title, b.Start+b.End+b.Title)
	})

	return items, nil
}

// requestedRefs resolves the categories an event should be in; all of them
// must be ones the user may put things into.
func requestedRefs(userID int64, in EventInput) ([]store.CategoryRef, error) {
	keys := in.CategoryIDs
	if len(keys) == 0 && in.CategoryID != "" {
		keys = []string{in.CategoryID}
	}
	if len(keys) == 0 {
		return nil, ErrInvalidCategory
	}

	refs := make([]store.CategoryRef, 0, len(keys))
	for _, key := range keys {
		ref, ok := parseCategoryKey(userID, key)
		if !ok {
			return nil, ErrInvalidCategory
		}

		_, editable, err := access(userID, ref)
		if err != nil {
			return nil, err
		}
		if !editable {
			return nil, ErrInvalidCategory
		}
		if !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}

	return refs, nil
}

// located is an entry found by id together with what this user may do with
// it: see it, change it, and which of its categories they may touch.
type located struct {
	entry    store.CalendarEntry
	links    []store.CategoryRef
	editable map[store.CategoryRef]bool
	canEdit  bool
}

func locate(userID int64, id string) (*located, error) {
	owners, err := store.CalendarEntryOwners(db.DB, id)
	if err != nil {
		return nil, err
	}

	for _, owner := range owners {
		entry, err := store.CalendarEntryByID(db.DB, owner, id)
		if err != nil {
			return nil, err
		}
		links, err := store.CalendarEntryLinks(db.DB, owner, id)
		if err != nil {
			return nil, err
		}

		found := &located{entry: *entry, links: links, editable: map[store.CategoryRef]bool{}}
		seen := owner == userID
		found.canEdit = seen

		for _, ref := range links {
			visible, editable, err := access(userID, ref)
			if err != nil {
				return nil, err
			}
			seen = seen || visible
			found.editable[ref] = editable
			found.canEdit = found.canEdit || editable
		}

		if seen {
			return found, nil
		}
	}

	if synced, err := store.CalendarEventExists(db.DB, userID, id); err != nil {
		return nil, err
	} else if synced {
		return nil, ErrProtected
	}

	return nil, ErrNotFound
}

func SaveEvent(userID int64, in EventInput) (*Item, error) {
	entry, err := validEntry(in)
	if err != nil {
		return nil, err
	}

	requested, err := requestedRefs(userID, in)
	if err != nil {
		return nil, err
	}

	ownerID := userID
	links := requested

	if entry.ID == "" {
		entry.ID = newID()
	} else {
		found, err := locate(userID, entry.ID)
		if err != nil {
			return nil, err
		}
		if !found.canEdit {
			return nil, ErrForbidden
		}

		ownerID = found.entry.OwnerID

		// the mark on the row is the owner's; an editor keeps theirs apart
		if ownerID != userID {
			if err := store.SetViewerEntryMark(db.DB, userID, ownerID, entry.ID, &entry.Mark); err != nil {
				return nil, err
			}
			entry.Mark = found.entry.Mark
		}

		// categories this user cannot change stay as they are
		links = slices.Clone(requested)
		for _, ref := range found.links {
			if !found.editable[ref] && !slices.Contains(links, ref) {
				links = append(links, ref)
			}
		}
	}

	if err := store.SaveCalendarEntry(db.DB, ownerID, *entry); err != nil {
		return nil, err
	}
	if err := store.ReplaceCalendarEntryLinks(db.DB, ownerID, entry.ID, links); err != nil {
		return nil, err
	}

	if in.ID == "" && in.Repeat == RepeatWeekly {
		if err := repeatWeekly(userID, *entry, links, in.RepeatWeeks); err != nil {
			return nil, err
		}
	}

	return itemFor(userID, ownerID, entry.ID)
}

// itemFor reads an entry back the way userID sees it.
func itemFor(userID, ownerID int64, id string) (*Item, error) {
	entry, err := store.CalendarEntryByID(db.DB, ownerID, id)
	if err != nil {
		return nil, err
	}

	entries, err := store.VisibleCalendarEntries(db.DB, userID, entry.Start, entry.End)
	if err != nil {
		return nil, err
	}

	for _, e := range entries {
		if e.OwnerID == ownerID && e.ID == id {
			item := fromEntry(userID, e)
			return &item, nil
		}
	}

	return nil, ErrNotFound
}

// repeatWeekly writes the remaining occurrences as ordinary entries. They are
// not tied together by a column: sharing title, weekday and time is what makes
// them one series, which keeps every read path untouched.
func repeatWeekly(userID int64, first store.CalendarEntry, links []store.CategoryRef, weeks int) error {
	for week := 1; week < weeks; week++ {
		next := first
		next.ID = newID()
		next.Start = shiftWeeks(first.Start, week)
		next.End = shiftWeeks(first.End, week)
		if next.Start == "" || next.End == "" {
			return ErrInvalidEvent
		}

		if err := store.SaveCalendarEntry(db.DB, userID, next); err != nil {
			return err
		}
		if err := store.ReplaceCalendarEntryLinks(db.DB, userID, next.ID, links); err != nil {
			return err
		}
	}

	return nil
}

// AddDate keeps the wall clock, so an occurrence stays at 17:00 across a
// daylight saving change instead of sliding by an hour.
func shiftWeeks(stored string, weeks int) string {
	at, err := time.Parse(time.RFC3339, stored)
	if err != nil {
		return ""
	}

	loc := timetable.Location()
	return stamp(at.In(loc).AddDate(0, 0, weeks*daysPerWeek))
}

// DeleteEvent removes one occurrence, or every later one of its series. The
// owner deletes the entry; anyone else only takes it out of the categories
// they may edit, and it is gone once it is in none.
func DeleteEvent(userID int64, id string, series bool) error {
	found, err := locate(userID, id)
	if err != nil {
		return err
	}
	if !found.canEdit {
		return ErrForbidden
	}

	targets := []store.CalendarEntry{found.entry}
	if series {
		from, err := time.Parse(time.RFC3339, found.entry.Start)
		if err != nil {
			return ErrInvalidEvent
		}

		later, err := store.CalendarEntries(db.DB, found.entry.OwnerID,
			stamp(from), stamp(from.AddDate(0, 0, seriesAhead)))
		if err != nil {
			return err
		}

		key := seriesKeyOf(found.entry)
		for _, other := range later {
			if other.ID != id && seriesKeyOf(other) == key {
				targets = append(targets, other)
			}
		}
	}

	for _, target := range targets {
		if err := removeFor(userID, target); err != nil {
			return err
		}
	}

	return nil
}

func removeFor(userID int64, entry store.CalendarEntry) error {
	if entry.OwnerID == userID {
		err := store.DeleteCalendarEntry(db.DB, userID, entry.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}

	links, err := store.CalendarEntryLinks(db.DB, entry.OwnerID, entry.ID)
	if err != nil {
		return err
	}

	kept := make([]store.CategoryRef, 0, len(links))
	for _, ref := range links {
		_, editable, err := access(userID, ref)
		if err != nil {
			return err
		}
		if !editable {
			kept = append(kept, ref)
		}
	}

	if len(kept) == len(links) {
		return nil
	}
	if len(kept) == 0 {
		return store.DeleteCalendarEntry(db.DB, entry.OwnerID, entry.ID)
	}

	return store.ReplaceCalendarEntryLinks(db.DB, entry.OwnerID, entry.ID, kept)
}

// SetMark is per user: the owner's mark is on the entry, everyone else's is
// kept apart, and a timetable event's in calendar_marks.
func SetMark(userID int64, id string, mark *string) error {
	if mark != nil && !slices.Contains(Marks, *mark) {
		return ErrInvalidMark
	}

	found, err := locate(userID, id)
	if errors.Is(err, ErrProtected) {
		return store.SetCalendarMark(db.DB, userID, id, mark)
	}
	if err != nil {
		return err
	}

	if found.entry.OwnerID != userID {
		return store.SetViewerEntryMark(db.DB, userID, found.entry.OwnerID, id, mark)
	}

	value := MarkNormal
	if mark != nil {
		value = *mark
	}
	return store.SetCalendarEntryMark(db.DB, userID, id, value)
}

// Migrate brings calendar entries from one category each to the link table.
func Migrate() error {
	return store.MigrateCalendarEntries(db.DB)
}

func ParseFilter(categories, marks, sources, visible string) (Filter, error) {
	filter := Filter{
		Categories:  splitList(categories),
		Marks:       splitList(marks),
		Sources:     splitList(sources),
		VisibleOnly: visible == "true" || visible == "1",
	}

	for _, mark := range filter.Marks {
		if !slices.Contains(Marks, mark) {
			return Filter{}, ErrInvalidFilter
		}
	}
	for _, source := range filter.Sources {
		if !slices.Contains(Sources, source) {
			return Filter{}, ErrInvalidFilter
		}
	}
	if visible != "" && visible != "true" && visible != "1" && visible != "false" && visible != "0" {
		return Filter{}, ErrInvalidFilter
	}

	return filter, nil
}

// allows keeps an item that sits in at least one category the filter lets
// through: a known one, shown if only shown ones count, and asked for.
func (f Filter) allows(item Item, visible map[string]bool) bool {
	inCategory := slices.ContainsFunc(item.CategoryIDs, func(id string) bool {
		shown, known := visible[id]
		return known && (!f.VisibleOnly || shown) &&
			(len(f.Categories) == 0 || slices.Contains(f.Categories, id))
	})

	switch {
	case !inCategory:
		return false
	case len(f.Marks) > 0 && !slices.Contains(f.Marks, item.Mark):
		return false
	case len(f.Sources) > 0 && !slices.Contains(f.Sources, item.Source):
		return false
	}

	return true
}

func validEntry(in EventInput) (*store.CalendarEntry, error) {
	if in.Repeat != RepeatNever && in.Repeat != RepeatWeekly {
		return nil, ErrInvalidRepeat
	}
	if in.Repeat == RepeatWeekly && (in.RepeatWeeks < minRepeatWeeks || in.RepeatWeeks > maxRepeatWeeks) {
		return nil, ErrInvalidRepeat
	}

	title := strings.TrimSpace(in.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitle ||
		utf8.RuneCountInString(in.Room) > maxTitle || utf8.RuneCountInString(in.Description) > maxText {
		return nil, ErrInvalidEvent
	}

	start, err := parseStamp(in.Start)
	if err != nil {
		return nil, ErrInvalidEvent
	}
	end, err := parseStamp(in.End)
	if err != nil || !end.After(start) {
		return nil, ErrInvalidEvent
	}

	mark := in.Mark
	if mark == "" {
		mark = MarkNormal
	}
	if !slices.Contains(Marks, mark) {
		return nil, ErrInvalidMark
	}

	return &store.CalendarEntry{
		ID:          in.ID,
		Title:       title,
		Start:       stamp(start),
		End:         stamp(end),
		Room:        strings.TrimSpace(in.Room),
		Description: in.Description,
		Mark:        mark,
	}, nil
}

func parseStamp(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}

	// n8n's date fields send seconds but no zone
	if t, err := time.ParseInLocation(time.DateOnly+"T"+time.TimeOnly, raw, timetable.Location()); err == nil {
		return t, nil
	}

	return time.ParseInLocation(localLayout, raw, timetable.Location())
}

func fromSynced(e store.CalendarEvent) Item {
	mark := MarkNormal
	if e.Kind == examKind {
		mark = MarkImportant
	}
	if e.Mark != nil {
		mark = *e.Mark
	}

	var description []string
	for _, part := range []string{e.Topic, e.Info} {
		if part != "" {
			description = append(description, part)
		}
	}

	return Item{
		ID:          e.ID,
		Source:      e.Source,
		CategoryID:  timetableCategoryID,
		CategoryIDs: []string{timetableCategoryID},
		Title:       e.Title,
		Start:       e.Start,
		End:         e.End,
		Room:        e.Room,
		Description: strings.Join(description, "\n"),
		Mark:        mark,
		Teacher:     e.Teacher,
		Type:        e.Kind,
		Topic:       e.Topic,
		Info:        e.Info,
		IsOnline:    e.IsOnline,
		IsCancelled: e.IsCancelled,
	}
}

func fromEntry(userID int64, e store.VisibleEntry) Item {
	item := Item{
		ID:          e.ID,
		Source:      SourceCustom,
		CategoryIDs: make([]string, 0, len(e.Links)),
		Title:       e.Title,
		Start:       e.Start,
		End:         e.End,
		Room:        e.Room,
		Description: e.Description,
		Mark:        viewerMark(userID, e),
		CanEdit:     e.OwnerID == userID,
	}

	for _, link := range e.Links {
		item.CategoryIDs = append(item.CategoryIDs, categoryKey(userID, link.Ref))
		item.CanEdit = item.CanEdit || link.CanEdit
	}
	if len(item.CategoryIDs) > 0 {
		item.CategoryID = item.CategoryIDs[0]
	}
	if e.OwnerID != userID {
		item.SharedBy = e.OwnerName
	}

	return item
}

// viewerMark is the owner's mark for the owner. Anyone else starts from
// normal, or important when the owner marked it so, and keeps their own after
// that: hiding an entry hides it for oneself only.
func viewerMark(userID int64, e store.VisibleEntry) string {
	if e.OwnerID == userID {
		return e.Mark
	}
	if e.ViewerMark != nil {
		return *e.ViewerMark
	}
	if e.Mark == MarkImportant {
		return MarkImportant
	}

	return MarkNormal
}

func splitList(raw string) []string {
	var list []string
	for _, part := range strings.Split(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			list = append(list, part)
		}
	}

	return list
}

func newID() string {
	raw := make([]byte, idBytes)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}
