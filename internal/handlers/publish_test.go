package handlers

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/database"
	"inkrunner/internal/models"
	"inkrunner/internal/website"
)

func setupPublishTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}
	return db
}

func setupPublishTestRouter(db *sql.DB, researchDir string, websitePath string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	pub := website.NewPublisherWithPath(websitePath)
	h := NewPublishHandlerWithPublisher(db, researchDir, nil, pub)
	r.POST("/articles/:slug/publish-website", h.PublishWebsite)

	return r
}

func TestPublishWebsite(t *testing.T) {
	db := setupPublishTestDB(t)
	defer db.Close()

	researchDir := t.TempDir()
	websiteDir := t.TempDir()

	articlePath := filepath.Join(researchDir, "2026/01/19/test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Description:  "A test description",
		Status:       models.StatusReady,
		ResearchPath: "2026/01/19/test-article",
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create test article: %v", err)
	}

	draftContent := "# Test Article\n\nThis is the content."
	os.WriteFile(filepath.Join(articlePath, "wip", "draft.md"), []byte(draftContent), 0644)
	os.WriteFile(filepath.Join(articlePath, "wip", "tags.txt"), []byte("go, testing"), 0644)

	r := setupPublishTestRouter(db, researchDir, websiteDir)

	req := httptest.NewRequest(http.MethodPost, "/articles/test-article/publish-website", nil)
	w := httptest.NewRecorder()

	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}

	if response["status"] != "published" {
		t.Errorf("expected status 'published', got %v", response["status"])
	}

	filePath, ok := response["file_path"].(string)
	if !ok || filePath == "" {
		t.Error("expected file_path in response")
	}

	expectedPath := filepath.Join(websiteDir, "content/posts", "test-article.md")
	if filePath != expectedPath {
		t.Errorf("expected file_path %s, got %s", expectedPath, filePath)
	}

	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		t.Errorf("published file should exist at %s", filePath)
	}

	pv, err := models.GetPlatformVersionByArticleAndPlatform(db, article.ID, models.PlatformWebsite)
	if err != nil {
		t.Fatalf("failed to get platform version: %v", err)
	}
	if pv.PublishedAt == nil {
		t.Error("PlatformVersion.PublishedAt should be set")
	}
	if pv.ExternalURL != filePath {
		t.Errorf("expected ExternalURL %s, got %s", filePath, pv.ExternalURL)
	}

	updatedArticle, _ := models.GetArticleBySlug(db, "test-article")
	if updatedArticle.Status != models.StatusPublished {
		t.Errorf("expected article status 'published', got %s", updatedArticle.Status)
	}
}

func TestPublishWebsite_UsesMediumContent(t *testing.T) {
	db := setupPublishTestDB(t)
	defer db.Close()

	researchDir := t.TempDir()
	websiteDir := t.TempDir()

	articlePath := filepath.Join(researchDir, "2026/01/19/medium-test")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)

	article := &models.Article{
		Slug:         "medium-test",
		Title:        "Medium Test",
		Description:  "Test medium content priority",
		Status:       models.StatusReady,
		ResearchPath: "2026/01/19/medium-test",
	}
	models.CreateArticle(db, article)

	os.WriteFile(filepath.Join(articlePath, "wip", "draft.md"), []byte("Draft content"), 0644)
	os.WriteFile(filepath.Join(articlePath, "media", "medium.md"), []byte("Medium content takes priority"), 0644)

	r := setupPublishTestRouter(db, researchDir, websiteDir)

	req := httptest.NewRequest(http.MethodPost, "/articles/medium-test/publish-website", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	filePath := filepath.Join(websiteDir, "content/posts", "medium-test.md")
	data, _ := os.ReadFile(filePath)
	content := string(data)

	if !contains(content, "Medium content takes priority") {
		t.Error("should use medium.md content when available")
	}
	if contains(content, "Draft content") {
		t.Error("should not include draft.md content when medium.md exists")
	}
}

func TestPublishWebsite_NotFound(t *testing.T) {
	db := setupPublishTestDB(t)
	defer db.Close()

	r := setupPublishTestRouter(db, t.TempDir(), t.TempDir())

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/publish-website", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestPublishWebsite_NoContent(t *testing.T) {
	db := setupPublishTestDB(t)
	defer db.Close()

	researchDir := t.TempDir()
	websiteDir := t.TempDir()

	articlePath := filepath.Join(researchDir, "2026/01/19/empty-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)

	article := &models.Article{
		Slug:         "empty-article",
		Title:        "Empty Article",
		Status:       models.StatusReady,
		ResearchPath: "2026/01/19/empty-article",
	}
	models.CreateArticle(db, article)

	r := setupPublishTestRouter(db, researchDir, websiteDir)

	req := httptest.NewRequest(http.MethodPost, "/articles/empty-article/publish-website", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for no content, got %d: %s", w.Code, w.Body.String())
	}

	var response map[string]any
	json.Unmarshal(w.Body.Bytes(), &response)
	if response["error"] == nil || response["error"] == "" {
		t.Error("expected error message for no content")
	}
}

func TestPublishWebsite_UpdatesExistingPlatformVersion(t *testing.T) {
	db := setupPublishTestDB(t)
	defer db.Close()

	researchDir := t.TempDir()
	websiteDir := t.TempDir()

	articlePath := filepath.Join(researchDir, "2026/01/19/update-test")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)

	article := &models.Article{
		Slug:         "update-test",
		Title:        "Update Test",
		Status:       models.StatusReady,
		ResearchPath: "2026/01/19/update-test",
	}
	models.CreateArticle(db, article)

	pv := &models.PlatformVersion{
		ArticleID: article.ID,
		Platform:  models.PlatformWebsite,
		Content:   "old content",
	}
	models.CreatePlatformVersion(db, pv)

	os.WriteFile(filepath.Join(articlePath, "wip", "draft.md"), []byte("New content"), 0644)

	r := setupPublishTestRouter(db, researchDir, websiteDir)

	req := httptest.NewRequest(http.MethodPost, "/articles/update-test/publish-website", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
	}

	updatedPV, _ := models.GetPlatformVersionByArticleAndPlatform(db, article.ID, models.PlatformWebsite)
	if updatedPV.PublishedAt == nil {
		t.Error("existing PlatformVersion should be updated with PublishedAt")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
