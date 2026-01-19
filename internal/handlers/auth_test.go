package handlers

import (
	"database/sql"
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

func init() {
	gin.SetMode(gin.TestMode)
}

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_handlers.db"
	os.Remove(dbPath)
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	_, _ = db.Exec("PRAGMA foreign_keys = ON")
	if err := database.Migrate(db); err != nil {
		t.Fatalf("failed to migrate: %v", err)
	}
	db.Exec("DELETE FROM platform_versions")
	db.Exec("DELETE FROM image_prompts")
	db.Exec("DELETE FROM articles")
	db.Exec("DELETE FROM users")
	return db, func() {
		db.Close()
		os.Remove(dbPath)
	}
}

func setupRouter(db *sql.DB) *gin.Engine {
	r := gin.New()
	templates, _ := LoadTemplates("../templates")
	r.SetHTMLTemplate(templates)
	auth.InitStore()
	h := NewAuthHandler(db)
	r.GET("/login", h.LoginPage)
	r.POST("/login", h.Login)
	r.GET("/logout", h.Logout)
	return r
}

func TestLoginPageRendersForm(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := setupRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "username") || !strings.Contains(body, "password") {
		t.Error("expected login form fields in response")
	}
}

func TestLoginWithValidCredentials(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := setupRouter(db)

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "testpass")

	form := url.Values{}
	form.Add("username", "testuser")
	form.Add("password", "testpass")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusFound {
		t.Errorf("expected redirect %d, got %d", http.StatusFound, w.Code)
	}

	location := w.Header().Get("Location")
	if location != "/" {
		t.Errorf("expected redirect to /, got %s", location)
	}

	cookies := w.Header().Get("Set-Cookie")
	if cookies == "" {
		t.Error("expected session cookie to be set")
	}
}

func TestLoginWithInvalidCredentials(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := setupRouter(db)

	user := &models.User{Username: "testuser"}
	models.CreateUser(db, user, "testpass")

	form := url.Values{}
	form.Add("username", "testuser")
	form.Add("password", "wrongpass")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Invalid") {
		t.Error("expected error message in response")
	}
}

func TestLoginWithNonexistentUser(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := setupRouter(db)

	form := url.Values{}
	form.Add("username", "nonexistent")
	form.Add("password", "anypass")

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d, got %d", http.StatusUnauthorized, w.Code)
	}
}

func TestLogoutClearsSession(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()
	r := setupRouter(db)

	req := httptest.NewRequest(http.MethodGet, "/logout", nil)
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
