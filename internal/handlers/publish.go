package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
	"inkrunner/internal/website"
)

type PublishHandler struct {
	db          *sql.DB
	researchDir string
	templates   *template.Template
	publisher   *website.Publisher
}

func NewPublishHandler(db *sql.DB, researchDir string, templates *template.Template) *PublishHandler {
	return &PublishHandler{
		db:          db,
		researchDir: researchDir,
		templates:   templates,
		publisher:   website.NewPublisher(),
	}
}

func NewPublishHandlerWithPublisher(db *sql.DB, researchDir string, templates *template.Template, pub *website.Publisher) *PublishHandler {
	return &PublishHandler{
		db:          db,
		researchDir: researchDir,
		templates:   templates,
		publisher:   pub,
	}
}

func (h *PublishHandler) PublishWebsite(c *gin.Context) {
	slug := c.Param("slug")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	mediaPath := filepath.Join(articlePath, "media")
	wipPath := filepath.Join(articlePath, "wip")

	content := ""
	if data, err := os.ReadFile(filepath.Join(mediaPath, "medium.md")); err == nil {
		content = string(data)
	} else if data, err := os.ReadFile(filepath.Join(wipPath, "draft.md")); err == nil {
		content = string(data)
	}

	if content == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No content available to publish"})
		return
	}

	tagsContent := ""
	if data, err := os.ReadFile(filepath.Join(wipPath, fileTags)); err == nil {
		tagsContent = string(data)
	}
	tags := website.ParseTags(tagsContent)

	result, err := h.publisher.PublishToWebsite(article, content, tags)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to publish: " + err.Error()})
		return
	}

	pv, err := models.GetPlatformVersionByArticleAndPlatform(h.db, article.ID, models.PlatformWebsite)
	if err == sql.ErrNoRows {
		pv = &models.PlatformVersion{
			ArticleID: article.ID,
			Platform:  models.PlatformWebsite,
			Content:   content,
		}
		if err := models.CreatePlatformVersion(h.db, pv); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create platform version"})
			return
		}
	}

	if err := models.MarkPublished(h.db, pv.ID, result.FilePath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update publish status"})
		return
	}

	article.Status = models.StatusPublished
	if err := models.UpdateArticle(h.db, article); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update article status"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "published",
		"file_path": result.FilePath,
		"message":   "Article published to website",
	})
}
