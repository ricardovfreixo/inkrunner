package models

import (
	"database/sql"
	"testing"
)

func TestCreateAndGetImagePrompt(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "img-test", Title: "Img Test"}
	CreateArticle(db, a)

	ip := &ImagePrompt{
		ArticleID: a.ID,
		Prompt:    "A futuristic city with neon lights",
		Order:     1,
	}

	if err := CreateImagePrompt(db, ip); err != nil {
		t.Fatalf("CreateImagePrompt failed: %v", err)
	}

	if ip.ID == 0 {
		t.Error("expected ID to be set")
	}

	got, err := GetImagePrompt(db, ip.ID)
	if err != nil {
		t.Fatalf("GetImagePrompt failed: %v", err)
	}

	if got.Prompt != ip.Prompt {
		t.Errorf("prompt mismatch: got %s", got.Prompt)
	}
	if got.Order != 1 {
		t.Errorf("order mismatch: got %d", got.Order)
	}
}

func TestGetImagePromptsByArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "img-list", Title: "Img List"}
	CreateArticle(db, a)

	CreateImagePrompt(db, &ImagePrompt{ArticleID: a.ID, Prompt: "First prompt", Order: 1})
	CreateImagePrompt(db, &ImagePrompt{ArticleID: a.ID, Prompt: "Second prompt", Order: 2})

	prompts, err := GetImagePromptsByArticle(db, a.ID)
	if err != nil {
		t.Fatalf("GetImagePromptsByArticle failed: %v", err)
	}

	if len(prompts) != 2 {
		t.Errorf("expected 2 prompts, got %d", len(prompts))
	}

	if prompts[0].Order != 1 || prompts[1].Order != 2 {
		t.Error("prompts should be ordered by 'order' field")
	}
}

func TestUpdateImagePrompt(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "img-update", Title: "Img Update"}
	CreateArticle(db, a)

	ip := &ImagePrompt{ArticleID: a.ID, Prompt: "Original prompt", Order: 1}
	CreateImagePrompt(db, ip)

	ip.Prompt = "Updated prompt"
	ip.Order = 2
	if err := UpdateImagePrompt(db, ip); err != nil {
		t.Fatalf("UpdateImagePrompt failed: %v", err)
	}

	got, _ := GetImagePrompt(db, ip.ID)
	if got.Prompt != "Updated prompt" {
		t.Errorf("prompt not updated: got %s", got.Prompt)
	}
	if got.Order != 2 {
		t.Errorf("order not updated: got %d", got.Order)
	}
}

func TestDeleteImagePrompt(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "img-delete", Title: "Img Delete"}
	CreateArticle(db, a)

	ip := &ImagePrompt{ArticleID: a.ID, Prompt: "Delete me", Order: 1}
	CreateImagePrompt(db, ip)

	if err := DeleteImagePrompt(db, ip.ID); err != nil {
		t.Fatalf("DeleteImagePrompt failed: %v", err)
	}

	_, err := GetImagePrompt(db, ip.ID)
	if err != sql.ErrNoRows {
		t.Errorf("expected ErrNoRows, got %v", err)
	}
}

func TestDeleteImagePromptsByArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "img-delete-all", Title: "Img Delete All"}
	CreateArticle(db, a)

	CreateImagePrompt(db, &ImagePrompt{ArticleID: a.ID, Prompt: "First", Order: 1})
	CreateImagePrompt(db, &ImagePrompt{ArticleID: a.ID, Prompt: "Second", Order: 2})

	if err := DeleteImagePromptsByArticle(db, a.ID); err != nil {
		t.Fatalf("DeleteImagePromptsByArticle failed: %v", err)
	}

	prompts, _ := GetImagePromptsByArticle(db, a.ID)
	if len(prompts) != 0 {
		t.Errorf("expected 0 prompts after delete, got %d", len(prompts))
	}
}

func TestImagePromptForeignKey(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	ip := &ImagePrompt{
		ArticleID: 9999,
		Prompt:    "Orphan prompt",
		Order:     1,
	}

	err := CreateImagePrompt(db, ip)
	if err == nil {
		t.Error("expected foreign key constraint error")
	}
}

func TestImagePromptCascadeDelete(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	a := &Article{Slug: "img-cascade", Title: "Img Cascade"}
	CreateArticle(db, a)

	CreateImagePrompt(db, &ImagePrompt{ArticleID: a.ID, Prompt: "Cascade me", Order: 1})

	DeleteArticle(db, a.ID)

	prompts, _ := GetImagePromptsByArticle(db, a.ID)
	if len(prompts) != 0 {
		t.Errorf("expected cascade delete to remove prompts, got %d", len(prompts))
	}
}
