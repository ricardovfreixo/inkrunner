package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
	"inkrunner/internal/research"
)

const (
	fileTwitter  = "twitter.md"
	fileLinkedIn = "linkedin.md"
	fileMedium   = "medium.md"
	fileTags     = "tags.txt"
)

type ArticleHandler struct {
	db          *sql.DB
	researchDir string
	templates   *template.Template
}

func NewArticleHandler(db *sql.DB, researchDir string) *ArticleHandler {
	return &ArticleHandler{db: db, researchDir: researchDir}
}

func NewArticleHandlerWithTemplates(db *sql.DB, researchDir string, templates *template.Template) *ArticleHandler {
	return &ArticleHandler{db: db, researchDir: researchDir, templates: templates}
}

func (h *ArticleHandler) NewArticle(c *gin.Context) {
	c.HTML(http.StatusOK, "article_prompt", gin.H{})
}

func (h *ArticleHandler) NewArticleManual(c *gin.Context) {
	c.HTML(http.StatusOK, "article_new", gin.H{})
}

func (h *ArticleHandler) CreateArticle(c *gin.Context) {
	title := strings.TrimSpace(c.PostForm("title"))
	description := strings.TrimSpace(c.PostForm("description"))
	initialContent := strings.TrimSpace(c.PostForm("content"))

	if title == "" {
		c.HTML(http.StatusBadRequest, "article_new", gin.H{
			"Error": "Title is required",
		})
		return
	}

	slug := truncateSlug(research.Slugify(title), 50)

	if _, exists := research.ArticleExists(h.researchDir, slug); exists {
		c.HTML(http.StatusConflict, "article_new", gin.H{
			"Error":       "An article with this slug already exists",
			"Title":       title,
			"Description": description,
			"Content":     initialContent,
		})
		return
	}

	articlePath, err := research.CreateArticleDirectory(h.researchDir, title)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "article_new", gin.H{
			"Error":       "Failed to create article directory: " + err.Error(),
			"Title":       title,
			"Description": description,
			"Content":     initialContent,
		})
		return
	}

	relPath, _ := filepath.Rel(h.researchDir, articlePath)

	article := &models.Article{
		Slug:         slug,
		Title:        title,
		Description:  description,
		Status:       models.StatusDraft,
		ResearchPath: relPath,
	}

	if err := models.CreateArticle(h.db, article); err != nil {
		os.RemoveAll(articlePath)
		c.HTML(http.StatusInternalServerError, "article_new", gin.H{
			"Error":       "Failed to create article record: " + err.Error(),
			"Title":       title,
			"Description": description,
			"Content":     initialContent,
		})
		return
	}

	if initialContent != "" {
		draftPath := filepath.Join(articlePath, "wip", "draft.md")
		if err := os.WriteFile(draftPath, []byte(initialContent), 0644); err != nil {
			c.HTML(http.StatusInternalServerError, "article_new", gin.H{
				"Error":       "Failed to write initial content: " + err.Error(),
				"Title":       title,
				"Description": description,
				"Content":     initialContent,
			})
			return
		}
	}

	manifest, err := research.BuildArticleManifest(articlePath, title, article.CreatedAt)
	if err == nil {
		research.WriteArticleManifest(articlePath, *manifest)
	}

	research.RebuildRootManifest(h.researchDir)

	c.Redirect(http.StatusFound, "/articles/"+slug+"/edit")
}

type PlatformStatusData struct {
	HasContent  bool
	CopiedAt    *time.Time
	PublishedAt *time.Time
	ExternalURL string
}

