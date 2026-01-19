package handlers

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

type ScheduleHandler struct {
	db *sql.DB
}

func NewScheduleHandler(db *sql.DB) *ScheduleHandler {
	return &ScheduleHandler{db: db}
}

func (h *ScheduleHandler) Schedule(c *gin.Context) {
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

	dateStr := c.PostForm("scheduled_date")
	if dateStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Scheduled date is required"})
		return
	}

	scheduledAt, err := time.ParseInLocation("2006-01-02", dateStr, time.Local)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid date format. Use YYYY-MM-DD"})
		return
	}

	article.ScheduledAt = &scheduledAt
	article.UpdatedAt = time.Now()

	if err := models.UpdateArticle(h.db, article); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update schedule"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":       "scheduled",
		"scheduled_at": scheduledAt.Format("2006-01-02"),
	})
}

func (h *ScheduleHandler) ClearSchedule(c *gin.Context) {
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

	article.ScheduledAt = nil
	article.UpdatedAt = time.Now()

	if err := models.UpdateArticle(h.db, article); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to clear schedule"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "cleared",
	})
}
