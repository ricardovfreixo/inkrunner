package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestPreviewHandler_RenderPreview_Success(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "test-preview",
		Title:  "Test Preview",
		Status: models.StatusDraft,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Hello World\n\nThis is a **test**.")

	req := httptest.NewRequest(http.MethodPost, "/articles/test-preview/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "<h1") {
		t.Error("expected rendered h1 tag")
	}
	if !strings.Contains(bodyStr, "Hello World") {
		t.Error("expected 'Hello World' in output")
	}
	if !strings.Contains(bodyStr, "<strong>test</strong>") {
		t.Error("expected bold text to be rendered")
	}
}

func TestPreviewHandler_RenderPreview_CodeBlock(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "code-preview",
		Title:  "Code Preview",
		Status: models.StatusDraft,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "```go\nfunc main() {\n    fmt.Println(\"Hello\")\n}\n```")

	req := httptest.NewRequest(http.MethodPost, "/articles/code-preview/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "<pre") {
		t.Error("expected pre tag for code block")
	}
	if !strings.Contains(bodyStr, "func") || !strings.Contains(bodyStr, "main") {
		t.Errorf("expected code content in output, got: %s", bodyStr)
	}
}

func TestPreviewHandler_RenderPreview_EmptyContent(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "empty-preview",
		Title:  "Empty Preview",
		Status: models.StatusDraft,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "")

	req := httptest.NewRequest(http.MethodPost, "/articles/empty-preview/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if len(body) != 0 {
		t.Errorf("expected empty response for empty content, got: %s", body)
	}
}

