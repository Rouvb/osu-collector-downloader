// Package dbutil ports the optional SQLite utilities from util/db_util.py.
// The downloader does not load this package or open a game database.
package dbutil

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func connect() (*sql.DB, error) {
	raw, err := os.ReadFile("settings.json")
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Path string `json:"osu_path"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if cfg.Path == "" {
		return nil, errors.New("set osu_path in settings.json to use the SQLite helpers")
	}
	return sql.Open("sqlite", filepath.Join(cfg.Path, "collection.db"))
}

func ExecuteQuery(query string, args ...any) error {
	db, err := connect()
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(query, args...)
	return err
}

// FetchQuery returns nil, nil if the query found no rows.
func FetchQuery(query string, args ...any) ([]any, error) {
	rows, err := fetch(true, query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[0], nil
}

func FetchAllQuery(query string, args ...any) ([][]any, error) {
	return fetch(false, query, args...)
}

func fetch(first bool, query string, args ...any) ([][]any, error) {
	db, err := connect()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([][]any, 0)
	targets := make([]any, len(cols))
	for rows.Next() {
		values := make([]any, len(cols))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		result = append(result, values)
		if first {
			break
		}
	}
	return result, rows.Err()
}
