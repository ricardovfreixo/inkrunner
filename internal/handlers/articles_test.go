package handlers

import (
	"database/sql"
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

func setupArticleTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_articles.db"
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

func setupArticleRouter(db *sql.DB, researchDir string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	auth.InitStore()

	templates, _ := LoadTemplates("../templates")
	r.SetHTMLTemplate(templates)
	h := NewArticleHandlerWithTemplates(db, researchDir, templates)
	r.GET("/articles", h.ListArticles)
	r.GET("/articles/new", h.NewArticle)
	r.GET("/articles/new/manual", h.NewArticleManual)
	r.POST("/articles", h.CreateArticle)
	r.GET("/articles/:slug/edit", h.EditArticle)
	r.POST("/articles/:slug", h.UpdateArticle)
	r.POST("/articles/:slug/delete", h.DeleteArticle)
	r.POST("/articles/:slug/autosave", h.Autosave)
	r.POST("/articles/:slug/autosave/twitter", h.AutosaveTwitter)
	r.POST("/articles/:slug/autosave/linkedin", h.AutosaveLinkedIn)
	r.POST("/articles/:slug/autosave/medium", h.AutosaveMedium)
	r.POST("/articles/:slug/autosave/images", h.AutosaveImages)
	r.POST("/articles/:slug/mark-ready", h.MarkReady)
	return r
}

func TestNewArticlePageRendersPromptScreen(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	req := httptest.NewRequest(http.MethodGet, "/articles/new", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "prompt") {
		t.Error("expected prompt textarea in response")
	}
	if !strings.Contains(body, "generate article") {
		t.Error("expected generate article button in response")
	}
	if !strings.Contains(body, "/articles/new/manual") {
		t.Error("expected link to manual article creation")
	}
	if !strings.Contains(body, "Describe the article you want to create") {
		t.Error("expected placeholder text in response")
	}
}

func TestManualArticlePageRendersForm(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	req := httptest.NewRequest(http.MethodGet, "/articles/new/manual", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "title") || !strings.Contains(body, "description") {
		t.Error("expected form fields in response")
	}
}

func TestCreateArticleSuccess(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	form := url.Values{}
	form.Add("title", "Test Article Title")
	form.Add("description", "A test description")
	form.Add("content", "Initial content here")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	location := w.Header().Get("Location")
	if !strings.Contains(location, "/articles/test-article-title/edit") {
		t.Errorf("expected redirect to edit page, got %s", location)
	}

	article, err := models.GetArticleBySlug(db, "test-article-title")
	if err != nil {
		t.Fatalf("failed to get created article: %v", err)
	}
	if article.Title != "Test Article Title" {
		t.Errorf("expected title 'Test Article Title', got '%s'", article.Title)
	}
	if article.Description != "A test description" {
		t.Errorf("expected description 'A test description', got '%s'", article.Description)
	}
	if article.Status != models.StatusDraft {
		t.Errorf("expected status draft, got %s", article.Status)
	}

	articlePath := filepath.Join(researchDir, article.ResearchPath)
	wipDir := filepath.Join(articlePath, "wip")
	if _, err := os.Stat(wipDir); os.IsNotExist(err) {
		t.Error("expected wip directory to exist")
	}

	draftPath := filepath.Join(wipDir, "draft.md")
	content, err := os.ReadFile(draftPath)
	if err != nil {
		t.Fatalf("failed to read draft: %v", err)
	}
	if string(content) != "Initial content here" {
		t.Errorf("expected draft content 'Initial content here', got '%s'", string(content))
	}
}

func TestCreateArticleEmptyTitle(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	form := url.Values{}
	form.Add("title", "")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Title is required") {
		t.Error("expected error message in response")
	}
}

func TestCreateArticleDuplicateSlug(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	form := url.Values{}
	form.Add("title", "Duplicate Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Fatalf("first create failed with status %d", w.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("expected status %d, got %d", http.StatusConflict, w.Code)
	}
}

func TestEditArticlePage(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	form := url.Values{}
	form.Add("title", "Edit Test Article")
	form.Add("content", "Original content")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	req = httptest.NewRequest(http.MethodGet, "/articles/edit-test-article/edit", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Edit Test Article") {
		t.Error("expected article title in response")
	}
	if !strings.Contains(body, "Original content") {
		t.Error("expected article content in response")
	}
}

