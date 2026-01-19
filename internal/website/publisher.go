package website

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"inkrunner/internal/models"
)

const (
	defaultWebsitePath = "/support/coredatalabs"
	postsDir           = "content/posts"
)

type Publisher struct {
	websitePath string
}

func NewPublisher() *Publisher {
	path := os.Getenv("WEBSITE_PATH")
	if path == "" {
		path = defaultWebsitePath
	}
	return &Publisher{websitePath: path}
}

func NewPublisherWithPath(path string) *Publisher {
	return &Publisher{websitePath: path}
}

func (p *Publisher) WebsitePath() string {
	return p.websitePath
}

type PublishResult struct {
	FilePath string
	URL      string
}

func (p *Publisher) PublishToWebsite(article *models.Article, content string, tags []string) (*PublishResult, error) {
	postsPath := filepath.Join(p.websitePath, postsDir)

	if err := os.MkdirAll(postsPath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create posts directory: %w", err)
	}

	filePath := filepath.Join(postsPath, article.Slug+".md")

	frontmatter := buildFrontmatter(article, tags)
	fullContent := frontmatter + "\n" + content

	if err := os.WriteFile(filePath, []byte(fullContent), 0644); err != nil {
		return nil, fmt.Errorf("failed to write file: %w", err)
	}

	return &PublishResult{
		FilePath: filePath,
		URL:      fmt.Sprintf("file://%s", filePath),
	}, nil
}

func buildFrontmatter(article *models.Article, tags []string) string {
	var sb strings.Builder

	sb.WriteString("---\n")
	sb.WriteString(fmt.Sprintf("title: %q\n", article.Title))
	sb.WriteString(fmt.Sprintf("date: %s\n", formatDate(article.CreatedAt)))
	sb.WriteString(fmt.Sprintf("description: %q\n", article.Description))

	if len(tags) > 0 {
		sb.WriteString("tags:\n")
		for _, tag := range tags {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				sb.WriteString(fmt.Sprintf("  - %q\n", tag))
			}
		}
	} else {
		sb.WriteString("tags: []\n")
	}

	sb.WriteString("---\n")

	return sb.String()
}

func formatDate(t time.Time) string {
	return t.Format("2006-01-02")
}

func ParseTags(tagsContent string) []string {
	if tagsContent == "" {
		return nil
	}

	lines := strings.Split(tagsContent, "\n")
	var tags []string
	for _, line := range lines {
		for _, tag := range strings.Split(line, ",") {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}
