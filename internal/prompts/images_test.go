package prompts

import (
	"strings"
	"testing"
)

func TestGenerateImagePrompts_WithContent(t *testing.T) {
	content := `# Building Scalable APIs

**Kubernetes** and **Docker** are essential for modern deployment.

## Authentication

We need to handle authentication carefully.

## Database Design

Using PostgreSQL for the backend.
`

	result := GenerateImagePrompts(content)

	if result.Prompt1 == "" {
		t.Error("Prompt1 should not be empty")
	}
	if result.Prompt2 == "" {
		t.Error("Prompt2 should not be empty")
	}

	if result.Prompt1 == result.Prompt2 {
		t.Error("Prompts should be different")
	}

	if !strings.Contains(strings.ToLower(result.Prompt1), "banner") {
		t.Error("Prompt1 should mention banner format")
	}
	if !strings.Contains(strings.ToLower(result.Prompt2), "social") {
		t.Error("Prompt2 should mention social format")
	}
}

func TestGenerateImagePrompts_EmptyContent(t *testing.T) {
	result := GenerateImagePrompts("")

	if result.Prompt1 == "" {
		t.Error("Should provide default Prompt1 for empty content")
	}
	if result.Prompt2 == "" {
		t.Error("Should provide default Prompt2 for empty content")
	}
}

func TestGenerateImagePrompts_WithTechTerms(t *testing.T) {
	content := "Building an API with golang and kubernetes deployment strategies"

	result := GenerateImagePrompts(content)

	lowerPrompt := strings.ToLower(result.Prompt1)
	hasApiOrKubernetes := strings.Contains(lowerPrompt, "api") ||
		strings.Contains(lowerPrompt, "kubernetes") ||
		strings.Contains(lowerPrompt, "golang")

	if !hasApiOrKubernetes {
		t.Error("Prompt should include detected tech terms")
	}
}

func TestExtractThemes_Headers(t *testing.T) {
	content := `# Main Title
## Subtitle
### Section`

	themes := extractThemes(content)

	if len(themes) < 3 {
		t.Errorf("Expected at least 3 themes from headers, got %d", len(themes))
	}

	found := false
	for _, theme := range themes {
		if strings.Contains(theme, "main title") {
			found = true
			break
		}
	}
	if !found {
		t.Error("Should extract 'main title' from header")
	}
}

func TestExtractThemes_BoldText(t *testing.T) {
	content := "We use **Docker** and **Kubernetes** for deployment"

	themes := extractThemes(content)

	hasDocker := false
	hasKubernetes := false
	for _, theme := range themes {
		if theme == "docker" {
			hasDocker = true
		}
		if theme == "kubernetes" {
			hasKubernetes = true
		}
	}

	if !hasDocker {
		t.Error("Should extract 'docker' from bold text")
	}
	if !hasKubernetes {
		t.Error("Should extract 'kubernetes' from bold text")
	}
}

func TestExtractThemes_TechTerms(t *testing.T) {
	content := "This article covers API design, database optimization, and machine learning"

	themes := extractThemes(content)

	hasAPI := false
	hasDatabase := false
	for _, theme := range themes {
		if theme == "api" {
			hasAPI = true
		}
		if theme == "database" {
			hasDatabase = true
		}
	}

	if !hasAPI {
		t.Error("Should detect 'api' tech term")
	}
	if !hasDatabase {
		t.Error("Should detect 'database' tech term")
	}
}

func TestExtractThemes_NoDuplicates(t *testing.T) {
	content := `# API Design
We discuss **API** patterns and api best practices.`

	themes := extractThemes(content)

	seen := make(map[string]int)
	for _, theme := range themes {
		seen[theme]++
	}

	for theme, count := range seen {
		if count > 1 {
			t.Errorf("Theme '%s' appears %d times, should be unique", theme, count)
		}
	}
}

func TestBuildPrompt_Banner(t *testing.T) {
	themes := []string{"api", "kubernetes", "docker"}

	result := buildPrompt(themes, "banner")

	if !strings.Contains(result, "api") {
		t.Error("Banner prompt should contain themes")
	}
	if !strings.Contains(strings.ToLower(result), "banner") {
		t.Error("Banner prompt should mention banner format")
	}
	if !strings.Contains(result, "#0d0d0d") || !strings.Contains(result, "#f97316") {
		t.Error("Banner prompt should include terminal color scheme")
	}
}

func TestBuildPrompt_Social(t *testing.T) {
	themes := []string{"api", "kubernetes"}

	result := buildPrompt(themes, "social")

	if !strings.Contains(strings.ToLower(result), "social") {
		t.Error("Social prompt should mention social format")
	}
	if !strings.Contains(strings.ToLower(result), "square") {
		t.Error("Social prompt should mention square aspect ratio")
	}
}

func TestBuildPrompt_LimitsThemes(t *testing.T) {
	themes := []string{"one", "two", "three", "four", "five", "six", "seven"}

	result := buildPrompt(themes, "banner")

	if strings.Contains(result, "five") || strings.Contains(result, "six") || strings.Contains(result, "seven") {
		t.Error("Should limit to max 4 themes")
	}
}
