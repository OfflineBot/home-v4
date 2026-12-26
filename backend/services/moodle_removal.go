package services

import (
	"home-v4/backend/services/db"
	"home-v4/backend/services/storage"
)

// Moodle used to be part of home-v4. removeMoodle deletes what it left behind
// on installs that had it; on any other start it changes nothing.
func removeMoodle() error {
	tx, err := db.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, query := range []string{
		"DROP TABLE IF EXISTS moodle_grades",
		"DROP TABLE IF EXISTS moodle_assets",
		"DROP TABLE IF EXISTS moodle_files",
		"DROP TABLE IF EXISTS moodle_modules",
		"DROP TABLE IF EXISTS moodle_sections",
		"DROP TABLE IF EXISTS moodle_placements",
		"DROP TABLE IF EXISTS moodle_courses",
		"DELETE FROM sync_state WHERE job = 'moodle'",
		"DELETE FROM sync_settings WHERE job = 'moodle'",
		"DELETE FROM user_features WHERE feature = 'moodle'",
	} {
		if _, err := tx.Exec(query); err != nil {
			return err
		}
	}

	// the column held the sealed Moodle password
	var hasPassword bool
	if err := tx.QueryRow(
		"SELECT EXISTS (SELECT 1 FROM pragma_table_info('user_dhbw_account') WHERE name = 'moodle')",
	).Scan(&hasPassword); err != nil {
		return err
	}
	if hasPassword {
		if _, err := tx.Exec("ALTER TABLE user_dhbw_account DROP COLUMN moodle"); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	return storage.RemoveArea("moodle")
}
