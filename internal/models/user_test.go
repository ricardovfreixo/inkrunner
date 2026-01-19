package models

import (
	"database/sql"
	"testing"
)

func TestCreateAndGetUser(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	u := &User{Username: "testuser"}
	password := "secret123"

	if err := CreateUser(db, u, password); err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	if u.ID == 0 {
		t.Error("expected ID to be set")
	}
	if u.PasswordHash == "" {
		t.Error("expected PasswordHash to be set")
	}
	if u.PasswordHash == password {
		t.Error("password should be hashed, not stored plaintext")
	}

	got, err := GetUser(db, u.ID)
	if err != nil {
		t.Fatalf("GetUser failed: %v", err)
	}

	if got.Username != "testuser" {
		t.Errorf("username mismatch: got %s", got.Username)
	}
}

func TestGetUserByUsername(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	u := &User{Username: "findme"}
	CreateUser(db, u, "password")

	got, err := GetUserByUsername(db, "findme")
	if err != nil {
		t.Fatalf("GetUserByUsername failed: %v", err)
	}

	if got.ID != u.ID {
		t.Errorf("ID mismatch: got %d, want %d", got.ID, u.ID)
	}
}

func TestCheckPassword(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	u := &User{Username: "passcheck"}
	password := "correctpassword"
	CreateUser(db, u, password)

	got, _ := GetUser(db, u.ID)

	if !got.CheckPassword("correctpassword") {
		t.Error("correct password should pass check")
	}
	if got.CheckPassword("wrongpassword") {
		t.Error("wrong password should fail check")
	}
}

func TestUpdateUserPassword(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	u := &User{Username: "passupdate"}
	CreateUser(db, u, "oldpassword")

	if err := UpdateUserPassword(db, u.ID, "newpassword"); err != nil {
		t.Fatalf("UpdateUserPassword failed: %v", err)
	}

	got, _ := GetUser(db, u.ID)
	if !got.CheckPassword("newpassword") {
		t.Error("new password should work after update")
	}
	if got.CheckPassword("oldpassword") {
		t.Error("old password should not work after update")
	}
}

func TestDeleteUser(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	u := &User{Username: "deleteme"}
	CreateUser(db, u, "password")

	if err := DeleteUser(db, u.ID); err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}

	_, err := GetUser(db, u.ID)
	if err != sql.ErrNoRows {
		t.Errorf("expected ErrNoRows, got %v", err)
	}
}

func TestUniqueUsername(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	CreateUser(db, &User{Username: "unique"}, "pass1")
	err := CreateUser(db, &User{Username: "unique"}, "pass2")

	if err == nil {
		t.Error("expected unique constraint error for duplicate username")
	}
}
