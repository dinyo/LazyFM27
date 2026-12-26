package main

// Shortlist persistence moved from localStorage JSON to app.sqlite.
func (a *App) LoadShortlist() ([]uint32, error) {
	db, err := a.stateDB()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT player_id FROM shortlist ORDER BY player_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []uint32{}
	for rows.Next() {
		var id uint32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (a *App) SaveShortlist(ids []uint32) error {
	db, err := a.stateDB()
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM shortlist`); err != nil {
		tx.Rollback()
		return err
	}
	stmt, err := tx.Prepare(`INSERT OR IGNORE INTO shortlist(player_id) VALUES(?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, err := stmt.Exec(id); err != nil {
			stmt.Close()
			tx.Rollback()
			return err
		}
	}
	stmt.Close()
	return tx.Commit()
}
