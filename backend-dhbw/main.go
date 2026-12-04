// Command dhbw serves what belongs to the university: Moodle, the grades from
// Dualis, the student mailbox and the timetable feed the calendar reads. It
// holds the dhbw.app credentials, and nothing else does.
package main

import (
	"time"

	"home-v4/core/calendar"
	"home-v4/core/integration"
	"home-v4/core/module"
	"home-v4/core/server"
	"home-v4/core/settings"
	"home-v4/core/syncer"
	"home-v4/dhbw/connections"
	"home-v4/dhbw/grades"
	"home-v4/dhbw/mail"
	"home-v4/dhbw/moodle"
	"home-v4/dhbw/sync"
	"home-v4/dhbw/timetable"
)

func main() {
	server.Run("dhbw", []module.Module{
		{Name: "integration", Schema: integration.Schema},
		{Name: "settings", Schema: settings.Schema},
		{Name: "calendar", Schema: calendar.Schema},
		{
			Name:   "connections",
			Path:   "connections",
			Schema: connections.Schema,
			Setup:  connections.Setup,
			Routes: connections.Router,
		},
		{Name: "sync", Path: "sync", Schema: syncer.Schema, Routes: sync.Router},
		{
			Name:        "grades",
			Path:        "grades",
			Schema:      grades.Schema,
			Routes:      grades.Router,
			Integration: grades.Integration,
			Jobs: []syncer.Job{{
				Name:     string(connections.Dualis),
				Interval: time.Hour,
				Users:    func() ([]int64, error) { return connections.UsersWith(connections.Dualis) },
				Run:      grades.Sync,
				Ready:    connections.DualisReady,
				Classify: connections.ErrorCode,
			}},
		},
		{
			Name:        "mail",
			Path:        "mail",
			Schema:      mail.Schema,
			Routes:      mail.Router,
			Integration: mail.Integration,
			Jobs: []syncer.Job{{
				Name:     string(connections.Mail),
				Interval: 15 * time.Minute,
				Users:    func() ([]int64, error) { return connections.UsersWith(connections.Mail) },
				Run:      mail.Sync,
				Classify: connections.ErrorCode,
			}},
		},
		{
			Name:   "moodle",
			Path:   "moodle",
			Schema: moodle.Schema,
			Routes: moodle.Router,
			Jobs: []syncer.Job{{
				Name:     string(connections.Moodle),
				Interval: 2 * time.Hour,
				Users:    func() ([]int64, error) { return connections.UsersWith(connections.Moodle) },
				Run:      moodle.Sync,
				Classify: connections.ErrorCode,
			}},
		},
		{
			Name:   "timetable",
			Path:   "calendar/timetable",
			Setup:  timetable.Setup,
			Routes: timetable.Router,
			Jobs: []syncer.Job{{
				Name:     timetable.Source,
				Interval: time.Hour,
				Users:    timetable.Users,
				Run:      timetable.Sync,
				Classify: timetable.ErrorCode,
			}},
		},
	})
}
