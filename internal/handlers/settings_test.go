package handlers

import (
	"database/sql"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/auth"
	"inkrunner/internal/database"
	"inkrunner/internal/models"

	_ "modernc.org/sqlite"
)

func setupSettingsTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_settings.db"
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

func setupSettingsTemplates(t *testing.T) *template.Template {
	t.Helper()

	tmpl := template.New("")
	tmpl, err := tmpl.Parse(`
{{ define "base" }}<!DOCTYPE html><html><body>{{ block "content" . }}{{ end }}</body></html>{{ end }}

{{ define "settings" }}{{ template "base" . }}{{ end }}

{{ define "content" }}
<div>Version: {{ .AppVersion }}</div>
<div>WebsitePath: {{ .WebsitePath }}</div>
{{ if .Error }}<div class="error">{{ .Error }}</div>{{ end }}
{{ if .Success }}<div class="success">{{ .Success }}</div>{{ end }}
{{ end }}
`)
	if err != nil {
		t.Fatalf("failed to parse test templates: %v", err)
	}

	return tmpl
}

func TestSettings_RendersPage(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.GET("/settings", handler.Settings)

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "Version:") {
		t.Error("expected version in response")
	}
	if !strings.Contains(string(body), AppVersion) {
		t.Errorf("expected version %s in response", AppVersion)
	}
}

func TestSettings_ShowsWebsitePath(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	testPath := "/custom/website/path"
	os.Setenv("WEBSITE_PATH", testPath)
	defer os.Unsetenv("WEBSITE_PATH")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.GET("/settings", handler.Settings)

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), testPath) {
		t.Errorf("expected website path %s in response", testPath)
	}
}

func TestSettings_DefaultWebsitePath(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	os.Unsetenv("WEBSITE_PATH")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.GET("/settings", handler.Settings)

	req := httptest.NewRequest(http.MethodGet, "/settings", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "/support/coredatalabs/") {
		t.Error("expected default website path in response")
	}
}

func TestChangePassword_Success(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	auth.InitStore()

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "oldpassword123")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", user.ID)
		c.Next()
	})
	r.POST("/settings/password", handler.ChangePassword)

	form := url.Values{}
	form.Add("current_password", "oldpassword123")
	form.Add("new_password", "newpassword456")
	form.Add("confirm_password", "newpassword456")

	req := httptest.NewRequest(http.MethodPost, "/settings/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "success") {
		t.Error("expected success message in response")
	}

	updatedUser, _ := models.GetUser(db, user.ID)
	if !updatedUser.CheckPassword("newpassword456") {
		t.Error("password was not updated")
	}
}

func TestChangePassword_WrongCurrentPassword(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	auth.InitStore()

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "oldpassword123")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", user.ID)
		c.Next()
	})
	r.POST("/settings/password", handler.ChangePassword)

	form := url.Values{}
	form.Add("current_password", "wrongpassword")
	form.Add("new_password", "newpassword456")
	form.Add("confirm_password", "newpassword456")

	req := httptest.NewRequest(http.MethodPost, "/settings/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "Current password is incorrect") {
		t.Error("expected 'Current password is incorrect' error")
	}
}

func TestChangePassword_PasswordMismatch(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	auth.InitStore()

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "oldpassword123")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", user.ID)
		c.Next()
	})
	r.POST("/settings/password", handler.ChangePassword)

	form := url.Values{}
	form.Add("current_password", "oldpassword123")
	form.Add("new_password", "newpassword456")
	form.Add("confirm_password", "differentpassword")

	req := httptest.NewRequest(http.MethodPost, "/settings/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "New passwords do not match") {
		t.Error("expected password mismatch error")
	}
}

func TestChangePassword_TooShort(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	auth.InitStore()

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "oldpassword123")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", user.ID)
		c.Next()
	})
	r.POST("/settings/password", handler.ChangePassword)

	form := url.Values{}
	form.Add("current_password", "oldpassword123")
	form.Add("new_password", "short")
	form.Add("confirm_password", "short")

	req := httptest.NewRequest(http.MethodPost, "/settings/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "at least 8 characters") {
		t.Error("expected password length error")
	}
}

func TestChangePassword_MissingFields(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	auth.InitStore()

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "oldpassword123")

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", user.ID)
		c.Next()
	})
	r.POST("/settings/password", handler.ChangePassword)

	form := url.Values{}
	form.Add("current_password", "oldpassword123")

	req := httptest.NewRequest(http.MethodPost, "/settings/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	if !strings.Contains(string(body), "All password fields are required") {
		t.Error("expected required fields error")
	}
}

func TestChangePassword_NoSession(t *testing.T) {
	db, cleanup := setupSettingsTestDB(t)
	defer cleanup()

	auth.InitStore()

	tmpl := setupSettingsTemplates(t)
	handler := NewSettingsHandler(db, tmpl)

	r := gin.New()
	r.POST("/settings/password", handler.ChangePassword)

	form := url.Values{}
	form.Add("current_password", "oldpassword123")
	form.Add("new_password", "newpassword456")
	form.Add("confirm_password", "newpassword456")

	req := httptest.NewRequest(http.MethodPost, "/settings/password", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect 302, got %d", w.Code)
	}

	location := w.Header().Get("Location")
	if location != "/login" {
		t.Errorf("expected redirect to /login, got %s", location)
	}
}
