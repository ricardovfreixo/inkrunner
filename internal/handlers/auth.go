package handlers

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/auth"
	"inkrunner/internal/models"
)

type AuthHandler struct {
	db *sql.DB
}

func NewAuthHandler(db *sql.DB) *AuthHandler {
	return &AuthHandler{db: db}
}

func (h *AuthHandler) LoginPage(c *gin.Context) {
	c.HTML(http.StatusOK, "login", gin.H{})
}

func (h *AuthHandler) Login(c *gin.Context) {
	username := c.PostForm("username")
	password := c.PostForm("password")

	user, err := models.GetUserByUsername(h.db, username)
	if err != nil || !user.CheckPassword(password) {
		c.HTML(http.StatusUnauthorized, "login", gin.H{
			"Error": "Invalid username or password",
		})
		return
	}

	session, err := auth.GetSession(c.Request)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "login", gin.H{
			"Error": "Session error",
		})
		return
	}

	auth.SetUserID(session, user.ID)
	if err := session.Save(c.Request, c.Writer); err != nil {
		c.HTML(http.StatusInternalServerError, "login", gin.H{
			"Error": "Failed to save session",
		})
		return
	}

	c.Redirect(http.StatusFound, "/")
}

func (h *AuthHandler) Logout(c *gin.Context) {
	session, err := auth.GetSession(c.Request)
	if err == nil {
		auth.ClearSession(session)
		session.Save(c.Request, c.Writer)
	}
	c.Redirect(http.StatusFound, "/login")
}
