package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func TestRequireAuthRedirectsUnauthenticated(t *testing.T) {
	InitStore()

	r := gin.New()
	r.Use(RequireAuth())
	r.GET("/protected", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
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

func TestRequireAuthAllowsAuthenticated(t *testing.T) {
	InitStore()

	r := gin.New()
	r.Use(RequireAuth())
	r.GET("/protected", func(c *gin.Context) {
		userID, _ := c.Get("user_id")
		c.JSON(http.StatusOK, gin.H{"user_id": userID})
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()

	session, _ := GetSession(req)
	SetUserID(session, 123)
	session.Save(req, w)

	req.Header.Set("Cookie", w.Header().Get("Set-Cookie"))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req)

	if w2.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, w2.Code)
	}
}

func TestRequireAuthSetsUserIDInContext(t *testing.T) {
	InitStore()

	var capturedUserID interface{}
	r := gin.New()
	r.Use(RequireAuth())
	r.GET("/protected", func(c *gin.Context) {
		capturedUserID, _ = c.Get("user_id")
		c.String(http.StatusOK, "ok")
	})

	req := httptest.NewRequest(http.MethodGet, "/protected", nil)
	w := httptest.NewRecorder()

	session, _ := GetSession(req)
	SetUserID(session, int64(456))
	session.Save(req, w)

	req.Header.Set("Cookie", w.Header().Get("Set-Cookie"))
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req)

	if capturedUserID != int64(456) {
		t.Errorf("expected user_id 456, got %v", capturedUserID)
	}
}
