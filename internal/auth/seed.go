package auth

import (
	"database/sql"
	"log"
	"os"

	"inkrunner/internal/models"
)

func SeedAdminUser(db *sql.DB) error {
	var count int
	err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return err
	}

	if count > 0 {
		return nil
	}

	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if adminPassword == "" {
		log.Println("Warning: ADMIN_PASSWORD not set, skipping admin user creation")
		return nil
	}

	user := &models.User{Username: "admin"}
	if err := models.CreateUser(db, user, adminPassword); err != nil {
		return err
	}

	log.Println("Created admin user")
	return nil
}
