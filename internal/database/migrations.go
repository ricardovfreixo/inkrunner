package database

import (
	"database/sql"
	"strings"
)

var migrations = []string{
	`CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		created_at DATETIME NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS articles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		slug TEXT NOT NULL UNIQUE,
		title TEXT NOT NULL,
		description TEXT,
		status TEXT NOT NULL DEFAULT 'draft',
		created_at DATETIME NOT NULL,
		updated_at DATETIME NOT NULL,
		research_path TEXT
	)`,

	`CREATE TABLE IF NOT EXISTS platform_versions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		article_id INTEGER NOT NULL,
		platform TEXT NOT NULL,
		content TEXT,
		copied_at DATETIME,
		published_at DATETIME,
		external_url TEXT,
		FOREIGN KEY (article_id) REFERENCES articles(id) ON DELETE CASCADE,
		UNIQUE(article_id, platform)
	)`,

	`CREATE TABLE IF NOT EXISTS image_prompts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		article_id INTEGER NOT NULL,
		prompt TEXT NOT NULL,
		"order" INTEGER NOT NULL,
		FOREIGN KEY (article_id) REFERENCES articles(id) ON DELETE CASCADE
	)`,

	`CREATE INDEX IF NOT EXISTS idx_articles_status ON articles(status)`,
	`CREATE INDEX IF NOT EXISTS idx_articles_slug ON articles(slug)`,
	`CREATE INDEX IF NOT EXISTS idx_platform_versions_article ON platform_versions(article_id)`,
	`CREATE INDEX IF NOT EXISTS idx_image_prompts_article ON image_prompts(article_id)`,

	`CREATE TABLE IF NOT EXISTS pipeline_jobs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		prompt TEXT NOT NULL,
		status TEXT DEFAULT 'queued',
		prd_content TEXT,
		error_message TEXT,
		article_slug TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		started_at DATETIME,
		completed_at DATETIME
	)`,

	`CREATE INDEX IF NOT EXISTS idx_pipeline_jobs_status ON pipeline_jobs(status)`,
}

var alterMigrations = []string{
	`ALTER TABLE image_prompts ADD COLUMN image_path TEXT`,
	`ALTER TABLE articles ADD COLUMN scheduled_at DATETIME`,
	`ALTER TABLE pipeline_jobs ADD COLUMN dismissed_at DATETIME`,
}

func Migrate(db *sql.DB) error {
	for _, m := range migrations {
		if _, err := db.Exec(m); err != nil {
			return err
		}
	}
	for _, m := range alterMigrations {
		_, err := db.Exec(m)
		if err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return err
		}
	}
	return nil
}
