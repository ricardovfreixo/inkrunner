package models

import (
	"database/sql"
	"os"
	"testing"

	"inkrunner/internal/database"

	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_article.db"
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	_, _ = db.Exec("PRAGMA foreign_keys = ON")
	if err := database.Migrate(db); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db, func() {
		db.Close()
		os.Remove(dbPath)
	}
}

func TestCreateAndGetArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{
		Slug:         "test-slug",
		Title:        "Test Title",
		Description:  "Test description",
		Status:       StatusDraft,
		ResearchPath: "/research/2024/01/01/test-slug",
	}

	if err := CreateArticle(db, a); err != nil {
		t.Fatalf("CreateArticle failed: %v", err)
	}

	if a.ID == 0 {
		t.Error("expected ID to be set after creation")
	}

	got, err := GetArticle(db, a.ID)
	if err != nil {
		t.Fatalf("GetArticle failed: %v", err)
	}

	if got.Slug != a.Slug {
		t.Errorf("slug mismatch: got %s, want %s", got.Slug, a.Slug)
	}
	if got.Title != a.Title {
		t.Errorf("title mismatch: got %s, want %s", got.Title, a.Title)
	}
	if got.Status != StatusDraft {
		t.Errorf("status mismatch: got %s, want %s", got.Status, StatusDraft)
	}
}

func TestGetArticleBySlug(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "unique-slug", Title: "Title"}
	CreateArticle(db, a)

	got, err := GetArticleBySlug(db, "unique-slug")
	if err != nil {
		t.Fatalf("GetArticleBySlug failed: %v", err)
	}
	if got.ID != a.ID {
		t.Errorf("ID mismatch: got %d, want %d", got.ID, a.ID)
	}
}

func TestListArticles(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	CreateArticle(db, &Article{Slug: "a1", Title: "A1"})
	CreateArticle(db, &Article{Slug: "a2", Title: "A2"})

	articles, err := ListArticles(db)
	if err != nil {
		t.Fatalf("ListArticles failed: %v", err)
	}
	if len(articles) != 2 {
		t.Errorf("expected 2 articles, got %d", len(articles))
	}
}

func TestUpdateArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "update-test", Title: "Original"}
	CreateArticle(db, a)

	a.Title = "Updated"
	a.Status = StatusReady
	if err := UpdateArticle(db, a); err != nil {
		t.Fatalf("UpdateArticle failed: %v", err)
	}

	got, _ := GetArticle(db, a.ID)
	if got.Title != "Updated" {
		t.Errorf("title not updated: got %s", got.Title)
	}
	if got.Status != StatusReady {
		t.Errorf("status not updated: got %s", got.Status)
	}
}

func TestDeleteArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "delete-test", Title: "Delete Me"}
	CreateArticle(db, a)

	if err := DeleteArticle(db, a.ID); err != nil {
		t.Fatalf("DeleteArticle failed: %v", err)
	}

	_, err := GetArticle(db, a.ID)
	if err != sql.ErrNoRows {
		t.Errorf("expected ErrNoRows, got %v", err)
	}
}
