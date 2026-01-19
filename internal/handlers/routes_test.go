package handlers

import (
	"bytes"
	"database/sql"
	"html/template"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/auth"
	"inkrunner/internal/database"
	"inkrunner/internal/models"
)

func setupRouterTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_routes.db"
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	_, _ = db.Exec("PRAGMA foreign_keys = ON")
	if err := database.Migrate(db); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	return db, func() {
		db.Close()
		os.Remove(dbPath)
	}
}

func setupRouteTestTemplates(t *testing.T) *template.Template {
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
	tmpl = template.Must(tmpl.New("login.html").Parse(`<form><input name="username"><input name="password"></form>`))
	tmpl = template.Must(tmpl.New("dashboard").Parse(`<h1>Dashboard</h1>`))
	tmpl = template.Must(tmpl.New("article_list").Parse(`<div>Articles</div>`))
	tmpl = template.Must(tmpl.New("article_new.html").Parse(`<form>New Article</form>`))
	tmpl = template.Must(tmpl.New("articles.html").Parse(`<div>Article List</div>`))
	tmpl = template.Must(tmpl.New("error.html").Parse(`<div>Error: {{.Error}}</div>`))
	tmpl = template.Must(tmpl.New("editor").Parse(`<div>Editor</div>`))
	tmpl = template.Must(tmpl.New("settings").Parse(`<div>Settings</div>`))
	tmpl = template.Must(tmpl.New("prompts_partial").Parse(`<div>Prompts</div>`))
	tmpl = template.Must(tmpl.New("prompt_single").Parse(`<div>Prompt</div>`))
	return tmpl
}

func setupTestResearchDir(t *testing.T) (string, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "test_research_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	return dir, func() {
		os.RemoveAll(dir)
	}
}

func setupTestRouter(t *testing.T, db *sql.DB, researchDir string, templates *template.Template) *gin.Engine {
	t.Helper()
	auth.InitStore()
	cfg := RouterConfig{
		DB:          db,
		ResearchDir: researchDir,
		Templates:   templates,
		Logger:      log.New(&bytes.Buffer{}, "", 0),
	}
	return SetupRouter(cfg)
}

func authenticateRequest(t *testing.T, r *gin.Engine, db *sql.DB) []*http.Cookie {
	t.Helper()
	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "testpass")

	form := url.Values{}
	form.Add("username", "testuser")
	form.Add("password", "testpass")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w.Result().Cookies()
}

