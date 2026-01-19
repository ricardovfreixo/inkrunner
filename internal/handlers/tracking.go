package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

type TrackingHandler struct {
	db *sql.DB
}

func NewTrackingHandler(db *sql.DB) *TrackingHandler {
	return &TrackingHandler{db: db}
}

func (h *TrackingHandler) MarkPublished(c *gin.Context) {
	slug := c.Param("slug")
	platformStr := c.Param("platform")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	platform := models.Platform(platformStr)
	if !isValidPlatform(platform) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid platform"})
		return
	}

	externalURL := strings.TrimSpace(c.PostForm("external_url"))

	pv, err := models.GetPlatformVersionByArticleAndPlatform(h.db, article.ID, platform)
	if err == sql.ErrNoRows {
		pv = &models.PlatformVersion{
			ArticleID: article.ID,
			Platform:  platform,
		}
		if err := models.CreatePlatformVersion(h.db, pv); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create platform version"})
			return
		}
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load platform version"})
		return
	}

	if err := models.MarkPublished(h.db, pv.ID, externalURL); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark as published"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "published",
		"published_at": time.Now().Format(time.RFC3339),
		"external_url": externalURL,
	})
}

func (h *TrackingHandler) MarkCopied(c *gin.Context) {
	slug := c.Param("slug")
	platformStr := c.Param("platform")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	platform := models.Platform(platformStr)
	if !isValidPlatform(platform) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid platform"})
		return
	}

	pv, err := models.GetPlatformVersionByArticleAndPlatform(h.db, article.ID, platform)
	if err == sql.ErrNoRows {
		pv = &models.PlatformVersion{
			ArticleID: article.ID,
			Platform:  platform,
		}
		if err := models.CreatePlatformVersion(h.db, pv); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create platform version"})
			return
		}
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load platform version"})
		return
	}

	if err := models.MarkCopied(h.db, pv.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to mark as copied"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":    "copied",
		"copied_at": time.Now().Format(time.RFC3339),
	})
}

func (h *TrackingHandler) GetPlatformStatus(c *gin.Context) {
	slug := c.Param("slug")
	platformStr := c.Param("platform")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	platform := models.Platform(platformStr)
	if !isValidPlatform(platform) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid platform"})
		return
	}

	pv, err := models.GetPlatformVersionByArticleAndPlatform(h.db, article.ID, platform)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusOK, gin.H{
			"has_content":  false,
			"copied_at":    nil,
			"published_at": nil,
			"external_url": "",
		})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load platform version"})
		return
	}

	var copiedAt, publishedAt *string
	if pv.CopiedAt != nil {
		t := pv.CopiedAt.Format(time.RFC3339)
		copiedAt = &t
	}
	if pv.PublishedAt != nil {
		t := pv.PublishedAt.Format(time.RFC3339)
		publishedAt = &t
	}

	c.JSON(http.StatusOK, gin.H{
		"has_content":  pv.Content != "",
		"copied_at":    copiedAt,
		"published_at": publishedAt,
		"external_url": pv.ExternalURL,
	})
}

func isValidPlatform(p models.Platform) bool {
	switch p {
	case models.PlatformTwitter, models.PlatformLinkedIn, models.PlatformMedium, models.PlatformWebsite:
		return true
	}
	return false
}
