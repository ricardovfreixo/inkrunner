package auth

import (
	"database/sql"
	"os"
	"testing"

	"inkrunner/internal/database"
	"inkrunner/internal/models"

	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) (*sql.DB, func()) {
	t.Helper()
	dbPath := "test_auth_seed.db"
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

func TestSeedAdminUserCreatesUser(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	os.Setenv("ADMIN_PASSWORD", "testpassword")
	defer os.Unsetenv("ADMIN_PASSWORD")

	if err := SeedAdminUser(db); err != nil {
		t.Fatalf("SeedAdminUser failed: %v", err)
	}

	user, err := models.GetUserByUsername(db, "admin")
	if err != nil {
		t.Fatalf("failed to get admin user: %v", err)
	}
	if user.Username != "admin" {
		t.Errorf("expected username 'admin', got %s", user.Username)
	}
	if !user.CheckPassword("testpassword") {
		t.Error("password check failed")
	}
}

func TestSeedAdminUserSkipsIfUserExists(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	user := &models.User{Username: "existing"}
	models.CreateUser(db, user, "existingpass")

	os.Setenv("ADMIN_PASSWORD", "newpassword")
	defer os.Unsetenv("ADMIN_PASSWORD")

	if err := SeedAdminUser(db); err != nil {
		t.Fatalf("SeedAdminUser failed: %v", err)
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count != 1 {
		t.Errorf("expected 1 user, got %d", count)
	}
}

func TestSeedAdminUserSkipsWithoutPassword(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	os.Unsetenv("ADMIN_PASSWORD")

	if err := SeedAdminUser(db); err != nil {
		t.Fatalf("SeedAdminUser failed: %v", err)
	}

	var count int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count != 0 {
		t.Errorf("expected 0 users when ADMIN_PASSWORD not set, got %d", count)
	}
}
