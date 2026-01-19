package seed

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"strings"

	"inkrunner/internal/models"
	"inkrunner/internal/research"
)

type Result struct {
	ArticlesImported int
	VersionsImported int
	Skipped          int
}

func FromResearch(db *sql.DB, researchDir string) (*Result, error) {
	count, err := countArticles(db)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		log.Printf("Database already has %d articles, skipping seed", count)
		return &Result{Skipped: count}, nil
	}

	articles, err := research.ScanResearchDirectory(researchDir)
	if err != nil {
		return nil, err
	}

	result := &Result{}
	for _, scanned := range articles {
		article, versions, err := importArticle(db, researchDir, scanned)
		if err != nil {
			log.Printf("Error importing %s: %v", scanned.Slug, err)
			continue
		}
		if article != nil {
			result.ArticlesImported++
			result.VersionsImported += versions
		}
	}

	log.Printf("Seeded %d articles with %d platform versions", result.ArticlesImported, result.VersionsImported)
	return result, nil
}

func countArticles(db *sql.DB) (int, error) {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM articles").Scan(&count)
	return count, err
}

func importArticle(db *sql.DB, researchDir string, scanned research.ScannedArticle) (*models.Article, int, error) {
	manifest, err := research.ParseArticleManifest(scanned.Path)
	if err != nil {
		return nil, 0, err
	}

	status := mapResearchStatus(research.StatusResearch)
	if manifest != nil {
		status = mapResearchStatus(manifest.Status)
	}

	relPath, _ := filepath.Rel(researchDir, scanned.Path)

	article := &models.Article{
		Slug:         scanned.Slug,
		Title:        scanned.Title,
		Status:       status,
		ResearchPath: relPath,
	}
	article.CreatedAt = scanned.CreatedAt
	article.UpdatedAt = scanned.CreatedAt

	res, err := db.Exec(`
		INSERT INTO articles (slug, title, description, status, created_at, updated_at, research_path)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, article.Slug, article.Title, article.Description, article.Status, article.CreatedAt, article.UpdatedAt, article.ResearchPath)
	if err != nil {
		return nil, 0, err
	}
	article.ID, _ = res.LastInsertId()

	versionsCount := importPlatformVersions(db, article.ID, scanned.Path)
	generateImagePrompts(db, article.ID, article.Title)

	return article, versionsCount, nil
}

func mapResearchStatus(s research.ArticleStatus) models.ArticleStatus {
	switch s {
	case research.StatusPublished:
		return models.StatusPublished
	case research.StatusReview:
		return models.StatusReady
	default:
		return models.StatusDraft
	}
}

func importPlatformVersions(db *sql.DB, articleID int64, articlePath string) int {
	mediaDir := filepath.Join(articlePath, "media")
	wipDir := filepath.Join(articlePath, "wip")

	platforms := map[models.Platform][]string{
		models.PlatformTwitter:  {"twitter.md", "twitter-thread.md"},
		models.PlatformLinkedIn: {"linkedin.md", "linkedin-post.md"},
		models.PlatformMedium:   {"medium.md", "medium-article.md"},
		models.PlatformWebsite:  {"website.md", "website-article.md"},
	}

	count := 0
	for platform, filenames := range platforms {
		content := findAndReadPlatformFile(mediaDir, wipDir, filenames)
		if content == "" {
			continue
		}

		pv := &models.PlatformVersion{
			ArticleID: articleID,
			Platform:  platform,
			Content:   content,
		}
		if err := models.CreatePlatformVersion(db, pv); err != nil {
			log.Printf("Error creating platform version for %s: %v", platform, err)
			continue
		}
		count++
	}

	return count
}

func findAndReadPlatformFile(mediaDir, wipDir string, filenames []string) string {
	for _, dir := range []string{mediaDir, wipDir} {
		for _, filename := range filenames {
			path := filepath.Join(dir, filename)
			content, err := os.ReadFile(path)
			if err == nil && len(content) > 0 {
				return strings.TrimSpace(string(content))
			}
		}
	}
	return ""
}

func generateImagePrompts(db *sql.DB, articleID int64, title string) {
	existing, err := models.GetImagePromptsByArticle(db, articleID)
	if err != nil {
		log.Printf("Error checking existing prompts for article %d: %v", articleID, err)
		return
	}
	if len(existing) > 0 {
		return
	}

	prompt1 := &models.ImagePrompt{
		ArticleID: articleID,
		Prompt:    "Hero illustration for article: " + title + " - technical, modern, dark theme",
		Order:     1,
	}
	if err := models.CreateImagePrompt(db, prompt1); err != nil {
		log.Printf("Error creating prompt 1 for article %d: %v", articleID, err)
	}

	prompt2 := &models.ImagePrompt{
		ArticleID: articleID,
		Prompt:    "Supporting diagram for: " + title + " - clean, minimal, infographic style",
		Order:     2,
	}
	if err := models.CreateImagePrompt(db, prompt2); err != nil {
		log.Printf("Error creating prompt 2 for article %d: %v", articleID, err)
	}
}
