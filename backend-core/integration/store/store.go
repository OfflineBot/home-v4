package store

import (
	"database/sql"
	"errors"
)

type HomeAccess struct {
	UserID       int64
	CredentialID string
	TokenHash    string
}

func HomeAccessByUser(conn *sql.DB, userID int64) (*HomeAccess, error) {
	var access HomeAccess

	err := conn.QueryRow(
		"SELECT user_id, credential_id, token_hash FROM automation_home_access WHERE user_id = ?",
		userID,
	).Scan(&access.UserID, &access.CredentialID, &access.TokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &access, nil
}

func SaveHomeAccess(conn *sql.DB, access HomeAccess, at string) error {
	_, err := conn.Exec(`
		INSERT INTO automation_home_access (user_id, credential_id, token_hash, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET
			credential_id = excluded.credential_id,
			token_hash = excluded.token_hash,
			created_at = excluded.created_at`,
		access.UserID, access.CredentialID, access.TokenHash, at,
	)
	return err
}

func HomeUser(conn *sql.DB, tokenHash string) (int64, error) {
	var userID int64

	err := conn.QueryRow(`
		SELECT a.user_id FROM automation_home_access a
		JOIN users u ON u.id = a.user_id
		WHERE a.token_hash = ? AND u.approved_at IS NOT NULL`,
		tokenHash,
	).Scan(&userID)

	return userID, err
}

func HomeCredentialIDs(conn *sql.DB) ([]string, error) {
	rows, err := conn.Query("SELECT credential_id FROM automation_home_access")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}

	return ids, rows.Err()
}
