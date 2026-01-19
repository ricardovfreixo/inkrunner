package handlers

import (
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

func setupTestTemplates(t *testing.T) *template.Template {
	t.Helper()

	funcMap := template.FuncMap{
		"dict": func(values ...interface{}) map[string]interface{} {
			if len(values)%2 != 0 {
				return nil
			}
			d := make(map[string]interface{}, len(values)/2)
			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					continue
				}
				d[key] = values[i+1]
			}
			return d
		},
	}

	tmpl := template.New("").Funcs(funcMap)

	tmpl, err := tmpl.Parse(`
{{ define "dashboard" }}<!DOCTYPE html><html><body>{{ template "calendar_content" . }}</body></html>{{ end }}

{{ define "calendar_content" }}
<div>Total: {{ .Stats.Total }}</div>
<div>Ready: {{ .Stats.Ready }}</div>
<div>Published: {{ .Stats.Published }}</div>
<div id="day-articles">{{ template "day_articles" . }}</div>
{{ end }}

{{ define "day_articles" }}
{{ range .Articles }}
<div class="article-card">{{ .Article.Title }}</div>
{{ end }}
{{ if not .Articles }}
<div>No articles found</div>
{{ end }}
{{ end }}

{{ define "status_badge" }}{{ . }}{{ end }}

{{ define "platform_icon" }}{{ .Platform }}{{ end }}
`)
	if err != nil {
		t.Fatalf("failed to parse test templates: %v", err)
	}

	return tmpl
}

func TestDashboardHandler_Index_Empty(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	r := gin.New()
	r.GET("/", handler.Index)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "No articles found") {
		t.Error("expected 'No articles found' in response")
	}
}

func TestDashboardHandler_Index_WithArticles(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	err := models.CreateArticle(db, &models.Article{
		Slug:   "test-article",
		Title:  "Test Article",
		Status: models.StatusDraft,
	})
	if err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	r := gin.New()
	r.GET("/", handler.Index)

	today := time.Now().Format("2006-01-02")
	req := httptest.NewRequest(http.MethodGet, "/?date="+today, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "Test Article") {
		t.Errorf("expected 'Test Article' in response, got: %s", string(body))
	}
	if !strings.Contains(string(body), "Total: 1") {
		t.Error("expected 'Total: 1' in response")
	}
}

