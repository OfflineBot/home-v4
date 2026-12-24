package services

import (
	"fmt"
	"home-v4/backend/services/access"
	"home-v4/backend/services/auth"
	"home-v4/backend/services/connections"
	"home-v4/backend/services/db"
	"home-v4/backend/services/domain_page/automation"
	"home-v4/backend/services/domain_page/calendar"
	"home-v4/backend/services/domain_page/grades"
	"home-v4/backend/services/domain_page/lights"
	"home-v4/backend/services/domain_page/links"
	"home-v4/backend/services/domain_page/machine"
	"home-v4/backend/services/domain_page/mail"
	"home-v4/backend/services/domain_page/moodle"
	"home-v4/backend/services/domain_page/notify"
	"home-v4/backend/services/domain_page/releases"
	"home-v4/backend/services/storage"
	"home-v4/backend/services/syncer"
	"time"
)

// / the entry point for all server startup tasks
func Setup() error {
	db.AddSchema("machine/schema.sql", machine.Schema)
	db.AddSchema("grades/schema.sql", grades.Schema)
	db.AddSchema("moodle/schema.sql", moodle.Schema)
	db.AddSchema("mail/schema.sql", mail.Schema)
	db.AddSchema("calendar/schema.sql", calendar.Schema)
	db.AddSchema("syncer/schema.sql", syncer.Schema)
	db.AddSchema("automation/schema.sql", automation.Schema)
	db.AddSchema("lights/schema.sql", lights.Schema)
	db.AddSchema("notify/schema.sql", notify.Schema)
	db.AddSchema("releases/schema.sql", releases.Schema)
	db.AddSchema("links/schema.sql", links.Schema)
	db.AddSchema("access/schema.sql", access.Schema)

	if err := db.Setup(); err != nil {
		return fmt.Errorf("database setup: %w", err)
	}

	if err := access.Seed(); err != nil {
		return fmt.Errorf("access setup: %w", err)
	}

	if err := calendar.Migrate(); err != nil {
		return fmt.Errorf("calendar migration: %w", err)
	}

	if err := storage.Setup(); err != nil {
		return fmt.Errorf("storage setup: %w", err)
	}

	if err := auth.Setup(); err != nil {
		return fmt.Errorf("auth setup: %w", err)
	}

	if err := connections.Setup(); err != nil {
		return fmt.Errorf("connections setup: %w", err)
	}

	if err := automation.Setup(); err != nil {
		return fmt.Errorf("automation setup: %w", err)
	}
	auth.OnDelete(automation.RemoveUser)

	registerSyncJobs()
	syncer.Start()

	return nil
}

func registerSyncJobs() {
	jobs := []struct {
		module   connections.Module
		interval time.Duration
		run      func(int64) error
		ready    func(int64) error
	}{
		{connections.Dualis, time.Hour, grades.Sync, connections.DualisReady},
		{connections.Mail, 15 * time.Minute, mail.Sync, nil},
		{connections.Moodle, 2 * time.Hour, moodle.Sync, nil},
	}

	for _, job := range jobs {
		syncer.Register(syncer.Job{
			Name:     string(job.module),
			Interval: job.interval,
			Users:    func() ([]int64, error) { return connections.UsersWith(job.module) },
			Run:      job.run,
			Ready:    job.ready,
			Classify: connections.ErrorCode,
		})
	}

	syncer.Register(syncer.Job{
		Name:     calendar.Timetable,
		Interval: time.Hour,
		Users:    calendar.Users,
		Run:      calendar.Sync,
		Classify: calendar.ErrorCode,
	})
}
