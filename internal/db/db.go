package db

import (
	"database/sql"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

type Issue struct {
	ID          int
	Title       string
	Description string
	Status      string
	CreatedAt   time.Time
}

func Init(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	createTable := `
	CREATE TABLE IF NOT EXISTS issues (
		id INTEGER PRIMARY KEY,
		title TEXT,
		description TEXT,
		status TEXT,
		created_at TIMESTAMP
	);`
	_, err = db.Exec(createTable)
	return db, err
}

func InsertIssue(db *sql.DB, id int, title, desc string) error {
	_, err := db.Exec(`INSERT INTO issues (id, title, description, status, created_at) VALUES (?, ?, ?, 'pending', ?)`,
		id, title, desc, time.Now())
	return err
}

func ListPending(db *sql.DB) ([]Issue, error) {
	rows, err := db.Query(`SELECT id, title FROM issues WHERE status = 'pending'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var issues []Issue
	for rows.Next() {
		var i Issue
		rows.Scan(&i.ID, &i.Title)
		issues = append(issues, i)
	}
	return issues, nil
}

func GetIssue(db *sql.DB, id int) (Issue, error) {
	var i Issue
	row := db.QueryRow(`SELECT id, title, description FROM issues WHERE id = ?`, id)
	err := row.Scan(&i.ID, &i.Title, &i.Description)
	return i, err
}

func MarkDone(db *sql.DB, id int) error {
	_, err := db.Exec(`UPDATE issues SET status = 'done' WHERE id = ?`, id)
	return err
}
