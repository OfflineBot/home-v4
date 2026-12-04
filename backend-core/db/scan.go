package db

import "database/sql"

// Row is what both a *sql.Row and a *sql.Rows answer to, so one scan function
// serves a single lookup and a listing alike.
type Row interface {
	Scan(dest ...any) error
}

// AffectedOne turns an update that hit nothing into the error a caller can
// tell apart from a database failure.
func AffectedOne(result sql.Result) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// ExecAll runs one prepared statement over many rows, which is how a sync
// writes a whole listing back.
func ExecAll(tx *sql.Tx, query string, rows [][]any) error {
	stmt, err := tx.Prepare(query)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, row := range rows {
		if _, err := stmt.Exec(row...); err != nil {
			return err
		}
	}

	return nil
}
