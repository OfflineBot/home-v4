package calendar

import (
	_ "embed"
	"errors"
	"strings"
	"time"

	store "home-v4/core/calendar/store"
	"home-v4/core/clock"
)

//go:embed schema.sql
var Schema string

type Event = store.CalendarEvent

const (
	// KindExam is the one event kind the calendar itself reacts to: a feed
	// that writes it gets the entry marked important without the user asking.
	KindExam = "Prüfung"

	maxRangeDays = 400
	dateLayout   = "2006-01-02"
)

var ErrInvalidRange = errors.New("invalid calendar range")

func ParseRange(fromRaw, toRaw string) (time.Time, time.Time, error) {
	from, err := parseBound(fromRaw, false)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	to, err := parseBound(toRaw, true)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	if !to.After(from) || to.Sub(from) > maxRangeDays*24*time.Hour {
		return time.Time{}, time.Time{}, ErrInvalidRange
	}

	return from, to, nil
}

func parseBound(raw string, end bool) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, ErrInvalidRange
	}

	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}

	day, err := time.ParseInLocation(dateLayout, raw, clock.Location())
	if err != nil {
		return time.Time{}, ErrInvalidRange
	}
	if end {
		day = day.AddDate(0, 0, 1)
	}

	return day, nil
}

func stamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}
