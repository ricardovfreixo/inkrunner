package handlers

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/database"
	"inkrunner/internal/models"
)

func setupImageTestDB(t *testing.T) (*os.File, func()) {
	tmpFile, err := os.CreateTemp("", "images_test_*.db")
	if err != nil {
		t.Fatal(err)
	}

	db, err := database.Open(tmpFile.Name())
	if err != nil {
		os.Remove(tmpFile.Name())
		t.Fatal(err)
	}

	return tmpFile, func() {
		db.Close()
		os.Remove(tmpFile.Name())
	}
}

func createTestImage(format string) ([]byte, string) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for x := 0; x < 100; x++ {
		for y := 0; y < 100; y++ {
			img.Set(x, y, color.RGBA{255, 128, 0, 255})
		}
	}

	var buf bytes.Buffer
	var contentType string

	switch format {
	case "png":
		png.Encode(&buf, img)
		contentType = "image/png"
	default:
		jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80})
		contentType = "image/jpeg"
	}

	return buf.Bytes(), contentType
}

func createMultipartRequest(filename, fieldname string, fileContent []byte, contentType string) (*http.Request, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	h := make(map[string][]string)
	h["Content-Disposition"] = []string{`form-data; name="` + fieldname + `"; filename="` + filename + `"`}
	h["Content-Type"] = []string{contentType}

	part, err := writer.CreatePart(h)
	if err != nil {
		return nil, err
	}

	if _, err := io.Copy(part, bytes.NewReader(fileContent)); err != nil {
		return nil, err
	}

	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req, nil
}

func TestUploadImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tmpDB, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()

	researchDir, err := os.MkdirTemp("", "research_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(researchDir)

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "media"), 0755)
	os.MkdirAll(filepath.Join(articlePath, "images"), 0755)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	if err := models.CreateArticle(db, article); err != nil {
		t.Fatal(err)
	}

	handler := NewImageHandler(db, researchDir)

	imgData, contentType := createTestImage("jpeg")

	req, err := createMultipartRequest("test.jpg", "image", imgData, contentType)
	if err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "1"},
	}

	handler.UploadImage(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	if resp["status"] != "uploaded" {
		t.Errorf("expected status 'uploaded', got %v", resp["status"])
	}

	imagePath := filepath.Join(articlePath, "images", "image_1.jpg")
	if _, err := os.Stat(imagePath); os.IsNotExist(err) {
		t.Errorf("image file not created at %s", imagePath)
	}

	prompt, err := models.GetImagePromptByArticleAndOrder(db, article.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if prompt.ImagePath == "" {
		t.Error("expected ImagePath to be set")
	}

	_ = tmpDB
}

func TestUploadImage_PNG(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()

	researchDir, err := os.MkdirTemp("", "research_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(researchDir)

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	handler := NewImageHandler(db, researchDir)

	imgData, contentType := createTestImage("png")

	req, _ := createMultipartRequest("test.png", "image", imgData, contentType)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "2"},
	}

	handler.UploadImage(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	imagePath := filepath.Join(articlePath, "images", "image_2.png")
	if _, err := os.Stat(imagePath); os.IsNotExist(err) {
		t.Errorf("PNG image file not created at %s", imagePath)
	}
}

func TestUploadImage_InvalidOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	handler := NewImageHandler(db, researchDir)

	imgData, contentType := createTestImage("jpeg")
	req, _ := createMultipartRequest("test.jpg", "image", imgData, contentType)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "3"},
	}

	handler.UploadImage(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}
}

func TestUploadImage_ArticleNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	handler := NewImageHandler(db, researchDir)

	imgData, contentType := createTestImage("jpeg")
	req, _ := createMultipartRequest("test.jpg", "image", imgData, contentType)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: "nonexistent"},
		{Key: "order", Value: "1"},
	}

	handler.UploadImage(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestUploadImage_InvalidFileType(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	os.MkdirAll(filepath.Join(articlePath, "wip"), 0755)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	handler := NewImageHandler(db, researchDir)

	req, _ := createMultipartRequest("test.txt", "image", []byte("not an image"), "text/plain")

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "1"},
	}

	handler.UploadImage(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", w.Code)
	}

	var resp map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["error"] == nil {
		t.Error("expected error message")
	}
}

func TestDeleteImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	imagesDir := filepath.Join(articlePath, "images")
	os.MkdirAll(imagesDir, 0755)

	imagePath := filepath.Join(imagesDir, "image_1.jpg")
	os.WriteFile(imagePath, []byte("fake image data"), 0644)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	prompt := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "test prompt",
		Order:     1,
	}
	models.CreateImagePrompt(db, prompt)
	models.UpdateImagePromptPath(db, prompt.ID, "2026/01/19/test-article/images/image_1.jpg")

	handler := NewImageHandler(db, researchDir)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/delete", nil)
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "1"},
	}

	handler.DeleteImage(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	if _, err := os.Stat(imagePath); !os.IsNotExist(err) {
		t.Error("expected image file to be deleted")
	}

	updatedPrompt, _ := models.GetImagePromptByArticleAndOrder(db, article.ID, 1)
	if updatedPrompt.ImagePath != "" {
		t.Errorf("expected ImagePath to be empty, got %s", updatedPrompt.ImagePath)
	}
}

func TestDeleteImage_NoImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	prompt := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "test prompt",
		Order:     1,
	}
	models.CreateImagePrompt(db, prompt)

	handler := NewImageHandler(db, researchDir)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/delete", nil)
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "1"},
	}

	handler.DeleteImage(c)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}
}

func TestServeImage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	imagesDir := filepath.Join(articlePath, "images")
	os.MkdirAll(imagesDir, 0755)

	imgData, _ := createTestImage("jpeg")
	imagePath := filepath.Join(imagesDir, "image_1.jpg")
	os.WriteFile(imagePath, imgData, 0644)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	handler := NewImageHandler(db, researchDir)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/image", nil)
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "filename", Value: "image_1.jpg"},
	}

	handler.ServeImage(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	if w.Body.Len() == 0 {
		t.Error("expected image data in response")
	}
}

func TestServeImage_PathTraversal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	handler := NewImageHandler(db, researchDir)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/image", nil)
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "filename", Value: "../../../etc/passwd"},
	}

	handler.ServeImage(c)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected status 400 for path traversal, got %d", w.Code)
	}
}

func TestUploadImage_ReplacesExisting(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, cleanup := setupImageTestDB(t)
	defer cleanup()

	db := database.DB()
	researchDir, _ := os.MkdirTemp("", "research_test_*")
	defer os.RemoveAll(researchDir)

	articlePath := filepath.Join(researchDir, "2026", "01", "19", "test-article")
	imagesDir := filepath.Join(articlePath, "images")
	os.MkdirAll(imagesDir, 0755)

	oldImagePath := filepath.Join(imagesDir, "image_1.jpg")
	os.WriteFile(oldImagePath, []byte("old image data"), 0644)

	article := &models.Article{
		Slug:         "test-article",
		Title:        "Test Article",
		Status:       models.StatusDraft,
		ResearchPath: "2026/01/19/test-article",
	}
	models.CreateArticle(db, article)

	prompt := &models.ImagePrompt{
		ArticleID: article.ID,
		Prompt:    "test prompt",
		Order:     1,
	}
	models.CreateImagePrompt(db, prompt)
	models.UpdateImagePromptPath(db, prompt.ID, "2026/01/19/test-article/images/image_1.jpg")

	handler := NewImageHandler(db, researchDir)

	imgData, contentType := createTestImage("png")
	req, _ := createMultipartRequest("new.png", "image", imgData, contentType)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{
		{Key: "slug", Value: "test-article"},
		{Key: "order", Value: "1"},
	}

	handler.UploadImage(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	newImagePath := filepath.Join(imagesDir, "image_1.png")
	if _, err := os.Stat(newImagePath); os.IsNotExist(err) {
		t.Errorf("new image file not created at %s", newImagePath)
	}

	if _, err := os.Stat(oldImagePath); !os.IsNotExist(err) {
		t.Error("expected old image file to be deleted")
	}
}
