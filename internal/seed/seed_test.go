package seed

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"inkrunner/internal/models"
	"inkrunner/internal/research"

	_ "modernc.org/sqlite"
)

func TestFromResearch_EmptyResearchDir(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")
	os.MkdirAll(researchDir, 0755)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 0 {
		t.Errorf("Expected 0 articles imported, got %d", result.ArticlesImported)
	}
}

func TestFromResearch_SingleArticle(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 1 {
		t.Errorf("Expected 1 article imported, got %d", result.ArticlesImported)
	}

	articles, _ := models.ListArticles(db)
	if len(articles) != 1 {
		t.Fatalf("Expected 1 article in db, got %d", len(articles))
	}

	if articles[0].Slug != "test-article" {
		t.Errorf("Expected slug 'test-article', got %s", articles[0].Slug)
	}
	if articles[0].Title != "Test Article" {
		t.Errorf("Expected title 'Test Article', got %s", articles[0].Title)
	}
	if articles[0].Status != models.StatusDraft {
		t.Errorf("Expected status 'draft', got %s", articles[0].Status)
	}
}

func TestFromResearch_WithPlatformVersions(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusReview,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	os.WriteFile(filepath.Join(articlePath, "media", "twitter.md"), []byte("Tweet content here"), 0644)
	os.WriteFile(filepath.Join(articlePath, "media", "linkedin.md"), []byte("LinkedIn post content"), 0644)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 1 {
		t.Errorf("Expected 1 article imported, got %d", result.ArticlesImported)
	}
	if result.VersionsImported != 2 {
		t.Errorf("Expected 2 versions imported, got %d", result.VersionsImported)
	}

	articles, _ := models.ListArticles(db)
	if len(articles) != 1 {
		t.Fatalf("Expected 1 article, got %d", len(articles))
	}

	if articles[0].Status != models.StatusReady {
		t.Errorf("Expected status 'ready' (from review), got %s", articles[0].Status)
	}

	versions, _ := models.GetPlatformVersionsByArticle(db, articles[0].ID)
	if len(versions) != 2 {
		t.Errorf("Expected 2 platform versions, got %d", len(versions))
	}

	platforms := make(map[models.Platform]string)
	for _, v := range versions {
		platforms[v.Platform] = v.Content
	}

	if platforms[models.PlatformTwitter] != "Tweet content here" {
		t.Errorf("Twitter content mismatch: %s", platforms[models.PlatformTwitter])
	}
	if platforms[models.PlatformLinkedIn] != "LinkedIn post content" {
		t.Errorf("LinkedIn content mismatch: %s", platforms[models.PlatformLinkedIn])
	}
}

func TestFromResearch_AlternateFilenames(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	os.WriteFile(filepath.Join(articlePath, "media", "twitter-thread.md"), []byte("Alt twitter"), 0644)
	os.WriteFile(filepath.Join(articlePath, "media", "linkedin-post.md"), []byte("Alt linkedin"), 0644)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.VersionsImported != 2 {
		t.Errorf("Expected 2 versions imported, got %d", result.VersionsImported)
	}
}

func TestFromResearch_WipFallback(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	os.WriteFile(filepath.Join(articlePath, "wip", "twitter.md"), []byte("WIP twitter"), 0644)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.VersionsImported != 1 {
		t.Errorf("Expected 1 version imported from wip, got %d", result.VersionsImported)
	}

	articles, _ := models.ListArticles(db)
	versions, _ := models.GetPlatformVersionsByArticle(db, articles[0].ID)

	if len(versions) != 1 || versions[0].Content != "WIP twitter" {
		t.Errorf("Expected wip twitter content, got %v", versions)
	}
}

