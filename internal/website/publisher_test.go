package website

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"inkrunner/internal/models"
)

func TestNewPublisher(t *testing.T) {
	t.Run("uses default path when env not set", func(t *testing.T) {
		os.Unsetenv("WEBSITE_PATH")
		p := NewPublisher()
		if p.WebsitePath() != defaultWebsitePath {
			t.Errorf("expected %s, got %s", defaultWebsitePath, p.WebsitePath())
		}
	})

	t.Run("uses env var when set", func(t *testing.T) {
		os.Setenv("WEBSITE_PATH", "/custom/path")
		defer os.Unsetenv("WEBSITE_PATH")

		p := NewPublisher()
		if p.WebsitePath() != "/custom/path" {
			t.Errorf("expected /custom/path, got %s", p.WebsitePath())
		}
	})
}

func TestNewPublisherWithPath(t *testing.T) {
	p := NewPublisherWithPath("/test/path")
	if p.WebsitePath() != "/test/path" {
		t.Errorf("expected /test/path, got %s", p.WebsitePath())
	}
}

func TestPublishToWebsite(t *testing.T) {
	tmpDir := t.TempDir()
	p := NewPublisherWithPath(tmpDir)

	article := &models.Article{
		Slug:        "test-article",
		Title:       "Test Article",
		Description: "A test article description",
		CreatedAt:   time.Date(2026, 1, 19, 10, 30, 0, 0, time.UTC),
	}
	content := "This is the article content.\n\nWith multiple paragraphs."
	tags := []string{"go", "testing"}

	result, err := p.PublishToWebsite(article, content, tags)
	if err != nil {
		t.Fatalf("PublishToWebsite failed: %v", err)
	}

	expectedPath := filepath.Join(tmpDir, "content/posts", "test-article.md")
	if result.FilePath != expectedPath {
		t.Errorf("expected FilePath %s, got %s", expectedPath, result.FilePath)
	}

	data, err := os.ReadFile(result.FilePath)
	if err != nil {
		t.Fatalf("failed to read published file: %v", err)
	}

	fileContent := string(data)

	if !strings.Contains(fileContent, "---") {
		t.Error("file should contain frontmatter delimiters")
	}
	if !strings.Contains(fileContent, `title: "Test Article"`) {
		t.Error("file should contain title in frontmatter")
	}
	if !strings.Contains(fileContent, `date: 2026-01-19`) {
		t.Error("file should contain date in frontmatter")
	}
	if !strings.Contains(fileContent, `description: "A test article description"`) {
		t.Error("file should contain description in frontmatter")
	}
	if !strings.Contains(fileContent, `- "go"`) {
		t.Error("file should contain 'go' tag")
	}
	if !strings.Contains(fileContent, `- "testing"`) {
		t.Error("file should contain 'testing' tag")
	}
	if !strings.Contains(fileContent, "This is the article content.") {
		t.Error("file should contain the article content")
	}
}

func TestPublishToWebsite_EmptyTags(t *testing.T) {
	tmpDir := t.TempDir()
	p := NewPublisherWithPath(tmpDir)

	article := &models.Article{
		Slug:        "no-tags-article",
		Title:       "No Tags Article",
		Description: "Article without tags",
		CreatedAt:   time.Date(2026, 1, 19, 10, 30, 0, 0, time.UTC),
	}
	content := "Content here."

	result, err := p.PublishToWebsite(article, content, nil)
	if err != nil {
		t.Fatalf("PublishToWebsite failed: %v", err)
	}

	data, err := os.ReadFile(result.FilePath)
	if err != nil {
		t.Fatalf("failed to read published file: %v", err)
	}

	fileContent := string(data)
	if !strings.Contains(fileContent, "tags: []") {
		t.Error("file should contain empty tags array")
	}
}

func TestPublishToWebsite_SpecialCharsInTitle(t *testing.T) {
	tmpDir := t.TempDir()
	p := NewPublisherWithPath(tmpDir)

	article := &models.Article{
		Slug:        "special-chars",
		Title:       `Title with "quotes" and stuff`,
		Description: `Description with "quotes" too`,
		CreatedAt:   time.Now(),
	}
	content := "Content"

	result, err := p.PublishToWebsite(article, content, nil)
	if err != nil {
		t.Fatalf("PublishToWebsite failed: %v", err)
	}

	data, err := os.ReadFile(result.FilePath)
	if err != nil {
		t.Fatalf("failed to read published file: %v", err)
	}

	fileContent := string(data)
	if !strings.Contains(fileContent, `title: "Title with \"quotes\" and stuff"`) {
		t.Errorf("quotes in title should be escaped, got: %s", fileContent)
	}
}

func TestBuildFrontmatter(t *testing.T) {
	article := &models.Article{
		Title:       "My Article",
		Description: "A description",
		CreatedAt:   time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
	}
	tags := []string{"tag1", "tag2"}

	fm := buildFrontmatter(article, tags)

	if !strings.HasPrefix(fm, "---\n") {
		t.Error("frontmatter should start with ---")
	}
	if !strings.HasSuffix(fm, "---\n") {
		t.Error("frontmatter should end with ---")
	}
	if !strings.Contains(fm, `title: "My Article"`) {
		t.Error("should contain title")
	}
	if !strings.Contains(fm, "date: 2026-01-15") {
		t.Error("should contain date")
	}
	if !strings.Contains(fm, `description: "A description"`) {
		t.Error("should contain description")
	}
	if !strings.Contains(fm, "tags:") {
		t.Error("should contain tags section")
	}
	if !strings.Contains(fm, `  - "tag1"`) {
		t.Error("should contain tag1")
	}
}

func TestParseTags(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: nil,
		},
		{
			name:     "single tag",
			input:    "go",
			expected: []string{"go"},
		},
		{
			name:     "comma separated",
			input:    "go, testing, web",
			expected: []string{"go", "testing", "web"},
		},
		{
			name:     "newline separated",
			input:    "go\ntesting\nweb",
			expected: []string{"go", "testing", "web"},
		},
		{
			name:     "mixed separators",
			input:    "go, testing\nweb, api",
			expected: []string{"go", "testing", "web", "api"},
		},
		{
			name:     "extra whitespace",
			input:    "  go  ,  testing  ",
			expected: []string{"go", "testing"},
		},
		{
			name:     "empty values filtered",
			input:    "go,,testing",
			expected: []string{"go", "testing"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseTags(tt.input)

			if len(result) != len(tt.expected) {
				t.Errorf("expected %d tags, got %d: %v", len(tt.expected), len(result), result)
				return
			}

			for i, tag := range result {
				if tag != tt.expected[i] {
					t.Errorf("tag %d: expected %q, got %q", i, tt.expected[i], tag)
				}
			}
		})
	}
}

func TestFormatDate(t *testing.T) {
	tests := []struct {
		name     string
		time     time.Time
		expected string
	}{
		{
			name:     "standard date",
			time:     time.Date(2026, 1, 19, 0, 0, 0, 0, time.UTC),
			expected: "2026-01-19",
		},
		{
			name:     "with time ignored",
			time:     time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC),
			expected: "2026-12-31",
		},
		{
			name:     "single digit month and day",
			time:     time.Date(2026, 3, 5, 0, 0, 0, 0, time.UTC),
			expected: "2026-03-05",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := formatDate(tt.time)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}
