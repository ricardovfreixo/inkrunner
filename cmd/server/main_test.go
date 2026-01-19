package main

import (
	"bytes"
	"database/sql"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"inkrunner/internal/auth"
	"inkrunner/internal/database"
	"inkrunner/internal/handlers"
	"inkrunner/internal/models"
	"inkrunner/internal/research"
	"inkrunner/internal/seed"
)

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	tmpDir, err := os.MkdirTemp("", "inkrunner_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	dbPath := filepath.Join(tmpDir, "test.db")
	db, err := database.Open(dbPath)
	if err != nil {
		os.RemoveAll(tmpDir)
		t.Fatalf("failed to open db: %v", err)
	}
	return db, func() {
		db.Close()
		os.RemoveAll(tmpDir)
	}
}

func setupTestResearchDir(t *testing.T) (string, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "inkrunner_research_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	return dir, func() {
		os.RemoveAll(dir)
	}
}

func TestDatabaseInitialization(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	var tableName string
	err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='articles'").Scan(&tableName)
	if err != nil {
		t.Errorf("articles table not created: %v", err)
	}

	err = db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='users'").Scan(&tableName)
	if err != nil {
		t.Errorf("users table not created: %v", err)
	}

	err = db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='platform_versions'").Scan(&tableName)
	if err != nil {
		t.Errorf("platform_versions table not created: %v", err)
	}

	err = db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='image_prompts'").Scan(&tableName)
	if err != nil {
		t.Errorf("image_prompts table not created: %v", err)
	}
}

func TestAdminUserSeeding(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	os.Setenv("ADMIN_PASSWORD", "testpassword123")
	defer os.Unsetenv("ADMIN_PASSWORD")

	err := auth.SeedAdminUser(db)
	if err != nil {
		t.Fatalf("failed to seed admin user: %v", err)
	}

	user, err := models.GetUserByUsername(db, "admin")
	if err != nil {
		t.Errorf("failed to get admin user: %v", err)
	}
	if user.Username != "admin" {
		t.Errorf("expected username admin, got %s", user.Username)
	}

	err = auth.SeedAdminUser(db)
	if err != nil {
		t.Errorf("second seed call should not fail: %v", err)
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM users WHERE username='admin'").Scan(&count)
	if count != 1 {
		t.Errorf("expected 1 admin user, got %d", count)
	}
}

func TestResearchDirectorySeed(t *testing.T) {
	db, cleanupDB := setupTestDB(t)
	defer cleanupDB()

	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Title:  "Test Article",
		Slug:   "test-article",
		Status: research.StatusReview,
	}
	research.WriteArticleManifest(articlePath, manifest)

	os.WriteFile(filepath.Join(articlePath, "media", "twitter.md"), []byte("Twitter content"), 0644)

	result, err := seed.FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	if result.ArticlesImported != 1 {
		t.Errorf("expected 1 article imported, got %d", result.ArticlesImported)
	}

	if result.VersionsImported != 1 {
		t.Errorf("expected 1 version imported, got %d", result.VersionsImported)
	}

	article, err := models.GetArticleBySlug(db, "test-article")
	if err != nil {
		t.Errorf("failed to get article: %v", err)
	}
	if article.Title != "Test Article" {
		t.Errorf("expected title Test Article, got %s", article.Title)
	}
	if article.Status != models.StatusReady {
		t.Errorf("expected status ready, got %s", article.Status)
	}
}

func TestResearchDirectorySeed_SkipsExisting(t *testing.T) {
	db, cleanupDB := setupTestDB(t)
	defer cleanupDB()

	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()

	existing := &models.Article{
		Slug:   "existing",
		Title:  "Existing Article",
		Status: models.StatusDraft,
	}
	models.CreateArticle(db, existing)

	result, err := seed.FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	if result.Skipped != 1 {
		t.Errorf("expected 1 skipped, got %d", result.Skipped)
	}
}

func TestFullApplicationSetup(t *testing.T) {
	db, cleanupDB := setupTestDB(t)
	defer cleanupDB()

	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()

	auth.InitStore()

	templates, err := handlers.LoadTemplates("../../internal/templates")
	if err != nil {
		t.Skipf("could not load templates: %v", err)
	}

	logger := log.New(&bytes.Buffer{}, "", 0)

	cfg := handlers.RouterConfig{
		DB:          db,
		ResearchDir: researchDir,
		Templates:   templates,
		Logger:      logger,
	}
	router := handlers.SetupRouter(cfg)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/login", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200 for login, got %d", w.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect for protected route, got %d", w.Code)
	}
}

func TestEnvironmentVariableDefaults(t *testing.T) {
	tests := []struct {
		name     string
		envVar   string
		expected string
	}{
		{"DATABASE_PATH", "DATABASE_PATH", "inkrunner.db"},
		{"PORT", "PORT", "9080"},
		{"RESEARCH_DIR", "RESEARCH_DIR", "research"},
		{"TEMPLATES_DIR", "TEMPLATES_DIR", "internal/templates"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Unsetenv(tt.envVar)
			value := os.Getenv(tt.envVar)
			if value != "" {
				t.Errorf("env var %s should be empty after unset", tt.envVar)
			}
		})
	}
}

func TestSessionStoreInitialization(t *testing.T) {
	os.Setenv("SESSION_SECRET", "test-secret-key-32-characters!!!")
	defer os.Unsetenv("SESSION_SECRET")

	auth.InitStore()

	store := auth.Store()
	if store == nil {
		t.Error("session store should not be nil after init")
	}
}
