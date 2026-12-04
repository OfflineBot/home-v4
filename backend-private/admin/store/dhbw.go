// Package store reads what the admin overview shows about a user. The two
// tables here belong to the dhbw backend, which writes them; both backends
// share one database file, so the overview reads them directly instead of
// asking that backend over the network. A server running without it finds no
// tables and reports nothing connected.
package store

import "database/sql"

type DHBW struct {
	Name   bool
	Dualis bool
	Mail   bool
	Moodle bool
	Guard  *Guard
}

type Guard struct {
	Failures      int     `json:"failures"`
	MaxFailures   int     `json:"max_failures"`
	Locked        bool    `json:"locked"`
	NextAttemptAt *string `json:"next_attempt_at"`
	LastFailureAt *string `json:"last_failure_at"`
}

const maxDualisFailures = 3

func DHBWByUser(conn *sql.DB, userID int64) (*DHBW, error) {
	out := &DHBW{Guard: &Guard{MaxFailures: maxDualisFailures}}

	has, err := tables(conn)
	if err != nil {
		return nil, err
	}

	if has["user_dhbw_account"] {
		var name, dualis, mail, moodle *string
		err := conn.QueryRow(
			"SELECT name, dualis, mail, moodle FROM user_dhbw_account WHERE user_id = ?",
			userID,
		).Scan(&name, &dualis, &mail, &moodle)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		out.Name = name != nil
		out.Dualis = dualis != nil
		out.Mail = mail != nil
		out.Moodle = moodle != nil
	}

	if has["dualis_guard"] {
		err := conn.QueryRow(
			"SELECT failures, locked, next_attempt_at, last_failure_at FROM dualis_guard WHERE user_id = ?",
			userID,
		).Scan(&out.Guard.Failures, &out.Guard.Locked, &out.Guard.NextAttemptAt, &out.Guard.LastFailureAt)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
	}

	return out, nil
}

func tables(conn *sql.DB) (map[string]bool, error) {
	rows, err := conn.Query(
		`SELECT name FROM sqlite_master
		 WHERE type = 'table' AND name IN ('user_dhbw_account', 'dualis_guard')`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		found[name] = true
	}

	return found, rows.Err()
}

// ResetDualisGuard frees an account the dhbw backend locked out after failed
// sign ins. The row is written again on the next failure.
func ResetDualisGuard(conn *sql.DB, userID int64) error {
	has, err := tables(conn)
	if err != nil || !has["dualis_guard"] {
		return err
	}

	_, err = conn.Exec("DELETE FROM dualis_guard WHERE user_id = ?", userID)
	return err
}