func TestPreviewHandler_RenderPreview_ArticleNotFound(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Test")

	req := httptest.NewRequest(http.MethodPost, "/articles/nonexistent/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestPreviewHandler_RenderMarkdown(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	handler := NewPreviewHandler(db)

	tests := []struct {
		name     string
		input    string
		contains []string
	}{
		{
			name:     "heading",
			input:    "# Title",
			contains: []string{"<h1", "Title", "</h1>"},
		},
		{
			name:     "paragraph",
			input:    "This is text.",
			contains: []string{"<p>", "This is text.", "</p>"},
		},
		{
			name:     "bold",
			input:    "**bold text**",
			contains: []string{"<strong>", "bold text", "</strong>"},
		},
		{
			name:     "italic",
			input:    "*italic text*",
			contains: []string{"<em>", "italic text", "</em>"},
		},
		{
			name:     "link",
			input:    "[example](https://example.com)",
			contains: []string{"<a href=\"https://example.com\"", "example", "</a>"},
		},
		{
			name:     "unordered list",
			input:    "- item 1\n- item 2",
			contains: []string{"<ul>", "<li>", "item 1", "item 2", "</li>", "</ul>"},
		},
		{
			name:     "ordered list",
			input:    "1. first\n2. second",
			contains: []string{"<ol>", "<li>", "first", "second", "</li>", "</ol>"},
		},
		{
			name:     "blockquote",
			input:    "> quoted text",
			contains: []string{"<blockquote>", "quoted text", "</blockquote>"},
		},
		{
			name:     "inline code",
			input:    "Use `code` here",
			contains: []string{"<code>", "code", "</code>"},
		},
		{
			name:     "table",
			input:    "| A | B |\n|---|---|\n| 1 | 2 |",
			contains: []string{"<table>", "<th>", "<td>", "1", "2"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := handler.RenderMarkdown(tc.input)
			if err != nil {
				t.Fatalf("RenderMarkdown failed: %v", err)
			}
			for _, expected := range tc.contains {
				if !strings.Contains(result, expected) {
					t.Errorf("expected output to contain %q, got: %s", expected, result)
				}
			}
		})
	}
}

func TestPreviewHandler_RenderMarkdown_GFMExtensions(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	handler := NewPreviewHandler(db)

	result, err := handler.RenderMarkdown("~~strikethrough~~")
	if err != nil {
		t.Fatalf("RenderMarkdown failed: %v", err)
	}
	if !strings.Contains(result, "<del>") || !strings.Contains(result, "strikethrough") {
		t.Errorf("expected GFM strikethrough support, got: %s", result)
	}

	result, err = handler.RenderMarkdown("- [ ] unchecked\n- [x] checked")
	if err != nil {
		t.Fatalf("RenderMarkdown failed: %v", err)
	}
	if !strings.Contains(result, "checkbox") || !strings.Contains(result, "checked") {
		t.Logf("Task list output: %s", result)
	}
}

func TestPreviewHandler_ImagePlaceholder_WithUploadedImage(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:         "image-test",
		Title:        "Image Test",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/image-test",
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	prompt := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Test prompt",
		Order:     1,
		ImagePath: "2026/01/19/image-test/images/image_1.png",
	}
	if err := models.CreateImagePrompt(db, prompt); err != nil {
		t.Fatalf("failed to create image prompt: %v", err)
	}
	if err := models.UpdateImagePromptPath(db, prompt.ID, prompt.ImagePath); err != nil {
		t.Fatalf("failed to update image path: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Test\n\n[image_1]\n\nMore text.")

	req := httptest.NewRequest(http.MethodPost, "/articles/image-test/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "<img") {
		t.Error("expected img tag for uploaded image")
	}
	if !strings.Contains(bodyStr, "/articles/image-test/image/image_1.png") {
		t.Errorf("expected correct image URL, got: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, "preview-image") {
		t.Error("expected preview-image class on figure")
	}
	if strings.Contains(bodyStr, "[image_1]") {
		t.Error("placeholder should have been replaced")
	}
}

func TestPreviewHandler_ImagePlaceholder_WithoutImage(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "no-image-test",
		Title:  "No Image Test",
		Status: models.StatusDraft,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	prompt := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "A beautiful sunset over mountains",
		Order:     1,
	}
	if err := models.CreateImagePrompt(db, prompt); err != nil {
		t.Fatalf("failed to create image prompt: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Test\n\n[image_1]\n\nMore text.")

	req := httptest.NewRequest(http.MethodPost, "/articles/no-image-test/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "preview-image-placeholder") {
		t.Error("expected placeholder div for missing image")
	}
	if !strings.Contains(bodyStr, "A beautiful sunset over mountains") {
		t.Error("expected prompt text in placeholder")
	}
	if !strings.Contains(bodyStr, "Image 1") {
		t.Error("expected image label in placeholder")
	}
	if strings.Contains(bodyStr, "[image_1]") {
		t.Error("placeholder should have been replaced")
	}
}

func TestPreviewHandler_ImagePlaceholder_NoPromptDefined(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "no-prompt-test",
		Title:  "No Prompt Test",
		Status: models.StatusDraft,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Test\n\n[image_2]\n\nMore text.")

	req := httptest.NewRequest(http.MethodPost, "/articles/no-prompt-test/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "preview-image-placeholder") {
		t.Error("expected placeholder div when no prompt defined")
	}
	if !strings.Contains(bodyStr, "No image prompt defined") {
		t.Error("expected default message when no prompt")
	}
	if strings.Contains(bodyStr, "[image_2]") {
		t.Error("placeholder should have been replaced")
	}
}

func TestPreviewHandler_ImagePlaceholder_BothImages(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:         "both-images-test",
		Title:        "Both Images Test",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/both-images",
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	prompt1 := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "First image prompt",
		Order:     1,
		ImagePath: "2026/01/19/both-images/images/image_1.jpg",
	}
	if err := models.CreateImagePrompt(db, prompt1); err != nil {
		t.Fatalf("failed to create prompt 1: %v", err)
	}
	if err := models.UpdateImagePromptPath(db, prompt1.ID, prompt1.ImagePath); err != nil {
		t.Fatalf("failed to update prompt 1 path: %v", err)
	}

	prompt2 := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "Second image prompt",
		Order:     2,
	}
	if err := models.CreateImagePrompt(db, prompt2); err != nil {
		t.Fatalf("failed to create prompt 2: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Test\n\n[image_1]\n\nMiddle text.\n\n[image_2]\n\nEnd text.")

	req := httptest.NewRequest(http.MethodPost, "/articles/both-images-test/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "<img") {
		t.Error("expected img tag for first image")
	}
	if !strings.Contains(bodyStr, "image_1.jpg") {
		t.Error("expected first image filename")
	}
	if !strings.Contains(bodyStr, "preview-image-placeholder") {
		t.Error("expected placeholder for second image")
	}
	if !strings.Contains(bodyStr, "Second image prompt") {
		t.Error("expected second prompt text in placeholder")
	}
	if strings.Contains(bodyStr, "[image_1]") || strings.Contains(bodyStr, "[image_2]") {
		t.Error("all placeholders should have been replaced")
	}
}

func TestPreviewHandler_ImagePlaceholder_NoPlaceholders(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "no-placeholders",
		Title:  "No Placeholders",
		Status: models.StatusDraft,
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	handler := NewPreviewHandler(db)

	r := gin.New()
	r.POST("/articles/:slug/preview", handler.RenderPreview)

	form := url.Values{}
	form.Set("content", "# Test\n\nJust regular content without any image placeholders.")

	req := httptest.NewRequest(http.MethodPost, "/articles/no-placeholders/preview", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "Just regular content") {
		t.Error("expected regular content to be rendered")
	}
	if strings.Contains(bodyStr, "preview-image") {
		t.Error("should not have any image elements when no placeholders")
	}
}