func TestEditArticleNotFound(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	req := httptest.NewRequest(http.MethodGet, "/articles/nonexistent/edit", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestUpdateArticle(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Update Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	updateForm := url.Values{}
	updateForm.Add("title", "Updated Title")
	updateForm.Add("description", "Updated description")
	updateForm.Add("status", "ready")
	updateForm.Add("content", "Updated content here")

	req = httptest.NewRequest(http.MethodPost, "/articles/update-test", strings.NewReader(updateForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	article, err := models.GetArticleBySlug(db, "update-test")
	if err != nil {
		t.Fatalf("failed to get article: %v", err)
	}
	if article.Title != "Updated Title" {
		t.Errorf("expected title 'Updated Title', got '%s'", article.Title)
	}
	if article.Description != "Updated description" {
		t.Errorf("expected description 'Updated description', got '%s'", article.Description)
	}
	if article.Status != models.StatusReady {
		t.Errorf("expected status ready, got %s", article.Status)
	}

	articlePath := filepath.Join(researchDir, article.ResearchPath)
	draftPath := filepath.Join(articlePath, "wip", "draft.md")
	content, _ := os.ReadFile(draftPath)
	if string(content) != "Updated content here" {
		t.Errorf("expected content 'Updated content here', got '%s'", string(content))
	}
}

func TestUpdateArticleEmptyTitle(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Title Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	updateForm := url.Values{}
	updateForm.Add("title", "")

	req = httptest.NewRequest(http.MethodPost, "/articles/title-test", strings.NewReader(updateForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status %d, got %d", http.StatusBadRequest, w.Code)
	}
}

func TestDeleteArticle(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Delete Test")

	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	req = httptest.NewRequest(http.MethodPost, "/articles/delete-test/delete", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	article, err := models.GetArticleBySlug(db, "delete-test")
	if err != nil {
		t.Fatalf("failed to get article: %v", err)
	}
	if article.Status != "archived" {
		t.Errorf("expected status archived, got %s", article.Status)
	}
}

func TestDeleteArticleNotFound(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/delete", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestListArticles(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	req := httptest.NewRequest(http.MethodGet, "/articles", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "no articles yet") {
		t.Error("expected empty state message")
	}

	form := url.Values{}
	form.Add("title", "First Article")
	req = httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form = url.Values{}
	form.Add("title", "Second Article")
	req = httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	req = httptest.NewRequest(http.MethodGet, "/articles", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body = w.Body.String()
	if !strings.Contains(body, "First Article") {
		t.Error("expected First Article in list")
	}
	if !strings.Contains(body, "Second Article") {
		t.Error("expected Second Article in list")
	}
}

func TestSlugTruncation(t *testing.T) {
	tests := []struct {
		input    string
		maxLen   int
		expected string
	}{
		{"short", 50, "short"},
		{"this-is-a-very-long-slug-that-exceeds-the-maximum-length-allowed", 50, "this-is-a-very-long-slug-that-exceeds-the-maximum"},
		{"exact-length-slug-is-fifty-characters-long-here-x", 50, "exact-length-slug-is-fifty-characters-long-here-x"},
		{"truncate-at-hyphen-boundary-here", 25, "truncate-at-hyphen"},
	}

	for _, tt := range tests {
		result := truncateSlug(tt.input, tt.maxLen)
		if result != tt.expected {
			t.Errorf("truncateSlug(%q, %d) = %q, want %q", tt.input, tt.maxLen, result, tt.expected)
		}
	}
}

func TestAutosave(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Autosave Test")
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("title", "Updated Autosave Title")
	form.Add("description", "Updated description")
	form.Add("tags", "go, testing, autosave")
	form.Add("content", "Autosaved content here")

	req = httptest.NewRequest(http.MethodPost, "/articles/autosave-test/autosave", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	article, _ := models.GetArticleBySlug(db, "autosave-test")
	if article.Title != "Updated Autosave Title" {
		t.Errorf("expected title 'Updated Autosave Title', got '%s'", article.Title)
	}

	articlePath := filepath.Join(researchDir, article.ResearchPath)
	content, _ := os.ReadFile(filepath.Join(articlePath, "wip", "draft.md"))
	if string(content) != "Autosaved content here" {
		t.Errorf("expected content 'Autosaved content here', got '%s'", string(content))
	}

	tags, _ := os.ReadFile(filepath.Join(articlePath, "wip", "tags.txt"))
	if string(tags) != "go, testing, autosave" {
		t.Errorf("expected tags 'go, testing, autosave', got '%s'", string(tags))
	}
}

func TestAutosaveNotFound(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	form := url.Values{}
	form.Add("title", "Test")

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/autosave", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}

func TestAutosaveTwitter(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Twitter Test")
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("twitter_content", "Tweet 1\n---\nTweet 2\n---\nTweet 3")

	req = httptest.NewRequest(http.MethodPost, "/articles/twitter-test/autosave/twitter", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	article, _ := models.GetArticleBySlug(db, "twitter-test")
	articlePath := filepath.Join(researchDir, article.ResearchPath)
	content, _ := os.ReadFile(filepath.Join(articlePath, "wip", "twitter.md"))
	if string(content) != "Tweet 1\n---\nTweet 2\n---\nTweet 3" {
		t.Errorf("unexpected twitter content: %s", string(content))
	}
}

func TestAutosaveLinkedIn(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "LinkedIn Test")
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("linkedin_content", "This is my LinkedIn post content.")

	req = httptest.NewRequest(http.MethodPost, "/articles/linkedin-test/autosave/linkedin", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	article, _ := models.GetArticleBySlug(db, "linkedin-test")
	articlePath := filepath.Join(researchDir, article.ResearchPath)
	content, _ := os.ReadFile(filepath.Join(articlePath, "wip", "linkedin.md"))
	if string(content) != "This is my LinkedIn post content." {
		t.Errorf("unexpected linkedin content: %s", string(content))
	}
}

func TestAutosaveMedium(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Medium Test")
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("medium_content", "# Medium Article\n\nThis is my Medium post.")

	req = httptest.NewRequest(http.MethodPost, "/articles/medium-test/autosave/medium", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	article, _ := models.GetArticleBySlug(db, "medium-test")
	articlePath := filepath.Join(researchDir, article.ResearchPath)
	content, _ := os.ReadFile(filepath.Join(articlePath, "wip", "medium.md"))
	if string(content) != "# Medium Article\n\nThis is my Medium post." {
		t.Errorf("unexpected medium content: %s", string(content))
	}
}

func TestAutosaveImages(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Images Test")
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	form := url.Values{}
	form.Add("image_prompt_1", "A futuristic terminal with orange glow")
	form.Add("image_prompt_2", "Abstract data visualization in blue and orange")

	req = httptest.NewRequest(http.MethodPost, "/articles/images-test/autosave/images", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	article, _ := models.GetArticleBySlug(db, "images-test")
	prompts, _ := models.GetImagePromptsByArticle(db, article.ID)

	if len(prompts) != 2 {
		t.Fatalf("expected 2 prompts, got %d", len(prompts))
	}

	var prompt1, prompt2 string
	for _, p := range prompts {
		if p.Order == 1 {
			prompt1 = p.Prompt
		} else if p.Order == 2 {
			prompt2 = p.Prompt
		}
	}

	if prompt1 != "A futuristic terminal with orange glow" {
		t.Errorf("unexpected prompt 1: %s", prompt1)
	}
	if prompt2 != "Abstract data visualization in blue and orange" {
		t.Errorf("unexpected prompt 2: %s", prompt2)
	}
}

func TestMarkReady(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)
	r := setupArticleRouter(db, researchDir)

	createForm := url.Values{}
	createForm.Add("title", "Ready Test")
	req := httptest.NewRequest(http.MethodPost, "/articles", strings.NewReader(createForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	article, _ := models.GetArticleBySlug(db, "ready-test")
	articlePath := filepath.Join(researchDir, article.ResearchPath)

	os.WriteFile(filepath.Join(articlePath, "wip", "twitter.md"), []byte("tweet content"), 0644)
	os.WriteFile(filepath.Join(articlePath, "wip", "linkedin.md"), []byte("linkedin content"), 0644)

	req = httptest.NewRequest(http.MethodPost, "/articles/ready-test/mark-ready", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	article, _ = models.GetArticleBySlug(db, "ready-test")
	if article.Status != models.StatusReady {
		t.Errorf("expected status ready, got %s", article.Status)
	}

	if _, err := os.Stat(filepath.Join(articlePath, "media", "twitter.md")); os.IsNotExist(err) {
		t.Error("expected twitter.md to be moved to media/")
	}
	if _, err := os.Stat(filepath.Join(articlePath, "media", "linkedin.md")); os.IsNotExist(err) {
		t.Error("expected linkedin.md to be moved to media/")
	}
	if _, err := os.Stat(filepath.Join(articlePath, "wip", "twitter.md")); !os.IsNotExist(err) {
		t.Error("expected twitter.md to be removed from wip/")
	}
}

func TestMarkReadyNotFound(t *testing.T) {
	db, cleanup := setupArticleTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	r := setupArticleRouter(db, tmpDir)

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/mark-ready", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status %d, got %d", http.StatusNotFound, w.Code)
	}
}
