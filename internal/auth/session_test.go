package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInitStore(t *testing.T) {
	InitStore()
	s := Store()
	if s == nil {
		t.Error("expected store to be initialized")
	}
}

func TestGetSession(t *testing.T) {
	InitStore()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	session, err := GetSession(req)
	if err != nil {
		t.Fatalf("GetSession failed: %v", err)
	}
	if session == nil {
		t.Error("expected session to be returned")
	}
}

func TestSetAndGetUserID(t *testing.T) {
	InitStore()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	session, _ := GetSession(req)

	SetUserID(session, 42)
	id, ok := GetUserID(session)
	if !ok {
		t.Error("expected user ID to be present")
	}
	if id != 42 {
		t.Errorf("expected user ID 42, got %d", id)
	}
}

func TestGetUserIDMissing(t *testing.T) {
	InitStore()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	session, _ := GetSession(req)

	_, ok := GetUserID(session)
	if ok {
		t.Error("expected user ID to be missing from fresh session")
	}
}

func TestClearSession(t *testing.T) {
	InitStore()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	session, _ := GetSession(req)

	SetUserID(session, 42)
	ClearSession(session)

	_, ok := GetUserID(session)
	if ok {
		t.Error("expected user ID to be cleared")
	}
	if session.Options.MaxAge != -1 {
		t.Error("expected MaxAge to be -1 after clear")
	}
}
