package domainpage

import "database/sql"

func execAll(tx *sql.Tx, query string, rows [][]any) error {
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
