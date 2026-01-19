package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/database"
	"inkrunner/internal/models"
)

func setupTrackingTestDB(t *testing.T) *sql.DB {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	return db
}

func createTestArticleForTracking(t *testing.T, db *sql.DB) *models.Article {
	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Description:  "Test description",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("Failed to create test article: %v", err)
	}
	return article
}

func TestMarkPublished(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupTrackingTestDB(t)
	defer db.Close()

	article := createTestArticleForTracking(t, db)
	handler := NewTrackingHandler(db)

	t.Run("mark as published with URL", func(t *testing.T) {
		form := url.Values{}
		form.Add("external_url", "https://twitter.com/user/status/123")

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/mark-published/twitter", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "twitter"},
		}

		handler.MarkPublished(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["status"] != "published" {
			t.Errorf("Expected status 'published', got '%v'", response["status"])
		}
		if response["external_url"] != "https://twitter.com/user/status/123" {
			t.Errorf("Expected external_url to be set, got '%v'", response["external_url"])
		}
		if response["published_at"] == nil {
			t.Error("Expected published_at to be set")
		}
	})

	t.Run("mark as published without URL", func(t *testing.T) {
		form := url.Values{}

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/mark-published/linkedin", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "linkedin"},
		}

		handler.MarkPublished(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["status"] != "published" {
			t.Errorf("Expected status 'published', got '%v'", response["status"])
		}
		if response["external_url"] != "" {
			t.Errorf("Expected empty external_url, got '%v'", response["external_url"])
		}
	})

	t.Run("article not found", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/mark-published/twitter", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: "nonexistent"},
			{Key: "platform", Value: "twitter"},
		}

		handler.MarkPublished(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("invalid platform", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/mark-published/invalid", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "invalid"},
		}

		handler.MarkPublished(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestMarkCopied(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupTrackingTestDB(t)
	defer db.Close()

	article := createTestArticleForTracking(t, db)
	handler := NewTrackingHandler(db)

	t.Run("mark as copied", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/mark-copied/medium", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "medium"},
		}

		handler.MarkCopied(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["status"] != "copied" {
			t.Errorf("Expected status 'copied', got '%v'", response["status"])
		}
		if response["copied_at"] == nil {
			t.Error("Expected copied_at to be set")
		}
	})

	t.Run("article not found", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/mark-copied/twitter", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: "nonexistent"},
			{Key: "platform", Value: "twitter"},
		}

		handler.MarkCopied(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("invalid platform", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/mark-copied/invalid", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "invalid"},
		}

		handler.MarkCopied(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestGetPlatformStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupTrackingTestDB(t)
	defer db.Close()

	article := createTestArticleForTracking(t, db)
	handler := NewTrackingHandler(db)

	t.Run("no platform version exists", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles/"+article.Slug+"/platform-status/twitter", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "twitter"},
		}

		handler.GetPlatformStatus(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["has_content"] != false {
			t.Error("Expected has_content to be false")
		}
		if response["copied_at"] != nil {
			t.Error("Expected copied_at to be nil")
		}
		if response["published_at"] != nil {
			t.Error("Expected published_at to be nil")
		}
	})

	t.Run("platform version exists with content", func(t *testing.T) {
		pv := &models.PlatformVersion{
			ArticleID: article.ID,
			Platform:  models.PlatformLinkedIn,
			Content:   "Test content",
		}
		if err := models.CreatePlatformVersion(db, pv); err != nil {
			t.Fatalf("Failed to create platform version: %v", err)
		}

		req := httptest.NewRequest(http.MethodGet, "/articles/"+article.Slug+"/platform-status/linkedin", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "linkedin"},
		}

		handler.GetPlatformStatus(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["has_content"] != true {
			t.Error("Expected has_content to be true")
		}
	})

	t.Run("article not found", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles/nonexistent/platform-status/twitter", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: "nonexistent"},
			{Key: "platform", Value: "twitter"},
		}

		handler.GetPlatformStatus(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("invalid platform", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles/"+article.Slug+"/platform-status/invalid", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
			{Key: "platform", Value: "invalid"},
		}

		handler.GetPlatformStatus(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestIsValidPlatform(t *testing.T) {
	tests := []struct {
		platform models.Platform
		valid    bool
	}{
		{models.PlatformTwitter, true},
		{models.PlatformLinkedIn, true},
		{models.PlatformMedium, true},
		{models.PlatformWebsite, true},
		{models.Platform("invalid"), false},
		{models.Platform(""), false},
	}

	for _, tt := range tests {
		t.Run(string(tt.platform), func(t *testing.T) {
			if got := isValidPlatform(tt.platform); got != tt.valid {
				t.Errorf("isValidPlatform(%q) = %v, want %v", tt.platform, got, tt.valid)
			}
		})
	}
}
