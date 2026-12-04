// Package clock holds the one time zone the whole house runs in. It used to
// live in the dhbw.app client, which made every other module depend on it.
package clock

import (
	"time"
	_ "time/tzdata"
)

const zone = "Europe/Berlin"

var location = load()

func Location() *time.Location {
	return location
}

func load() *time.Location {
	value, err := time.LoadLocation(zone)
	if err != nil {
		return time.UTC
	}

	return value
}