func TestFromResearch_MediaTakesPrecedence(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	os.WriteFile(filepath.Join(articlePath, "wip", "twitter.md"), []byte("WIP version"), 0644)
	os.WriteFile(filepath.Join(articlePath, "media", "twitter.md"), []byte("Media version"), 0644)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	articles, _ := models.ListArticles(db)
	versions, _ := models.GetPlatformVersionsByArticle(db, articles[0].ID)

	if len(versions) != 1 || versions[0].Content != "Media version" {
		t.Errorf("Expected media content to take precedence, got %s", versions[0].Content)
	}

	if result.VersionsImported != 1 {
		t.Errorf("Expected 1 version, got %d", result.VersionsImported)
	}
}

func TestFromResearch_SkipsNonEmptyDB(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	existing := &models.Article{
		Slug:  "existing",
		Title: "Existing Article",
	}
	models.CreateArticle(db, existing)

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "new-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "new-article",
		Title:     "New Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 0 {
		t.Errorf("Expected 0 articles imported, got %d", result.ArticlesImported)
	}
	if result.Skipped != 1 {
		t.Errorf("Expected 1 skipped, got %d", result.Skipped)
	}

	articles, _ := models.ListArticles(db)
	if len(articles) != 1 {
		t.Errorf("Expected 1 article (original), got %d", len(articles))
	}
}

func TestFromResearch_MultipleArticles(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	slugs := []string{"article-one", "article-two", "article-three"}
	for i, slug := range slugs {
		articlePath := filepath.Join(researchDir, "2026", "01", "1"+string('0'+rune(i)), slug)
		os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
		os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
		os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

		manifest := research.ArticleManifest{
			Slug:      slug,
			Title:     "Article " + string('1'+rune(i)),
			Status:    research.StatusDrafting,
			CreatedAt: time.Now(),
		}
		research.WriteArticleManifest(articlePath, manifest)
	}

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 3 {
		t.Errorf("Expected 3 articles imported, got %d", result.ArticlesImported)
	}

	articles, _ := models.ListArticles(db)
	if len(articles) != 3 {
		t.Errorf("Expected 3 articles, got %d", len(articles))
	}
}

func TestFromResearch_StatusMapping(t *testing.T) {
	tests := []struct {
		researchStatus research.ArticleStatus
		expectedStatus models.ArticleStatus
	}{
		{research.StatusResearch, models.StatusDraft},
		{research.StatusDrafting, models.StatusDraft},
		{research.StatusReview, models.StatusReady},
		{research.StatusPublished, models.StatusPublished},
	}

	for _, tc := range tests {
		t.Run(string(tc.researchStatus), func(t *testing.T) {
			db, cleanup := setupTestDB(t)
			defer cleanup()

			tmpDir := t.TempDir()
			researchDir := filepath.Join(tmpDir, "research")

			articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
			os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
			os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
			os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

			manifest := research.ArticleManifest{
				Slug:      "test-article",
				Title:     "Test Article",
				Status:    tc.researchStatus,
				CreatedAt: time.Now(),
			}
			research.WriteArticleManifest(articlePath, manifest)

			FromResearch(db, researchDir)

			articles, _ := models.ListArticles(db)
			if len(articles) != 1 {
				t.Fatalf("Expected 1 article, got %d", len(articles))
			}

			if articles[0].Status != tc.expectedStatus {
				t.Errorf("Expected status %s, got %s", tc.expectedStatus, articles[0].Status)
			}
		})
	}
}

func TestFromResearch_ResearchPathSet(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	FromResearch(db, researchDir)

	articles, _ := models.ListArticles(db)
	if articles[0].ResearchPath != "2026/01/19/test-article" {
		t.Errorf("Expected research path '2026/01/19/test-article', got %s", articles[0].ResearchPath)
	}
}

func TestFromResearch_NoManifest(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 1 {
		t.Errorf("Expected 1 article imported (using defaults), got %d", result.ArticlesImported)
	}

	articles, _ := models.ListArticles(db)
	if articles[0].Title != "Test Article" {
		t.Errorf("Expected deslugified title 'Test Article', got %s", articles[0].Title)
	}
	if articles[0].Status != models.StatusDraft {
		t.Errorf("Expected default status 'draft', got %s", articles[0].Status)
	}
}

