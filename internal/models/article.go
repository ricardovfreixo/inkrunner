package models

import (
	"database/sql"
	"time"
)

type ArticleStatus string

const (
	StatusDraft     ArticleStatus = "draft"
	StatusReady     ArticleStatus = "ready"
	StatusPublished ArticleStatus = "published"
)

type Article struct {
	ID           int64
	Slug         string
	Title        string
	Description  string
	Status       ArticleStatus
	CreatedAt    time.Time
	UpdatedAt    time.Time
	ResearchPath string
	ScheduledAt  *time.Time
}

func CreateArticle(db *sql.DB, a *Article) error {
	now := time.Now()
	a.CreatedAt = now
	a.UpdatedAt = now
	if a.Status == "" {
		a.Status = StatusDraft
	}
	res, err := db.Exec(`
		INSERT INTO articles (slug, title, description, status, created_at, updated_at, research_path, scheduled_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, a.Slug, a.Title, a.Description, a.Status, a.CreatedAt, a.UpdatedAt, a.ResearchPath, a.ScheduledAt)
	if err != nil {
		return err
	}
	a.ID, err = res.LastInsertId()
	return err
}

func GetArticle(db *sql.DB, id int64) (*Article, error) {
	a := &Article{}
	err := db.QueryRow(`
		SELECT id, slug, title, description, status, created_at, updated_at, research_path, scheduled_at
		FROM articles WHERE id = ?
	`, id).Scan(&a.ID, &a.Slug, &a.Title, &a.Description, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.ResearchPath, &a.ScheduledAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func GetArticleBySlug(db *sql.DB, slug string) (*Article, error) {
	a := &Article{}
	err := db.QueryRow(`
		SELECT id, slug, title, description, status, created_at, updated_at, research_path, scheduled_at
		FROM articles WHERE slug = ?
	`, slug).Scan(&a.ID, &a.Slug, &a.Title, &a.Description, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.ResearchPath, &a.ScheduledAt)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func ListArticles(db *sql.DB) ([]*Article, error) {
	rows, err := db.Query(`
		SELECT id, slug, title, description, status, created_at, updated_at, research_path, scheduled_at
		FROM articles ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var articles []*Article
	for rows.Next() {
		a := &Article{}
		if err := rows.Scan(&a.ID, &a.Slug, &a.Title, &a.Description, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.ResearchPath, &a.ScheduledAt); err != nil {
			return nil, err
		}
		articles = append(articles, a)
	}
	return articles, rows.Err()
}

func UpdateArticle(db *sql.DB, a *Article) error {
	a.UpdatedAt = time.Now()
	_, err := db.Exec(`
		UPDATE articles SET slug = ?, title = ?, description = ?, status = ?, updated_at = ?, research_path = ?, scheduled_at = ?
		WHERE id = ?
	`, a.Slug, a.Title, a.Description, a.Status, a.UpdatedAt, a.ResearchPath, a.ScheduledAt, a.ID)
	return err
}

func DeleteArticle(db *sql.DB, id int64) error {
	_, err := db.Exec(`DELETE FROM articles WHERE id = ?`, id)
	return err
}
