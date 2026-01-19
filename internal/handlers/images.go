package handlers

import (
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

type ImageHandler struct {
	db          *sql.DB
	researchDir string
}

func NewImageHandler(db *sql.DB, researchDir string) *ImageHandler {
	return &ImageHandler{db: db, researchDir: researchDir}
}

func (h *ImageHandler) UploadImage(c *gin.Context) {
	slug := c.Param("slug")
	orderStr := c.Param("order")

	order, err := strconv.Atoi(orderStr)
	if err != nil || (order != 1 && order != 2) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Order must be 1 or 2"})
		return
	}

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	file, header, err := c.Request.FormFile("image")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No image file provided"})
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file type. Allowed: jpg, png, webp"})
		return
	}

	prompt, err := models.GetImagePromptByArticleAndOrder(h.db, article.ID, order)
	if err == sql.ErrNoRows {
		prompt = &models.ImagePrompt{
			ArticleID: article.ID,
			Prompt:    "",
			Order:     order,
		}
		if err := models.CreateImagePrompt(h.db, prompt); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create image prompt record"})
			return
		}
	} else if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load image prompt"})
		return
	}

	articlePath := filepath.Join(h.researchDir, article.ResearchPath)
	imagesDir := filepath.Join(articlePath, "images")

	if err := os.MkdirAll(imagesDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create images directory"})
		return
	}

	if prompt.ImagePath != "" {
		oldPath := filepath.Join(h.researchDir, prompt.ImagePath)
		os.Remove(oldPath)
	}

	filename := fmt.Sprintf("image_%d%s", order, ext)
	fullPath := filepath.Join(imagesDir, filename)

	dst, err := os.Create(fullPath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create file"})
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, file); err != nil {
		os.Remove(fullPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save file"})
		return
	}

	relativePath := filepath.Join(article.ResearchPath, "images", filename)
	if err := models.UpdateImagePromptPath(h.db, prompt.ID, relativePath); err != nil {
		os.Remove(fullPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update image path"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":     "uploaded",
		"image_path": relativePath,
		"image_url":  "/static/images/" + slug + "/" + filename,
	})
}

func (h *ImageHandler) DeleteImage(c *gin.Context) {
	slug := c.Param("slug")
	orderStr := c.Param("order")

	order, err := strconv.Atoi(orderStr)
	if err != nil || (order != 1 && order != 2) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Order must be 1 or 2"})
		return
	}

	article, err := models.GetArticleBySlug(h.db, slug)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load article"})
		return
	}

	prompt, err := models.GetImagePromptByArticleAndOrder(h.db, article.ID, order)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Image prompt not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load image prompt"})
		return
	}

	if prompt.ImagePath == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "No image to delete"})
		return
	}

	fullPath := filepath.Join(h.researchDir, prompt.ImagePath)
	os.Remove(fullPath)

	if err := models.UpdateImagePromptPath(h.db, prompt.ID, ""); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update image path"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ImageHandler) ServeImage(c *gin.Context) {
	slug := c.Param("slug")
	filename := c.Param("filename")

	if strings.Contains(filename, "..") || strings.Contains(slug, "..") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid path"})
		return
	}

	article, err := models.GetArticleBySlug(h.db, slug)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Article not found"})
		return
	}

	imagePath := filepath.Join(h.researchDir, article.ResearchPath, "images", filename)

	if _, err := os.Stat(imagePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": "Image not found"})
		return
	}

	c.File(imagePath)
}