func TestDashboardHandler_Index_MonthParam(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	r := gin.New()
	r.GET("/", handler.Index)

	req := httptest.NewRequest(http.MethodGet, "/?month=2026-06", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestDashboardHandler_Index_HTMX(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	models.CreateArticle(db, &models.Article{
		Slug:   "htmx-article",
		Title:  "HTMX Article",
		Status: models.StatusDraft,
	})

	r := gin.New()
	r.GET("/", handler.Index)

	today := time.Now().Format("2006-01-02")
	req := httptest.NewRequest(http.MethodGet, "/?date="+today, nil)
	req.Header.Set("HX-Request", "true")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if strings.Contains(string(body), "<!DOCTYPE html>") {
		t.Error("HTMX request should not include full HTML document")
	}
	if !strings.Contains(string(body), "HTMX Article") {
		t.Errorf("expected 'HTMX Article' in HTMX response, got: %s", string(body))
	}
}

func TestDashboardHandler_Stats(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	models.CreateArticle(db, &models.Article{
		Slug:   "draft-article",
		Title:  "Draft Article",
		Status: models.StatusDraft,
	})
	models.CreateArticle(db, &models.Article{
		Slug:   "ready-article",
		Title:  "Ready Article",
		Status: models.StatusReady,
	})
	models.CreateArticle(db, &models.Article{
		Slug:   "published-article",
		Title:  "Published Article",
		Status: models.StatusPublished,
	})

	r := gin.New()
	r.GET("/", handler.Index)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "Total: 3") {
		t.Error("expected 'Total: 3' in response")
	}
	if !strings.Contains(string(body), "Ready: 1") {
		t.Error("expected 'Ready: 1' in response")
	}
	if !strings.Contains(string(body), "Published: 1") {
		t.Error("expected 'Published: 1' in response")
	}
}

func TestDashboardHandler_PlatformStatuses(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	article := &models.Article{
		Slug:   "platform-test",
		Title:  "Platform Test",
		Status: models.StatusDraft,
	}
	err := models.CreateArticle(db, article)
	if err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	err = models.CreatePlatformVersion(db, &models.PlatformVersion{
		ArticleID: article.ID,
		Platform:  models.PlatformTwitter,
		Content:   "Twitter content",
	})
	if err != nil {
		t.Fatalf("failed to create twitter version: %v", err)
	}

	now := time.Now()
	err = models.CreatePlatformVersion(db, &models.PlatformVersion{
		ArticleID:   article.ID,
		Platform:    models.PlatformWebsite,
		Content:     "Website content",
		ExternalURL: "https://coredatalabs.com/test",
		PublishedAt: &now,
	})
	if err != nil {
		t.Fatalf("failed to create website version: %v", err)
	}

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	data, err := handler.buildCalendarData(now.Year(), now.Month(), now.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("failed to build calendar data: %v", err)
	}

	if len(data.Articles) != 1 {
		t.Fatalf("expected 1 article, got %d", len(data.Articles))
	}

	card := data.Articles[0]

	twitterStatus := card.Platforms[models.PlatformTwitter]
	if !twitterStatus.HasContent {
		t.Error("expected Twitter to have content")
	}
	if twitterStatus.IsPublished {
		t.Error("expected Twitter to not be published")
	}

	websiteStatus := card.Platforms[models.PlatformWebsite]
	if !websiteStatus.HasContent {
		t.Error("expected Website to have content")
	}
	if !websiteStatus.IsPublished {
		t.Error("expected Website to be published")
	}

	linkedInStatus := card.Platforms[models.PlatformLinkedIn]
	if linkedInStatus.HasContent {
		t.Error("expected LinkedIn to not have content")
	}
	if linkedInStatus.IsPublished {
		t.Error("expected LinkedIn to not be published")
	}
}

func TestDashboardHandler_MonthNavigation(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	data, err := handler.buildCalendarData(2026, time.March, "2026-03-15")
	if err != nil {
		t.Fatalf("failed to build calendar data: %v", err)
	}

	if data.MonthName != "March" {
		t.Errorf("expected month name 'March', got '%s'", data.MonthName)
	}
	if data.Year != 2026 {
		t.Errorf("expected year 2026, got %d", data.Year)
	}
	if data.PrevMonth != "2026-02" {
		t.Errorf("expected prev month '2026-02', got '%s'", data.PrevMonth)
	}
	if data.NextMonth != "2026-04" {
		t.Errorf("expected next month '2026-04', got '%s'", data.NextMonth)
	}
}

func TestDashboardHandler_CalendarStructure(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	data, err := handler.buildCalendarData(2026, time.January, "2026-01-01")
	if err != nil {
		t.Fatalf("failed to build calendar data: %v", err)
	}

	if len(data.Days) != 42 {
		t.Errorf("expected 42 days (6 weeks), got %d", len(data.Days))
	}

	currentMonthCount := 0
	for _, day := range data.Days {
		if day.IsCurrentMonth {
			currentMonthCount++
		}
	}
	if currentMonthCount != 31 {
		t.Errorf("expected 31 days in January, got %d days marked as current month", currentMonthCount)
	}
}

func TestDashboardHandler_ScheduledArticles(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	futureDate := time.Now().AddDate(0, 0, 7)
	scheduledAt := futureDate
	article := &models.Article{
		Slug:        "scheduled-article",
		Title:       "Scheduled Article",
		Status:      models.StatusReady,
		ScheduledAt: &scheduledAt,
	}
	err := models.CreateArticle(db, article)
	if err != nil {
		t.Fatalf("failed to create scheduled article: %v", err)
	}

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	now := time.Now()
	data, err := handler.buildCalendarData(now.Year(), now.Month(), futureDate.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("failed to build calendar data: %v", err)
	}

	foundScheduled := false
	for _, day := range data.Days {
		if day.HasScheduled {
			foundScheduled = true
			break
		}
	}
	if !foundScheduled {
		t.Error("expected to find a day with scheduled articles indicator")
	}

	if len(data.Articles) != 1 {
		t.Errorf("expected 1 article for scheduled date, got %d", len(data.Articles))
	}
}

func TestDashboardHandler_ArticlesForSelectedDate(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	yesterday := time.Now().AddDate(0, 0, -1)
	_, err := db.Exec(`
		INSERT INTO articles (slug, title, description, status, created_at, updated_at, research_path)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, "yesterday-article", "Yesterday Article", "", models.StatusDraft, yesterday, yesterday, "")
	if err != nil {
		t.Fatalf("failed to create yesterday article: %v", err)
	}

	models.CreateArticle(db, &models.Article{
		Slug:   "today-article",
		Title:  "Today Article",
		Status: models.StatusDraft,
	})

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	now := time.Now()
	data, err := handler.buildCalendarData(now.Year(), now.Month(), yesterday.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("failed to build calendar data: %v", err)
	}

	if len(data.Articles) != 1 {
		t.Errorf("expected 1 article for yesterday, got %d", len(data.Articles))
	}
	if data.Articles[0].Article.Title != "Yesterday Article" {
		t.Errorf("expected 'Yesterday Article', got '%s'", data.Articles[0].Article.Title)
	}
}

func TestDashboardHandler_HTMXDayArticles(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	models.CreateArticle(db, &models.Article{
		Slug:   "day-article",
		Title:  "Day Article",
		Status: models.StatusDraft,
	})

	r := gin.New()
	r.GET("/", handler.Index)

	today := time.Now().Format("2006-01-02")
	req := httptest.NewRequest(http.MethodGet, "/?date="+today, nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "day-articles")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "Day Article") {
		t.Error("expected 'Day Article' in HTMX day articles response")
	}
}

func TestDashboardHandler_CalendarDayIndicators(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	err := models.CreateArticle(db, &models.Article{
		Slug:   "published-article",
		Title:  "Published Article",
		Status: models.StatusPublished,
	})
	if err != nil {
		t.Fatalf("failed to create article: %v", err)
	}

	tmpl := setupTestTemplates(t)
	handler := NewDashboardHandler(db, tmpl)

	now := time.Now()
	data, err := handler.buildCalendarData(now.Year(), now.Month(), now.Format("2006-01-02"))
	if err != nil {
		t.Fatalf("failed to build calendar data: %v", err)
	}

	foundPublished := false
	foundToday := false
	for _, day := range data.Days {
		if day.IsToday {
			foundToday = true
			if day.HasPublished {
				foundPublished = true
			}
			if day.ArticleCount != 1 {
				t.Errorf("expected article count 1 for today, got %d", day.ArticleCount)
			}
		}
	}

	if !foundToday {
		t.Error("expected to find today in calendar days")
	}
	if !foundPublished {
		t.Error("expected today to have published article indicator")
	}
}
