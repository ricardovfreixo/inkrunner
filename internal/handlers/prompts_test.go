package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/auth"
	"inkrunner/internal/database"
	"inkrunner/internal/models"

	_ "modernc.org/sqlite"
)

func setupPromptsTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_prompts.db"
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

func setupPromptsRouter(db *sql.DB, researchDir string, templates *template.Template) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.LoadHTMLGlob("../../web/templates/*.html")
	auth.InitStore()

	articleHandler := NewArticleHandler(db, researchDir)
	promptsHandler := NewPromptsHandler(db, researchDir, templates)

	r.POST("/articles", articleHandler.CreateArticle)
	r.GET("/articles/:slug/prompts", promptsHandler.GetPrompts)
	r.POST("/articles/:slug/generate-prompts", promptsHandler.GeneratePrompts)
	r.POST("/articles/:slug/prompts/:order", promptsHandler.UpdatePrompt)

	return r
}

func loadTestTemplates(t *testing.T) *template.Template {
	t.Helper()
	templates, err := LoadTemplates("../../internal/templates")
	if err != nil {
		t.Fatalf("failed to load templates: %v", err)
	}
	return templates
}

func TestGeneratePrompts(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "Generate Prompts Test")
	createForm.Add("content", "# Building APIs with Go\n\n**Kubernetes** deployment strategies")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	req = httptest.NewRequest(http.MethodPost, "/articles/generate-prompts-test/generate-prompts", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d, body: %s", http.StatusOK, w.Code, w.Body.String())
	}

	article, _ := models.GetArticleBySlug(db, "generate-prompts-test")
	prompts, err := models.GetImagePromptsByArticle(db, article.ID)
	if err != nil {
		t.Fatalf("failed to get prompts: %v", err)
	}

	if len(prompts) != 2 {
		t.Errorf("expected 2 prompts, got %d", len(prompts))
	}

	var hasPrompt1, hasPrompt2 bool
	for _, p := range prompts {
		if p.Order == 1 && p.Prompt != "" {
			hasPrompt1 = true
		}
		if p.Order == 2 && p.Prompt != "" {
			hasPrompt2 = true
		}
	}

	if !hasPrompt1 || !hasPrompt2 {
		t.Error("both prompts should have content")
	}
}

func TestGeneratePromptsHTMX(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "HTMX Prompts Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	req = httptest.NewRequest(http.MethodPost, "/articles/htmx-prompts-test/generate-prompts", nil)
	req.Header.Set("HX-Request", "true")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "image-prompt-1") || !strings.Contains(body, "image-prompt-2") {
		t.Error("expected HTML response with prompt textareas")
	}
}

func TestGeneratePromptsNotFound(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, tmpDir, templates)

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/generate-prompts", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestGetPrompts(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "Get Prompts Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	article, _ := models.GetArticleBySlug(db, "get-prompts-test")
	models.CreateImagePrompt(db, &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Test prompt 1",
		Order:     1,
	})
	models.CreateImagePrompt(db, &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Test prompt 2",
		Order:     2,
	})

	req = httptest.NewRequest(http.MethodGet, "/articles/get-prompts-test/prompts", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Test prompt 1") || !strings.Contains(body, "Test prompt 2") {
		t.Error("expected prompts in JSON response")
	}
}

func TestGetPromptsNotFound(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, tmpDir, templates)

	req := httptest.NewRequest(http.MethodGet, "/articles/nonexistent/prompts", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestUpdatePrompt(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "Update Prompt Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	article, _ := models.GetArticleBySlug(db, "update-prompt-test")
	models.CreateImagePrompt(db, &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Original prompt",
		Order:     1,
	})

	form := url.Values{}
	form.Add("prompt", "Updated prompt text")

	req = httptest.NewRequest(http.MethodPost, "/articles/update-prompt-test/prompts/1", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	prompts, _ := models.GetImagePromptsByArticle(db, article.ID)
	found := false
	for _, p := range prompts {
		if p.Order == 1 && p.Prompt == "Updated prompt text" {
			found = true
			break
		}
	}
	if !found {
		t.Error("prompt should be updated")
	}
}

func TestUpdatePromptCreatesNew(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "New Prompt Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("prompt", "Brand new prompt")

	req = httptest.NewRequest(http.MethodPost, "/articles/new-prompt-test/prompts/1", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	article, _ := models.GetArticleBySlug(db, "new-prompt-test")
	prompts, _ := models.GetImagePromptsByArticle(db, article.ID)

	if len(prompts) != 1 {
		t.Errorf("expected 1 prompt, got %d", len(prompts))
	}
	if prompts[0].Prompt != "Brand new prompt" {
		t.Errorf("unexpected prompt: %s", prompts[0].Prompt)
	}
}

func TestUpdatePromptEmptyText(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "Empty Prompt Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("prompt", "")

	req = httptest.NewRequest(http.MethodPost, "/articles/empty-prompt-test/prompts/1", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestUpdatePromptNotFound(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, tmpDir, templates)

	form := url.Values{}
	form.Add("prompt", "Test prompt")

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/prompts/1", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestGeneratePromptsReplacesExisting(t *testing.T) {
	db, cleanup := setupPromptsTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	templates := loadTestTemplates(t)
	r := setupPromptsRouter(db, researchDir, templates)

	createForm := url.Values{}
	createForm.Add("title", "Replace Prompts Test")
	createForm.Add("content", "Test content")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	article, _ := models.GetArticleBySlug(db, "replace-prompts-test")
	models.CreateImagePrompt(db, &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Old prompt 1",
		Order:     1,
	})
	models.CreateImagePrompt(db, &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Old prompt 2",
		Order:     2,
	})

	req = httptest.NewRequest(http.MethodPost, "/articles/replace-prompts-test/generate-prompts", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	prompts, _ := models.GetImagePromptsByArticle(db, article.ID)
	if len(prompts) != 2 {
		t.Errorf("expected 2 prompts, got %d", len(prompts))
	}

	for _, p := range prompts {
		if strings.Contains(p.Prompt, "Old prompt") {
			t.Error("old prompts should be replaced")
		}
	}
}
