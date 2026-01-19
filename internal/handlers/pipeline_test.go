package handlers

import (
	"database/sql"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/database"
	"inkrunner/internal/models"
)

func setupPipelineTestDB(t *testing.T) *sql.DB {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	return db
}

func TestGenerateValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPipelineTestDB(t)
	defer db.Close()

	handler := NewPipelineHandler(db, nil)

	t.Run("generate without prompt returns error", func(t *testing.T) {
		form := url.Values{}

		req := httptest.NewRequest(http.MethodPost, "/articles/generate", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req

		handler.Generate(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["error"] != "Prompt is required" {
			t.Errorf("Expected error 'Prompt is required', got '%v'", response["error"])
		}
	})
}

func TestReview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPipelineTestDB(t)
	defer db.Close()

	tmpl := template.Must(template.New("pipeline_review").Parse(`{{ .Job.ID }} {{ .PRDContent }}`))
	tmpl = template.Must(tmpl.New("error").Parse(`{{ .Error }}`))

	handler := NewPipelineHandler(db, tmpl)

	t.Run("review existing job with templates", func(t *testing.T) {
		prdContent := "# Test PRD\n\nThis is test content"
		job := &models.PipelineJob{
			Prompt:     "Write about testing",
			Status:     models.PipelineStatusReviewing,
			PRDContent: &prdContent,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		req := httptest.NewRequest(http.MethodGet, "/articles/review/1", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: "1"},
		}

		handler.Review(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		body := w.Body.String()
		if !strings.Contains(body, "1") {
			t.Error("Expected response to contain job ID")
		}
		if !strings.Contains(body, "Test PRD") {
			t.Error("Expected response to contain PRD content")
		}
	})

	t.Run("review nonexistent job", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles/review/999", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: "999"},
		}

		handler.Review(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("review with invalid job ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/articles/review/invalid", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: "invalid"},
		}

		handler.Review(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestCancel(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("cancel reviewing job redirects to dashboard", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusReviewing,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusSeeOther {
			t.Errorf("Expected status %d, got %d", http.StatusSeeOther, w.Code)
		}

		if w.Header().Get("Location") != "/dashboard" {
			t.Errorf("Expected redirect to /dashboard, got %s", w.Header().Get("Location"))
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.Status != models.PipelineStatusCancelled {
			t.Errorf("Expected job status to be cancelled, got %s", updated.Status)
		}
		if updated.CompletedAt == nil {
			t.Error("Expected CompletedAt to be set")
		}
	})

	t.Run("cancel running job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		tmpDir := t.TempDir()
		handler := NewPipelineHandlerWithDir(db, nil, tmpDir)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusRunning,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobDir := tmpDir + "/job-" + strconv.FormatInt(job.ID, 10)
		os.MkdirAll(jobDir, 0755)
		os.WriteFile(jobDir+"/PRD.md", []byte("test content"), 0644)

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusSeeOther {
			t.Errorf("Expected status %d, got %d", http.StatusSeeOther, w.Code)
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.Status != models.PipelineStatusCancelled {
			t.Errorf("Expected job status to be cancelled, got %s", updated.Status)
		}
	})

	t.Run("cancel deletes pipeline directory", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		tmpDir := t.TempDir()
		handler := NewPipelineHandlerWithDir(db, nil, tmpDir)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusReviewing,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobDir := tmpDir + "/job-" + strconv.FormatInt(job.ID, 10)
		os.MkdirAll(jobDir, 0755)
		os.WriteFile(jobDir+"/PRD.md", []byte("test PRD content"), 0644)

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if _, err := os.Stat(jobDir); !os.IsNotExist(err) {
			t.Error("Expected job directory to be deleted")
		}
	})

	t.Run("cancel deletes linked article and research directory", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		tmpDir := t.TempDir()
		pipelineDir := tmpDir + "/pipeline"
		researchDir := tmpDir + "/research"
		os.MkdirAll(pipelineDir, 0755)
		os.MkdirAll(researchDir, 0755)

		handler := NewPipelineHandlerWithDirs(db, nil, pipelineDir, researchDir)

		article := &models.Article{
			Slug:         "test-article",
			Title:        "Test Article",
			ResearchPath: "2026/01/19/test-article",
		}
		if err := models.CreateArticle(db, article); err != nil {
			t.Fatalf("Failed to create article: %v", err)
		}

		articlePath := researchDir + "/" + article.ResearchPath
		os.MkdirAll(articlePath+"/wip", 0755)
		os.WriteFile(articlePath+"/wip/draft.md", []byte("draft content"), 0644)

		slug := "test-article"
		job := &models.PipelineJob{
			Prompt:      "Test prompt",
			Status:      models.PipelineStatusRunning,
			ArticleSlug: &slug,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if _, err := os.Stat(articlePath); !os.IsNotExist(err) {
			t.Error("Expected research directory to be deleted")
		}

		_, err := models.GetArticleBySlug(db, "test-article")
		if err != sql.ErrNoRows {
			t.Error("Expected article to be deleted from database")
		}
	})

	t.Run("cannot cancel completed job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusCompleted,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("cannot cancel failed job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusFailed,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("cannot cancel already cancelled job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusCancelled,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("cancel nonexistent job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/999/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: "999"},
		}

		handler.Cancel(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("can cancel queued job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusQueued,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusSeeOther {
			t.Errorf("Expected status %d, got %d", http.StatusSeeOther, w.Code)
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.Status != models.PipelineStatusCancelled {
			t.Errorf("Expected job status to be cancelled, got %s", updated.Status)
		}
	})

	t.Run("can cancel generating_prd job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusGeneratingPRD,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/cancel", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Cancel(c)

		if w.Code != http.StatusSeeOther {
			t.Errorf("Expected status %d, got %d", http.StatusSeeOther, w.Code)
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.Status != models.PipelineStatusCancelled {
			t.Errorf("Expected job status to be cancelled, got %s", updated.Status)
		}
	})
}

func TestRefine(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := setupPipelineTestDB(t)
	defer db.Close()

	handler := NewPipelineHandler(db, nil)

	t.Run("refine without content returns error", func(t *testing.T) {
		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusReviewing,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		form := url.Values{}

		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/refine", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Refine(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("cannot refine non-reviewing job", func(t *testing.T) {
		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusRunning,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		form := url.Values{}
		form.Add("prd_content", "New content")

		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/refine", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Refine(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})
}

func TestStart(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("cannot start job without content", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusReviewing,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/start", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Start(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["error"] != "PRD content is required before starting" {
			t.Errorf("Expected error about required PRD content, got '%v'", response["error"])
		}
	})

	t.Run("cannot start non-reviewing job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		prdContent := "# PRD Content"
		job := &models.PipelineJob{
			Prompt:     "Test prompt",
			Status:     models.PipelineStatusCompleted,
			PRDContent: &prdContent,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/start", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Start(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("cannot start when pipeline is busy", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		models.CreatePipelineJob(db, &models.PipelineJob{
			Prompt: "Running job",
			Status: models.PipelineStatusRunning,
		})

		prdContent := "# PRD Content"
		job := &models.PipelineJob{
			Prompt:     "Test prompt",
			Status:     models.PipelineStatusReviewing,
			PRDContent: &prdContent,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/start", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Start(c)

		if w.Code != http.StatusConflict {
			t.Errorf("Expected status %d, got %d", http.StatusConflict, w.Code)
		}

		var response map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatalf("Failed to parse response: %v", err)
		}

		if response["error"] != "Pipeline busy" {
			t.Errorf("Expected error 'Pipeline busy', got '%v'", response["error"])
		}
	})

	t.Run("start writes PRD to temp directory", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		tmpDir := t.TempDir()
		handler := NewPipelineHandlerWithDir(db, nil, tmpDir)

		prdContent := "# Test PRD\n\nThis is the PRD content."
		job := &models.PipelineJob{
			Prompt:     "Test prompt",
			Status:     models.PipelineStatusReviewing,
			PRDContent: &prdContent,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/start", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Start(c)

		prdPath := tmpDir + "/job-" + jobIDStr + "/PRD.md"
		content, err := os.ReadFile(prdPath)
		if err != nil {
			t.Fatalf("Failed to read PRD file: %v", err)
		}

		if string(content) != prdContent {
			t.Errorf("PRD content mismatch: got %q, want %q", string(content), prdContent)
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.Status != models.PipelineStatusRunning && updated.Status != models.PipelineStatusFailed {
			t.Errorf("Expected job status to be running or failed, got %s", updated.Status)
		}
		if updated.StartedAt == nil {
			t.Error("Expected StartedAt to be set")
		}
	})
}

func TestBuildClaudePrompt(t *testing.T) {
	prompt := buildClaudePrompt("Write an article about Go concurrency")

	if !strings.Contains(prompt, "Go concurrency") {
		t.Error("Expected prompt to contain user's topic")
	}

	if !strings.Contains(prompt, "PRD") {
		t.Error("Expected prompt to mention PRD")
	}

	if !strings.Contains(prompt, "Execution: sequential") {
		t.Error("Expected prompt to contain execution metadata")
	}

	if !strings.Contains(prompt, "Model: sonnet") || !strings.Contains(prompt, "Model: opus") {
		t.Error("Expected prompt to contain model specifications")
	}

	if !strings.Contains(prompt, "Acceptance:") {
		t.Error("Expected prompt to contain acceptance criteria")
	}
}

func TestNewPipelineHandlerWithDir(t *testing.T) {
	db := setupPipelineTestDB(t)
	defer db.Close()

	customDir := "/custom/pipeline/dir"
	handler := NewPipelineHandlerWithDir(db, nil, customDir)

	if handler.pipelineDir != customDir {
		t.Errorf("Expected pipelineDir to be '%s', got '%s'", customDir, handler.pipelineDir)
	}
	if handler.researchDir != "research" {
		t.Errorf("Expected researchDir to be 'research', got '%s'", handler.researchDir)
	}
}

func TestNewPipelineHandlerWithDirs(t *testing.T) {
	db := setupPipelineTestDB(t)
	defer db.Close()

	pipelineDir := "/custom/pipeline"
	researchDir := "/custom/research"
	handler := NewPipelineHandlerWithDirs(db, nil, pipelineDir, researchDir)

	if handler.pipelineDir != pipelineDir {
		t.Errorf("Expected pipelineDir to be '%s', got '%s'", pipelineDir, handler.pipelineDir)
	}
	if handler.researchDir != researchDir {
		t.Errorf("Expected researchDir to be '%s', got '%s'", researchDir, handler.researchDir)
	}
}

func TestBuildRefinementPrompt(t *testing.T) {
	prdContent := "# Test PRD\n\n## Feature\n\n- [ ] Task 1"
	prompt := buildRefinementPrompt(prdContent)

	if !strings.Contains(prompt, prdContent) {
		t.Error("Expected refinement prompt to contain original PRD content")
	}

	if !strings.Contains(prompt, "Clean up and improve this PRD") {
		t.Error("Expected refinement prompt to contain cleanup instruction")
	}

	if !strings.Contains(prompt, "preserving the user's intent") {
		t.Error("Expected refinement prompt to preserve user intent")
	}

	if !strings.Contains(prompt, "ralph execution") {
		t.Error("Expected refinement prompt to mention ralph compatibility")
	}
}

func TestDismiss(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("dismiss completed job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusCompleted,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/dismiss", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusSeeOther {
			t.Errorf("Expected status %d, got %d", http.StatusSeeOther, w.Code)
		}

		if w.Header().Get("Location") != "/dashboard" {
			t.Errorf("Expected redirect to /dashboard, got %s", w.Header().Get("Location"))
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.DismissedAt == nil {
			t.Error("Expected DismissedAt to be set")
		}
	})

	t.Run("dismiss failed job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusFailed,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/dismiss", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusSeeOther {
			t.Errorf("Expected status %d, got %d", http.StatusSeeOther, w.Code)
		}

		updated, _ := models.GetPipelineJob(db, job.ID)
		if updated.DismissedAt == nil {
			t.Error("Expected DismissedAt to be set")
		}
	})

	t.Run("cannot dismiss running job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusRunning,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/dismiss", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("cannot dismiss reviewing job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusReviewing,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/dismiss", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("dismiss nonexistent job", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/999/dismiss", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: "999"},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status %d, got %d", http.StatusNotFound, w.Code)
		}
	})

	t.Run("dismiss with invalid job ID", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/invalid/dismiss", nil)
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: "invalid"},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusBadRequest {
			t.Errorf("Expected status %d, got %d", http.StatusBadRequest, w.Code)
		}
	})

	t.Run("dismiss with HTMX request returns HX-Redirect header", func(t *testing.T) {
		db := setupPipelineTestDB(t)
		defer db.Close()

		handler := NewPipelineHandler(db, nil)

		job := &models.PipelineJob{
			Prompt: "Test prompt",
			Status: models.PipelineStatusCompleted,
		}
		if err := models.CreatePipelineJob(db, job); err != nil {
			t.Fatalf("Failed to create test job: %v", err)
		}

		jobIDStr := strconv.FormatInt(job.ID, 10)
		req := httptest.NewRequest(http.MethodPost, "/articles/pipeline/"+jobIDStr+"/dismiss", nil)
		req.Header.Set("HX-Request", "true")
		w := httptest.NewRecorder()

		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{
			{Key: "job_id", Value: jobIDStr},
		}

		handler.Dismiss(c)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
		}

		if w.Header().Get("HX-Redirect") != "/dashboard" {
			t.Errorf("Expected HX-Redirect to /dashboard, got %s", w.Header().Get("HX-Redirect"))
		}
	})
}
