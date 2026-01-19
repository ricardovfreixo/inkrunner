package handlers

import (
	"bytes"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"inkrunner/internal/models"
)

type PreviewHandler struct {
	db *sql.DB
	md goldmark.Markdown
}

func NewPreviewHandler(db *sql.DB) *PreviewHandler {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			extension.Typographer,
			highlighting.NewHighlighting(
				highlighting.WithStyle("monokai"),
				highlighting.WithFormatOptions(),
			),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
		),
		goldmark.WithRendererOptions(
			html.WithHardWraps(),
			html.WithXHTML(),
			html.WithUnsafe(),
		),
	)
	return &PreviewHandler{db: db, md: md}
}

func (h *PreviewHandler) RenderPreview(c *gin.Context) {
	slug := c.Param("slug")

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.String(http.StatusNotFound, "Article not found")
		return
	}
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load article")
		return
	}

	content := c.PostForm("content")
	if content == "" {
		c.String(http.StatusOK, "")
		return
	}

	var buf bytes.Buffer
	if err := h.md.Convert([]byte(content), &buf); err != nil {
		c.String(http.StatusInternalServerError, "Failed to render markdown: %v", err)
		return
	}

	result := h.processImagePlaceholders(buf.String(), article)
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(result))
}

func (h *PreviewHandler) processImagePlaceholders(html string, article *models.Article) string {
	prompts, err := models.GetImagePromptsByArticle(h.db, article.ID)
	if err != nil {
		return html
	}

	promptMap := make(map[int]*models.ImagePrompt)
	for _, p := range prompts {
		promptMap[p.Order] = p
	}

	for order := 1; order <= 2; order++ {
		placeholder := fmt.Sprintf("[image_%d]", order)
		if !strings.Contains(html, placeholder) {
			continue
		}

		var replacement string
		if prompt, exists := promptMap[order]; exists && prompt.ImagePath != "" {
			replacement = buildImageTag(article.Slug, prompt.ImagePath, order)
		} else {
			promptText := ""
			if prompt, exists := promptMap[order]; exists {
				promptText = prompt.Prompt
			}
			replacement = buildPlaceholderDiv(order, promptText)
		}
		html = strings.ReplaceAll(html, placeholder, replacement)
	}

	return html
}

func buildImageTag(slug, imagePath string, order int) string {
	filename := imagePath[strings.LastIndex(imagePath, "/")+1:]
	imgURL := fmt.Sprintf("/articles/%s/image/%s", slug, filename)
	return fmt.Sprintf(
		`<figure class="preview-image"><img src="%s" alt="Image %d" class="preview-img" /><figcaption class="preview-img-caption">Image %d</figcaption></figure>`,
		template.HTMLEscapeString(imgURL), order, order,
	)
}

func buildPlaceholderDiv(order int, promptText string) string {
	escapedPrompt := template.HTMLEscapeString(promptText)
	if promptText == "" {
		escapedPrompt = "No image prompt defined"
	}
	return fmt.Sprintf(
		`<div class="preview-image-placeholder"><div class="preview-placeholder-icon">🖼</div><div class="preview-placeholder-label">Image %d</div><div class="preview-placeholder-prompt">%s</div></div>`,
		order, escapedPrompt,
	)
}

func (h *PreviewHandler) RenderMarkdown(content string) (string, error) {
	var buf bytes.Buffer
	if err := h.md.Convert([]byte(content), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}