func TestFromResearch_GeneratesImagePrompts(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Building REST APIs in Go",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	result, err := FromResearch(db, researchDir)
	if err != nil {
		t.Fatalf("FromResearch error: %v", err)
	}

	if result.ArticlesImported != 1 {
		t.Errorf("Expected 1 article imported, got %d", result.ArticlesImported)
	}

	articles, _ := models.ListArticles(db)
	prompts, err := models.GetImagePromptsByArticle(db, articles[0].ID)
	if err != nil {
		t.Fatalf("Error getting prompts: %v", err)
	}

	if len(prompts) != 2 {
		t.Fatalf("Expected 2 image prompts, got %d", len(prompts))
	}

	if prompts[0].Order != 1 {
		t.Errorf("Expected first prompt order 1, got %d", prompts[0].Order)
	}
	if prompts[1].Order != 2 {
		t.Errorf("Expected second prompt order 2, got %d", prompts[1].Order)
	}

	expectedPrompt1 := "Hero illustration for article: Building REST APIs in Go - technical, modern, dark theme"
	if prompts[0].Prompt != expectedPrompt1 {
		t.Errorf("Expected prompt 1 to be %q, got %q", expectedPrompt1, prompts[0].Prompt)
	}

	expectedPrompt2 := "Supporting diagram for: Building REST APIs in Go - clean, minimal, infographic style"
	if prompts[1].Prompt != expectedPrompt2 {
		t.Errorf("Expected prompt 2 to be %q, got %q", expectedPrompt2, prompts[1].Prompt)
	}
}

func TestFromResearch_DoesNotDuplicatePrompts(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpDir := t.TempDir()
	researchDir := filepath.Join(tmpDir, "research")

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	manifest := research.ArticleManifest{
		Slug:      "test-article",
		Title:     "Test Article",
		Status:    research.StatusDrafting,
		CreatedAt: time.Now(),
	}
	research.WriteArticleManifest(articlePath, manifest)

	FromResearch(db, researchDir)

	articles, _ := models.ListArticles(db)
	existingPrompt := &models.ImagePrompt{
		ArticleID: articles[0].ID,
		Prompt:    "Custom prompt already exists",
		Order:     3,
	}
	models.CreateImagePrompt(db, existingPrompt)

	prompts, _ := models.GetImagePromptsByArticle(db, articles[0].ID)
	promptCountAfterFirst := len(prompts)

	generateImagePrompts(db, articles[0].ID, "Test Article")

	prompts, _ = models.GetImagePromptsByArticle(db, articles[0].ID)
	if len(prompts) != promptCountAfterFirst {
		t.Errorf("Expected %d prompts (no duplicates), got %d", promptCountAfterFirst, len(prompts))
	}
}

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	tmpFile := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", tmpFile)
	if err != nil {
		t.Fatalf("Failed to open test db: %v", err)
	}

	_, _ = db.Exec("PRAGMA foreign_keys = ON")

	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS articles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		slug TEXT UNIQUE NOT NULL,
		title TEXT NOT NULL,
		description TEXT DEFAULT '',
		status TEXT DEFAULT 'draft',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		research_path TEXT DEFAULT '',
		scheduled_at DATETIME
	);

	CREATE TABLE IF NOT EXISTS platform_versions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		article_id INTEGER NOT NULL,
		platform TEXT NOT NULL,
		content TEXT DEFAULT '',
		copied_at DATETIME,
		published_at DATETIME,
		external_url TEXT DEFAULT '',
		FOREIGN KEY (article_id) REFERENCES articles(id) ON DELETE CASCADE,
		UNIQUE(article_id, platform)
	);

	CREATE TABLE IF NOT EXISTS image_prompts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		article_id INTEGER NOT NULL,
		prompt TEXT NOT NULL,
		"order" INTEGER NOT NULL,
		image_path TEXT,
		FOREIGN KEY (article_id) REFERENCES articles(id) ON DELETE CASCADE
	);
	`
	if _, err := db.Exec(schema); err != nil {
		t.Fatalf("Failed to create schema: %v", err)
	}

	return db, func() { db.Close() }
}
