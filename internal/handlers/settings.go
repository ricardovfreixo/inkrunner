package handlers

import (
	"database/sql"
	"html/template"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

const AppVersion = "0.1.0"

type SettingsHandler struct {
	db        *sql.DB
	templates *template.Template
}

func NewSettingsHandler(db *sql.DB, templates *template.Template) *SettingsHandler {
	return &SettingsHandler{db: db, templates: templates}
}

type SettingsData struct {
	WebsitePath string
	AppVersion  string
	Error       string
	Success     string
}

func (h *SettingsHandler) Settings(c *gin.Context) {
	data := SettingsData{
		WebsitePath: os.Getenv("WEBSITE_PATH"),
		AppVersion:  AppVersion,
	}

	if data.WebsitePath == "" {
		data.WebsitePath = "/support/coredatalabs/"
	}

	h.templates.ExecuteTemplate(c.Writer, "settings", data)
}

func (h *SettingsHandler) ChangePassword(c *gin.Context) {
	userID, exists := c.Get("user_id")
	if !exists {
		c.Redirect(http.StatusFound, "/login")
		return
	}

	currentPassword := c.PostForm("current_password")
	newPassword := c.PostForm("new_password")
	confirmPassword := c.PostForm("confirm_password")

	data := SettingsData{
		WebsitePath: os.Getenv("WEBSITE_PATH"),
		AppVersion:  AppVersion,
	}

	if data.WebsitePath == "" {
		data.WebsitePath = "/support/coredatalabs/"
	}

	if currentPassword == "" || newPassword == "" || confirmPassword == "" {
		data.Error = "All password fields are required"
		h.templates.ExecuteTemplate(c.Writer, "settings", data)
		return
	}

	if newPassword != confirmPassword {
		data.Error = "New passwords do not match"
		h.templates.ExecuteTemplate(c.Writer, "settings", data)
		return
	}

	if len(newPassword) < 8 {
		data.Error = "Password must be at least 8 characters"
		h.templates.ExecuteTemplate(c.Writer, "settings", data)
		return
	}

	user, err := models.GetUser(h.db, userID.(int64))
	if err != nil {
		data.Error = "Failed to load user"
		h.templates.ExecuteTemplate(c.Writer, "settings", data)
		return
	}

	if !user.CheckPassword(currentPassword) {
		data.Error = "Current password is incorrect"
		h.templates.ExecuteTemplate(c.Writer, "settings", data)
		return
	}

	if err := models.UpdateUserPassword(h.db, user.ID, newPassword); err != nil {
		data.Error = "Failed to update password"
		h.templates.ExecuteTemplate(c.Writer, "settings", data)
		return
	}

	data.Success = "Password updated successfully"
	h.templates.ExecuteTemplate(c.Writer, "settings", data)
}
