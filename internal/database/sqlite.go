package database

import (
	"database/sql"

	_ "modernc.org/sqlite"
)

var globalDB *sql.DB

func Open(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err = db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		db.Close()
		return nil, err
	}
	if err = Migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	globalDB = db
	return db, nil
}

func DB() *sql.DB {
	return globalDB
}

func Close() error {
	if globalDB != nil {
		err := globalDB.Close()
		globalDB = nil
		return err
	}
	return nil
}
