package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
	"inkrunner/internal/prompts"
)

type PromptsHandler struct {
	db          *sql.DB
	researchDir string
	templates   *template.Template
}

func NewPromptsHandler(db *sql.DB, researchDir string, templates *template.Template) *PromptsHandler {
	return &PromptsHandler{db: db, researchDir: researchDir, templates: templates}
}

func (h *PromptsHandler) GeneratePrompts(c *gin.Context) {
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
	draftPath := filepath.Join(articlePath, "wip", "draft.md")
	contentBytes, _ := os.ReadFile(draftPath)
	content := string(contentBytes)

	if strings.TrimSpace(content) == "" {
		content = article.Title + "\n" + article.Description
	}

	result := prompts.GenerateImagePrompts(content)

	if err := models.DeleteImagePromptsByArticle(h.db, article.ID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to clear existing prompts"})
		return
	}

	prompt1 := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    result.Prompt1,
		Order:     1,
	}
	if err := models.CreateImagePrompt(h.db, prompt1); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save prompt 1"})
		return
	}

	prompt2 := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    result.Prompt2,
		Order:     2,
	}
	if err := models.CreateImagePrompt(h.db, prompt2); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save prompt 2"})
		return
	}

	if c.GetHeader("HX-Request") == "true" {
		data := map[string]any{
			"Prompts": []*models.ImagePrompt{prompt1, prompt2},
			"Slug":    slug,
		}
		h.templates.ExecuteTemplate(c.Writer, "prompts_partial", data)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"prompts": []gin.H{
			{"id": prompt1.ID, "prompt": prompt1.Prompt, "order": prompt1.Order},
			{"id": prompt2.ID, "prompt": prompt2.Prompt, "order": prompt2.Order},
		},
	})
}

func (h *PromptsHandler) UpdatePrompt(c *gin.Context) {
	slug := c.Param("slug")
	promptOrder := c.Param("order")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	promptText := strings.TrimSpace(c.PostForm("prompt"))
	if promptText == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Prompt text is required"})
		return
	}

	existingPrompts, err := models.GetImagePromptsByArticle(h.db, article.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load prompts"})
		return
	}

	var order int
	if promptOrder == "1" {
		order = 1
	} else {
		order = 2
	}

	var targetPrompt *models.ImagePrompt
	for _, p := range existingPrompts {
		if p.Order == order {
			targetPrompt = p
			break
		}
	}

	if targetPrompt == nil {
		targetPrompt = &models.ImagePrompt{
			ArticleID: article.ID,
			Prompt:    promptText,
			Order:     order,
		}
		if err := models.CreateImagePrompt(h.db, targetPrompt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create prompt"})
			return
		}
	} else {
		targetPrompt.Prompt = promptText
		if err := models.UpdateImagePrompt(h.db, targetPrompt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update prompt"})
			return
		}
	}

	if c.GetHeader("HX-Request") == "true" {
		data := map[string]any{
			"Prompt": targetPrompt,
			"Slug":   slug,
			"Saved":  true,
		}
		h.templates.ExecuteTemplate(c.Writer, "prompt_single", data)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":     targetPrompt.ID,
		"prompt": targetPrompt.Prompt,
		"order":  targetPrompt.Order,
	})
}

func (h *PromptsHandler) GetPrompts(c *gin.Context) {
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

	existingPrompts, err := models.GetImagePromptsByArticle(h.db, article.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load prompts"})
		return
	}

	if c.GetHeader("HX-Request") == "true" {
		data := map[string]any{
			"Prompts": existingPrompts,
			"Slug":    slug,
		}
		h.templates.ExecuteTemplate(c.Writer, "prompts_partial", data)
		return
	}

	var promptData []gin.H
	for _, p := range existingPrompts {
		promptData = append(promptData, gin.H{
			"id":     p.ID,
			"prompt": p.Prompt,
			"order":  p.Order,
		})
	}

	c.JSON(http.StatusOK, gin.H{"prompts": promptData})
}