func (h *ArticleHandler) EditArticle(c *gin.Context) {
	slug := c.Param("slug")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.HTML(http.StatusNotFound, "error", gin.H{
			"Error": "Article not found",
		})
		return
	}
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error", gin.H{
			"Error": "Failed to load article: " + err.Error(),
		})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	wipPath := filepath.Join(articlePath, "wip")
	mediaPath := filepath.Join(articlePath, "media")

	content, _ := os.ReadFile(filepath.Join(wipPath, "draft.md"))
	tags, _ := os.ReadFile(filepath.Join(wipPath, fileTags))

	twitterContent := h.loadPlatformContent(wipPath, mediaPath, fileTwitter)
	linkedInContent := h.loadPlatformContent(wipPath, mediaPath, fileLinkedIn)
	mediumContent := h.loadPlatformContent(wipPath, mediaPath, fileMedium)

	imagePrompts, _ := models.GetImagePromptsByArticle(h.db, article.ID)
	var imagePrompt1, imagePrompt2, imagePath1, imagePath2 string
	for _, ip := range imagePrompts {
		if ip.Order == 1 {
			imagePrompt1 = ip.Prompt
			imagePath1 = ip.ImagePath
		} else if ip.Order == 2 {
			imagePrompt2 = ip.Prompt
			imagePath2 = ip.ImagePath
		}
	}

	platformStatuses := h.loadPlatformStatuses(article.ID)

	data := map[string]any{
		"Article":         article,
		"Content":         string(content),
		"Tags":            string(tags),
		"TwitterContent":  twitterContent,
		"LinkedInContent": linkedInContent,
		"MediumContent":   mediumContent,
		"ImagePrompt1":    imagePrompt1,
		"ImagePrompt2":    imagePrompt2,
		"ImagePath1":      imagePath1,
		"ImagePath2":      imagePath2,
		"TwitterStatus":   platformStatuses[models.PlatformTwitter],
		"LinkedInStatus":  platformStatuses[models.PlatformLinkedIn],
		"MediumStatus":    platformStatuses[models.PlatformMedium],
		"WebsiteStatus":   platformStatuses[models.PlatformWebsite],
	}

	if h.templates != nil {
		c.Status(http.StatusOK)
		h.templates.ExecuteTemplate(c.Writer, "editor", data)
		return
	}

	c.HTML(http.StatusOK, "editor", data)
}

func (h *ArticleHandler) loadPlatformStatuses(articleID int64) map[models.Platform]PlatformStatusData {
	statuses := map[models.Platform]PlatformStatusData{
		models.PlatformTwitter:  {},
		models.PlatformLinkedIn: {},
		models.PlatformMedium:   {},
		models.PlatformWebsite:  {},
	}

	versions, err := models.GetPlatformVersionsByArticle(h.db, articleID)
	if err != nil {
		return statuses
	}

	for _, v := range versions {
		statuses[v.Platform] = PlatformStatusData{
			HasContent:  v.Content != "",
			CopiedAt:    v.CopiedAt,
			PublishedAt: v.PublishedAt,
			ExternalURL: v.ExternalURL,
		}
	}

	return statuses
}

func (h *ArticleHandler) loadPlatformContent(wipPath, mediaPath, filename string) string {
	if content, err := os.ReadFile(filepath.Join(mediaPath, filename)); err == nil {
		return string(content)
	}
	if content, err := os.ReadFile(filepath.Join(wipPath, filename)); err == nil {
		return string(content)
	}
	return ""
}

func (h *ArticleHandler) UpdateArticle(c *gin.Context) {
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

	title := strings.TrimSpace(c.PostForm("title"))
	description := strings.TrimSpace(c.PostForm("description"))
	status := strings.TrimSpace(c.PostForm("status"))
	content := c.PostForm("content")

	if title == "" {
		c.HTML(http.StatusBadRequest, "editor", gin.H{
			"Article": article,
			"Content": content,
			"Error":   "Title is required",
		})
		return
	}

	article.Title = title
	article.Description = description
	if status != "" {
		article.Status = models.ArticleStatus(status)
	}
	article.UpdatedAt = time.Now()

	if err := models.UpdateArticle(h.db, article); err != nil {
		c.HTML(http.StatusInternalServerError, "editor", gin.H{
			"Article": article,
			"Content": content,
			"Error":   "Failed to update article: " + err.Error(),
		})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	draftPath := filepath.Join(articlePath, "wip", "draft.md")
	if err := os.WriteFile(draftPath, []byte(content), 0644); err != nil {
		c.HTML(http.StatusInternalServerError, "editor", gin.H{
			"Article": article,
			"Content": content,
			"Error":   "Failed to save content: " + err.Error(),
		})
		return
	}

	manifest, err := research.BuildArticleManifest(articlePath, title, article.CreatedAt)
	if err == nil {
		manifest.Status = research.ArticleStatus(article.Status)
		research.WriteArticleManifest(articlePath, *manifest)
	}

	research.RebuildRootManifest(h.researchDir)

	c.Redirect(http.StatusFound, "/articles/"+slug+"/edit")
}

func (h *ArticleHandler) DeleteArticle(c *gin.Context) {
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

	article.Status = models.ArticleStatus("archived")
	article.UpdatedAt = time.Now()
	if err := models.UpdateArticle(h.db, article); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to archive article"})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	manifest, err := research.ParseArticleManifest(articlePath)
	if err == nil && manifest != nil {
		manifest.Status = research.ArticleStatus("archived")
		research.WriteArticleManifest(articlePath, *manifest)
	}

	research.RebuildRootManifest(h.researchDir)

	c.Redirect(http.StatusFound, "/articles")
}

func (h *ArticleHandler) ListArticles(c *gin.Context) {
	articles, err := models.ListArticles(h.db)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "error", gin.H{
			"Error": "Failed to list articles: " + err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "articles", gin.H{
		"Articles": articles,
	})
}

func truncateSlug(slug string, maxLen int) string {
	if len(slug) <= maxLen {
		return slug
	}
	slug = slug[:maxLen]
	if idx := strings.LastIndex(slug, "-"); idx > 0 {
		slug = slug[:idx]
	}
	return strings.TrimSuffix(slug, "-")
}

func (h *ArticleHandler) Autosave(c *gin.Context) {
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

	title := strings.TrimSpace(c.PostForm("title"))
	description := strings.TrimSpace(c.PostForm("description"))
	tags := strings.TrimSpace(c.PostForm("tags"))
	content := c.PostForm("content")

	if title != "" {
		article.Title = title
	}
	article.Description = description
	article.UpdatedAt = time.Now()

	if err := models.UpdateArticle(h.db, article); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save article"})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	wipPath := filepath.Join(articlePath, "wip")

	if content != "" {
		if err := os.WriteFile(filepath.Join(wipPath, "draft.md"), []byte(content), 0644); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save content"})
			return
		}
	}

	if tags != "" {
		os.WriteFile(filepath.Join(wipPath, fileTags), []byte(tags), 0644)
	}

	manifest, err := research.BuildArticleManifest(articlePath, article.Title, article.CreatedAt)
	if err == nil {
		manifest.Status = research.ArticleStatus(article.Status)
		research.WriteArticleManifest(articlePath, *manifest)
	}

	c.JSON(http.StatusOK, gin.H{"status": "saved"})
}

