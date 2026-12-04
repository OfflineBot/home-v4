package calendar

import (
	_ "embed"
	"errors"
	"strings"
	"time"

	"home-v4/core/clock"
	store "home-v4/core/calendar/store"
)

//go:embed schema.sql
var Schema string

type Event = store.CalendarEvent

const (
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
