package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/database"
	"inkrunner/internal/models"
)

func setupScheduleTestDB(t *testing.T) *sql.DB {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	return db
}

func createTestArticleForSchedule(t *testing.T, db *sql.DB) *models.Article {
	article := &models.Article{
		Slug:         "schedule-test-article",
		Title:        "Schedule Test Article",
		Description:  "Test description",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/schedule-test-article",
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("Failed to create test article: %v", err)
	}
	return article
}

func TestSchedule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupScheduleTestDB(t)
	defer db.Close()

	article := createTestArticleForSchedule(t, db)
	handler := NewScheduleHandler(db)

	t.Run("schedule article with valid date", func(t *testing.T) {
		form := url.Values{}
		form.Add("scheduled_date", "2026-02-15")

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/schedule", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
		}

		handler.Schedule(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["status"] != "scheduled" {
			t.Errorf("Expected status 'scheduled', got '%v'", response["status"])
		}
		if response["scheduled_at"] != "2026-02-15" {
			t.Errorf("Expected scheduled_at '2026-02-15', got '%v'", response["scheduled_at"])
		}

		updated, _ := models.GetArticleBySlug(db, article.Slug)
		if updated.ScheduledAt == nil {
			t.Error("Expected ScheduledAt to be set in database")
		} else if updated.ScheduledAt.Format("2006-01-02") != "2026-02-15" {
			t.Errorf("Expected ScheduledAt to be 2026-02-15, got %s", updated.ScheduledAt.Format("2006-01-02"))
		}
	})

	t.Run("schedule article without date", func(t *testing.T) {
		form := url.Values{}

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/schedule", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
		}

		handler.Schedule(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["error"] != "Scheduled date is required" {
			t.Errorf("Expected error about required date, got '%v'", response["error"])
		}
	})

	t.Run("schedule article with invalid date format", func(t *testing.T) {
		form := url.Values{}
		form.Add("scheduled_date", "02-15-2026")

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/schedule", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
		}

		handler.Schedule(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["error"] != "Invalid date format. Use YYYY-MM-DD" {
			t.Errorf("Expected error about invalid format, got '%v'", response["error"])
		}
	})

	t.Run("schedule nonexistent article", func(t *testing.T) {
		form := url.Values{}
		form.Add("scheduled_date", "2026-02-15")

		req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/schedule", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: "nonexistent"},
		}

		handler.Schedule(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})
}

func TestClearSchedule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupScheduleTestDB(t)
	defer db.Close()

	handler := NewScheduleHandler(db)

	t.Run("clear existing schedule", func(t *testing.T) {
		scheduledTime := time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local)
		article := &models.Article{
			Slug:         "clear-schedule-test",
			Title:        "Clear Schedule Test",
			Status:       models.StatusDraft,
			ResearchPath: "2026/01/19/clear-schedule-test",
			ScheduledAt:  &scheduledTime,
		}
		if err := models.CreateArticle(db, article); err != nil {
			t.Fatalf("Failed to create test article: %v", err)
		}

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/clear-schedule", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
		}

		handler.ClearSchedule(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["status"] != "cleared" {
			t.Errorf("Expected status 'cleared', got '%v'", response["status"])
		}

		updated, _ := models.GetArticleBySlug(db, article.Slug)
		if updated.ScheduledAt != nil {
			t.Error("Expected ScheduledAt to be nil in database")
		}
	})

	t.Run("clear schedule on article without schedule", func(t *testing.T) {
		article := &models.Article{
			Slug:         "no-schedule-article",
			Title:        "No Schedule Article",
			Status:       models.StatusDraft,
			ResearchPath: "2026/01/19/no-schedule-article",
		}
		if err := models.CreateArticle(db, article); err != nil {
			t.Fatalf("Failed to create test article: %v", err)
		}

		req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/clear-schedule", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: article.Slug},
		}

		handler.ClearSchedule(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["status"] != "cleared" {
			t.Errorf("Expected status 'cleared', got '%v'", response["status"])
		}
	})

	t.Run("clear schedule on nonexistent article", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/clear-schedule", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "slug", Value: "nonexistent"},
		}

		handler.ClearSchedule(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})
}

func TestScheduleUpdatesExisting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupScheduleTestDB(t)
	defer db.Close()

	handler := NewScheduleHandler(db)

	initialTime := time.Date(2026, 2, 10, 0, 0, 0, 0, time.Local)
	article := &models.Article{
		Slug:         "update-schedule-test",
		Title:        "Update Schedule Test",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/update-schedule-test",
		ScheduledAt:  &initialTime,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("Failed to create test article: %v", err)
	}

	form := url.Values{}
	form.Add("scheduled_date", "2026-03-20")

	req := httptest.NewRequest(http.MethodPost, "/articles/"+article.Slug+"/schedule", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()

	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: article.Slug},
	}

	handler.Schedule(c)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}

	updated, _ := models.GetArticleBySlug(db, article.Slug)
	if updated.ScheduledAt == nil {
		t.Fatal("Expected ScheduledAt to be set")
	}
	if updated.ScheduledAt.Format("2006-01-02") != "2026-03-20" {
		t.Errorf("Expected ScheduledAt to be updated to 2026-03-20, got %s", updated.ScheduledAt.Format("2006-01-02"))
	}
}