func TestSetupRouter_PublicRoutes(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{"GET /login", http.MethodGet, "/login", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestSetupRouter_ProtectedRoutesRequireAuth(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	protectedPaths := []string{
		"/",
		"/dashboard",
		"/articles",
		"/articles/new",
		"/settings",
	}

	for _, path := range protectedPaths {
		t.Run("GET "+path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != http.StatusFound {
				t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
			}

			location := w.Header().Get("Location")
			if location != "/login" {
				t.Errorf("expected redirect to /login, got %s", location)
			}
		})
	}
}

func TestSetupRouter_AuthenticatedRoutes(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	cookies := authenticateRequest(t, r, db)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{"GET /", http.MethodGet, "/", http.StatusOK},
		{"GET /dashboard", http.MethodGet, "/dashboard", http.StatusOK},
		{"GET /articles/new", http.MethodGet, "/articles/new", http.StatusOK},
		{"GET /articles", http.MethodGet, "/articles", http.StatusOK},
		{"GET /settings", http.MethodGet, "/settings", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			for _, c := range cookies {
				req.AddCookie(c)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestSetupRouter_LoginFlow(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	user := &models.User{Username: "admin"}
	models.CreateUser(db, user, "password123")

	form := url.Values{}
	form.Add("username", "admin")
	form.Add("password", "password123")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	cookies := w.Result().Cookies()
	if len(cookies) == 0 {
		t.Error("expected session cookie after login")
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d after auth, got %d", http.StatusOK, w.Code)
	}
}

func TestSetupRouter_LogoutFlow(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	cookies := authenticateRequest(t, r, db)

	req := httptest.NewRequest(http.MethodGet, "/logout", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	location := w.Header().Get("Location")
	if location != "/login" {
		t.Errorf("expected redirect to /login, got %s", location)
	}
}

func TestSetupRouter_StaticFiles(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)

	staticDir := filepath.Join("web", "static", "css")
	if err := os.MkdirAll(staticDir, 0755); err != nil {
		t.Skipf("cannot create static dir: %v", err)
	}

	testFile := filepath.Join(staticDir, "test.css")
	if err := os.WriteFile(testFile, []byte("body { color: red; }"), 0644); err != nil {
		t.Skipf("cannot write test file: %v", err)
	}
	defer os.Remove(testFile)

	r := setupTestRouter(t, db, researchDir, templates)

	req := httptest.NewRequest(http.MethodGet, "/static/css/test.css", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	contentType := w.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/css") {
		t.Errorf("expected CSS content type, got %s", contentType)
	}

	body := w.Body.String()
	if !strings.Contains(body, "body { color: red; }") {
		t.Error("expected CSS content in response")
	}
}

func TestSetupRouter_ArticleRoutes(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	cookies := authenticateRequest(t, r, db)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	articlePath := filepath.Join(researchDir, article.ResearchPath)
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
	}{
		{"GET /articles/:slug/edit", http.MethodGet, "/articles/test-article/edit", http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			for _, c := range cookies {
				req.AddCookie(c)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestSetupRouter_RequestLogging(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)

	var logBuf bytes.Buffer
	logger := log.New(&logBuf, "", 0)

	auth.InitStore()
	cfg := RouterConfig{
		DB:          db,
		ResearchDir: researchDir,
		Templates:   templates,
		Logger:      logger,
	}
	r := SetupRouter(cfg)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "GET") || !strings.Contains(logOutput, "/login") {
		t.Errorf("expected log to contain GET /login, got: %s", logOutput)
	}
}

func TestSetupRouter_RecoveryMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := log.New(&logBuf, "", 0)

	r := gin.New()
	r.Use(recoveryMiddleware(logger))
	r.GET("/panic", func(c *gin.Context) {
		panic("test panic")
	})

	req := httptest.NewRequest(http.MethodGet, "/panic", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d after panic, got %d", http.StatusInternalServerError, w.Code)
	}

	logOutput := logBuf.String()
	if !strings.Contains(logOutput, "PANIC") || !strings.Contains(logOutput, "test panic") {
		t.Errorf("expected panic log, got: %s", logOutput)
	}
}

func TestSetupRouter_NilLogger(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)

	auth.InitStore()
	cfg := RouterConfig{
		DB:          db,
		ResearchDir: researchDir,
		Templates:   templates,
		Logger:      nil,
	}
	r := SetupRouter(cfg)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestSetupRouter_PromptRoutes(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	cookies := authenticateRequest(t, r, db)

	article := &models.Article{
		Slug:         "prompt-test",
		Title:        "Prompt Test",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/prompt-test",
	}
	models.CreateArticle(db, article)

	articlePath := filepath.Join(researchDir, article.ResearchPath)
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)

	req := httptest.NewRequest(http.MethodGet, "/articles/prompt-test/prompts", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestSetupRouter_TrackingRoutes(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	cookies := authenticateRequest(t, r, db)

	article := &models.Article{
		Slug:         "tracking-test",
		Title:        "Tracking Test",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/tracking-test",
	}
	models.CreateArticle(db, article)

	req := httptest.NewRequest(http.MethodGet, "/articles/tracking-test/platform-status/twitter", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}
}

func TestSetupRouter_HealthCheck(t *testing.T) {
	db, cleanupDB := setupRouterTestDB(t)
	defer cleanupDB()
	researchDir, cleanupDir := setupTestResearchDir(t)
	defer cleanupDir()
	templates := setupRouteTestTemplates(t)
	r := setupTestRouter(t, db, researchDir, templates)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, `"status":"ok"`) {
		t.Errorf("expected health response, got: %s", body)
	}
}
