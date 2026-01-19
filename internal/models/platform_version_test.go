package models

import (
	"testing"
	"time"
)

func TestCreateAndGetPlatformVersion(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "pv-test", Title: "PV Test"}
	CreateArticle(db, a)

	pv := &PlatformVersion{
		ArticleID: a.ID,
		Platform:  PlatformTwitter,
		Content:   "Tweet content",
	}

	if err := CreatePlatformVersion(db, pv); err != nil {
		t.Fatalf("CreatePlatformVersion failed: %v", err)
	}

	if pv.ID == 0 {
		t.Error("expected ID to be set")
	}

	got, err := GetPlatformVersion(db, pv.ID)
	if err != nil {
		t.Fatalf("GetPlatformVersion failed: %v", err)
	}

	if got.Platform != PlatformTwitter {
		t.Errorf("platform mismatch: got %s, want %s", got.Platform, PlatformTwitter)
	}
	if got.Content != "Tweet content" {
		t.Errorf("content mismatch: got %s", got.Content)
	}
}

func TestGetPlatformVersionsByArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "pv-list", Title: "PV List"}
	CreateArticle(db, a)

	CreatePlatformVersion(db, &PlatformVersion{ArticleID: a.ID, Platform: PlatformTwitter, Content: "Tweet"})
	CreatePlatformVersion(db, &PlatformVersion{ArticleID: a.ID, Platform: PlatformLinkedIn, Content: "LinkedIn post"})

	versions, err := GetPlatformVersionsByArticle(db, a.ID)
	if err != nil {
		t.Fatalf("GetPlatformVersionsByArticle failed: %v", err)
	}

	if len(versions) != 2 {
		t.Errorf("expected 2 versions, got %d", len(versions))
	}
}

func TestGetPlatformVersionByArticleAndPlatform(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "pv-specific", Title: "PV Specific"}
	CreateArticle(db, a)

	CreatePlatformVersion(db, &PlatformVersion{ArticleID: a.ID, Platform: PlatformMedium, Content: "Medium article"})

	got, err := GetPlatformVersionByArticleAndPlatform(db, a.ID, PlatformMedium)
	if err != nil {
		t.Fatalf("GetPlatformVersionByArticleAndPlatform failed: %v", err)
	}

	if got.Content != "Medium article" {
		t.Errorf("content mismatch: got %s", got.Content)
	}
}

func TestMarkCopied(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "copy-test", Title: "Copy Test"}
	CreateArticle(db, a)

	pv := &PlatformVersion{ArticleID: a.ID, Platform: PlatformTwitter, Content: "Copy me"}
	CreatePlatformVersion(db, pv)

	if err := MarkCopied(db, pv.ID); err != nil {
		t.Fatalf("MarkCopied failed: %v", err)
	}

	got, _ := GetPlatformVersion(db, pv.ID)
	if got.CopiedAt == nil {
		t.Error("CopiedAt should be set")
	}
}

func TestMarkPublished(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "pub-test", Title: "Pub Test"}
	CreateArticle(db, a)

	pv := &PlatformVersion{ArticleID: a.ID, Platform: PlatformWebsite, Content: "Website content"}
	CreatePlatformVersion(db, pv)

	url := "https://example.com/article"
	if err := MarkPublished(db, pv.ID, url); err != nil {
		t.Fatalf("MarkPublished failed: %v", err)
	}

	got, _ := GetPlatformVersion(db, pv.ID)
	if got.PublishedAt == nil {
		t.Error("PublishedAt should be set")
	}
	if got.ExternalURL != url {
		t.Errorf("ExternalURL mismatch: got %s, want %s", got.ExternalURL, url)
	}
}

func TestForeignKeyConstraint(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	pv := &PlatformVersion{
		ArticleID: 9999,
		Platform:  PlatformTwitter,
		Content:   "Orphan content",
	}

	err := CreatePlatformVersion(db, pv)
	if err == nil {
		t.Error("expected foreign key constraint error")
	}
}

func TestCascadeDelete(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "cascade-test", Title: "Cascade"}
	CreateArticle(db, a)

	CreatePlatformVersion(db, &PlatformVersion{ArticleID: a.ID, Platform: PlatformTwitter, Content: "Tweet"})

	DeleteArticle(db, a.ID)

	time.Sleep(10 * time.Millisecond)

	versions, _ := GetPlatformVersionsByArticle(db, a.ID)
	if len(versions) != 0 {
		t.Errorf("expected cascade delete to remove versions, got %d", len(versions))
	}
}

func TestUniquePlatformPerArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "unique-platform", Title: "Unique Platform"}
	CreateArticle(db, a)

	CreatePlatformVersion(db, &PlatformVersion{ArticleID: a.ID, Platform: PlatformTwitter, Content: "First"})
	err := CreatePlatformVersion(db, &PlatformVersion{ArticleID: a.ID, Platform: PlatformTwitter, Content: "Duplicate"})

	if err == nil {
		t.Error("expected unique constraint error for duplicate platform")
	}
}