func (h *ArticleHandler) AutosaveTwitter(c *gin.Context) {
	h.autosavePlatform(c, fileTwitter, "twitter_content")
}

func (h *ArticleHandler) AutosaveLinkedIn(c *gin.Context) {
	h.autosavePlatform(c, fileLinkedIn, "linkedin_content")
}

func (h *ArticleHandler) AutosaveMedium(c *gin.Context) {
	h.autosavePlatform(c, fileMedium, "medium_content")
}

func (h *ArticleHandler) autosavePlatform(c *gin.Context, filename, formField string) {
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

	content := c.PostForm(formField)

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	wipPath := filepath.Join(articlePath, "wip")

	if err := os.WriteFile(filepath.Join(wipPath, filename), []byte(content), 0644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save content"})
		return
	}

	article.UpdatedAt = time.Now()
	models.UpdateArticle(h.db, article)

	manifest, _ := research.BuildArticleManifest(articlePath, article.Title, article.CreatedAt)
	if manifest != nil {
		manifest.Status = research.ArticleStatus(article.Status)
		research.WriteArticleManifest(articlePath, *manifest)
	}

	c.JSON(http.StatusOK, gin.H{"status": "saved"})
}

func (h *ArticleHandler) AutosaveImages(c *gin.Context) {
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

	prompt1 := c.PostForm("image_prompt_1")
	prompt2 := c.PostForm("image_prompt_2")

	models.DeleteImagePromptsByArticle(h.db, article.ID)

	if prompt1 != "" {
		models.CreateImagePrompt(h.db, &models.ImagePrompt{
			ArticleID: article.ID,
			Prompt:    prompt1,
			Order:     1,
		})
	}
	if prompt2 != "" {
		models.CreateImagePrompt(h.db, &models.ImagePrompt{
			ArticleID: article.ID,
			Prompt:    prompt2,
			Order:     2,
		})
	}

	article.UpdatedAt = time.Now()
	models.UpdateArticle(h.db, article)

	c.JSON(http.StatusOK, gin.H{"status": "saved"})
}

func (h *ArticleHandler) MarkReady(c *gin.Context) {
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

	article.Status = models.StatusReady
	article.UpdatedAt = time.Now()

	if err := models.UpdateArticle(h.db, article); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update status"})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	wipPath := filepath.Join(articlePath, "wip")
	mediaPath := filepath.Join(articlePath, "media")

	platformFiles := []string{fileTwitter, fileLinkedIn, fileMedium}
	for _, f := range platformFiles {
		src := filepath.Join(wipPath, f)
		if _, err := os.Stat(src); err == nil {
			dst := filepath.Join(mediaPath, f)
			os.Rename(src, dst)
		}
	}

	manifest, _ := research.BuildArticleManifest(articlePath, article.Title, article.CreatedAt)
	if manifest != nil {
		manifest.Status = research.StatusReview
		research.WriteArticleManifest(articlePath, *manifest)
	}
	research.RebuildRootManifest(h.researchDir)

	c.Redirect(http.StatusFound, "/articles/"+slug+"/edit")
}
