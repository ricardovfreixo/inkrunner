package prompts

import (
	"regexp"
	"strings"
)

type ImagePromptResult struct {
	Prompt1 string
	Prompt2 string
}

func GenerateImagePrompts(content string) ImagePromptResult {
	themes := extractThemes(content)

	if len(themes) == 0 {
		return ImagePromptResult{
			Prompt1: "Technical illustration showing abstract data flow and system architecture, dark background with glowing blue and orange accents, minimalist wireframe style, professional, futuristic",
			Prompt2: "Digital concept art of interconnected nodes and pathways, cyberpunk aesthetic, neon highlights on dark surface, clean geometric shapes, suitable for tech blog header",
		}
	}

	prompt1 := buildPrompt(themes, "banner")
	prompt2 := buildPrompt(themes, "social")

	return ImagePromptResult{
		Prompt1: prompt1,
		Prompt2: prompt2,
	}
}

func extractThemes(content string) []string {
	var themes []string
	seen := make(map[string]bool)

	addTheme := func(s string) {
		s = strings.TrimSpace(strings.ToLower(s))
		if s != "" && len(s) > 2 && !seen[s] {
			seen[s] = true
			themes = append(themes, s)
		}
	}

	headerRegex := regexp.MustCompile(`(?m)^#{1,3}\s+(.+)$`)
	for _, match := range headerRegex.FindAllStringSubmatch(content, 5) {
		addTheme(match[1])
	}

	boldRegex := regexp.MustCompile(`\*\*([^*]+)\*\*`)
	for _, match := range boldRegex.FindAllStringSubmatch(content, 10) {
		addTheme(match[1])
	}

	techTerms := []string{
		"api", "database", "server", "cloud", "microservices", "kubernetes",
		"docker", "authentication", "authorization", "pipeline", "deployment",
		"architecture", "algorithm", "machine learning", "ai", "neural network",
		"data", "analytics", "security", "encryption", "protocol", "network",
		"golang", "go", "python", "javascript", "rust", "typescript",
		"frontend", "backend", "fullstack", "devops", "infrastructure",
		"testing", "automation", "performance", "optimization", "scalability",
	}

	lowerContent := strings.ToLower(content)
	for _, term := range techTerms {
		if strings.Contains(lowerContent, term) {
			addTheme(term)
		}
	}

	return themes
}

func buildPrompt(themes []string, variant string) string {
	maxThemes := 4
	if len(themes) > maxThemes {
		themes = themes[:maxThemes]
	}

	themeStr := strings.Join(themes, ", ")

	var style, format string
	switch variant {
	case "banner":
		style = "technical illustration style, clean minimalist design, dark background (#0d0d0d) with orange (#f97316) and blue (#3b82f6) accent lighting"
		format = "wide aspect ratio banner image, suitable for blog header"
	case "social":
		style = "digital concept art, futuristic tech aesthetic, glowing elements on dark surface, professional and modern"
		format = "square aspect ratio, optimized for social media sharing"
	default:
		style = "technical illustration, modern digital style"
		format = "versatile aspect ratio"
	}

	parts := []string{
		"Visual representation of " + themeStr,
		style,
		"abstract geometric elements suggesting technology and innovation",
		format,
		"high quality, sharp details, no text",
	}

	return strings.Join(parts, ", ")
}
