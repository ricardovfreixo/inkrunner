package pipeline

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"inkrunner/internal/database"
	"inkrunner/internal/models"
)

func setupTestDB(t *testing.T) *sql.DB {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	return db
}

func TestNewMonitor(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	m := NewMonitor(db, ".pipeline", nil)

	if m.db != db {
		t.Error("Expected db to be set")
	}
	if m.pipelineDir != ".pipeline" {
		t.Errorf("Expected pipelineDir to be '.pipeline', got '%s'", m.pipelineDir)
	}
	if m.interval != 5*time.Second {
		t.Errorf("Expected interval to be 5s, got %v", m.interval)
	}
	if m.logger == nil {
		t.Error("Expected logger to be set")
	}
}

func TestMonitorStartStop(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	m := NewMonitor(db, ".pipeline", nil)
	m.interval = 10 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		m.Start(ctx)
		close(done)
	}()

	time.Sleep(30 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(100 * time.Millisecond):
		t.Error("Monitor did not stop in time")
	}
}

func TestCheckJobCompletedSuccess(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	job := &models.PipelineJob{
		Prompt: "Test prompt",
		Status: models.PipelineStatusRunning,
	}
	now := time.Now()
	job.StartedAt = &now
	if err := models.CreatePipelineJob(db, job); err != nil {
		t.Fatalf("Failed to create test job: %v", err)
	}

	jobDir := filepath.Join(tmpDir, "job-"+strconv.FormatInt(job.ID, 10))
	if err := os.MkdirAll(jobDir, 0755); err != nil {
		t.Fatalf("Failed to create job dir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(jobDir, "ralph.pid"), []byte("99999999"), 0644); err != nil {
		t.Fatalf("Failed to write PID file: %v", err)
	}

	if err := os.WriteFile(filepath.Join(jobDir, "article.md"), []byte("# Article"), 0644); err != nil {
		t.Fatalf("Failed to write article: %v", err)
	}

	progress := RalphProgress{
		Features: []FeatureProgress{
			{Name: "Research", Status: "completed"},
			{Name: "Writing", Status: "completed"},
		},
	}
	progressBytes, _ := json.Marshal(progress)
	if err := os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644); err != nil {
		t.Fatalf("Failed to write progress.json: %v", err)
	}

	m.checkJob(job)

	updated, err := models.GetPipelineJob(db, job.ID)
	if err != nil {
		t.Fatalf("Failed to get updated job: %v", err)
	}

	if updated.Status != models.PipelineStatusCompleted {
		t.Errorf("Expected status to be completed, got %s", updated.Status)
	}
	if updated.CompletedAt == nil {
		t.Error("Expected CompletedAt to be set")
	}
}

func TestCheckJobFailed(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	job := &models.PipelineJob{
		Prompt: "Test prompt",
		Status: models.PipelineStatusRunning,
	}
	now := time.Now()
	job.StartedAt = &now
	if err := models.CreatePipelineJob(db, job); err != nil {
		t.Fatalf("Failed to create test job: %v", err)
	}

	jobDir := filepath.Join(tmpDir, "job-"+strconv.FormatInt(job.ID, 10))
	if err := os.MkdirAll(filepath.Join(jobDir, ".ralph"), 0755); err != nil {
		t.Fatalf("Failed to create job dir: %v", err)
	}

	if err := os.WriteFile(filepath.Join(jobDir, "ralph.pid"), []byte("99999999"), 0644); err != nil {
		t.Fatalf("Failed to write PID file: %v", err)
	}

	progress := RalphProgress{
		Features: []FeatureProgress{
			{Name: "Research", Status: "completed"},
			{Name: "Writing", Status: "failed"},
		},
	}
	progressBytes, _ := json.Marshal(progress)
	if err := os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644); err != nil {
		t.Fatalf("Failed to write progress.json: %v", err)
	}

	logContent := "Error: feature failed\nsome details here"
	if err := os.WriteFile(filepath.Join(jobDir, ".ralph", "ralph.log"), []byte(logContent), 0644); err != nil {
		t.Fatalf("Failed to write log file: %v", err)
	}

	m.checkJob(job)

	updated, err := models.GetPipelineJob(db, job.ID)
	if err != nil {
		t.Fatalf("Failed to get updated job: %v", err)
	}

	if updated.Status != models.PipelineStatusFailed {
		t.Errorf("Expected status to be failed, got %s", updated.Status)
	}
	if updated.ErrorMessage == nil {
		t.Error("Expected ErrorMessage to be set")
	}
	if updated.CompletedAt == nil {
		t.Error("Expected CompletedAt to be set")
	}
}

func TestReadPID(t *testing.T) {
	tmpDir := t.TempDir()

	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	m := NewMonitor(db, tmpDir, nil)

	if err := os.WriteFile(filepath.Join(tmpDir, "ralph.pid"), []byte("12345"), 0644); err != nil {
		t.Fatalf("Failed to write PID file: %v", err)
	}

	pid, err := m.readPID(tmpDir)
	if err != nil {
		t.Fatalf("Failed to read PID: %v", err)
	}
	if pid != 12345 {
		t.Errorf("Expected PID 12345, got %d", pid)
	}

	_, err = m.readPID(filepath.Join(tmpDir, "nonexistent"))
	if err == nil {
		t.Error("Expected error for nonexistent PID file")
	}
}

func TestReadProgress(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	jobDir := filepath.Join(tmpDir, "job-1")
	if err := os.MkdirAll(jobDir, 0755); err != nil {
		t.Fatalf("Failed to create job dir: %v", err)
	}

	progress := RalphProgress{
		Features: []FeatureProgress{
			{Name: "Research Phase", Status: "completed"},
			{Name: "Content Generation", Status: "in_progress"},
			{Name: "Final Review", Status: "pending"},
		},
	}
	progressBytes, _ := json.Marshal(progress)
	if err := os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644); err != nil {
		t.Fatalf("Failed to write progress.json: %v", err)
	}

	result, err := m.ReadProgress(1)
	if err != nil {
		t.Fatalf("Failed to read progress: %v", err)
	}

	if len(result.Features) != 3 {
		t.Errorf("Expected 3 features, got %d", len(result.Features))
	}
	if result.Features[0].Name != "Research Phase" {
		t.Errorf("Expected first feature name 'Research Phase', got '%s'", result.Features[0].Name)
	}
	if result.Features[1].Status != "in_progress" {
		t.Errorf("Expected second feature status 'in_progress', got '%s'", result.Features[1].Status)
	}

	_, err = m.ReadProgress(999)
	if err == nil {
		t.Error("Expected error for nonexistent job")
	}
}

func TestFindArticleSlug(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	t.Run("with article.md", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "job-with-article")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		progress := RalphProgress{
			Features: []FeatureProgress{{Name: "Test", Status: "completed"}},
		}
		progressBytes, _ := json.Marshal(progress)
		os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644)

		os.WriteFile(filepath.Join(jobDir, "article.md"), []byte("# Test Article"), 0644)

		slug := m.findArticleSlug(jobDir)
		if slug != "job-with-article" {
			t.Errorf("Expected slug 'job-with-article', got '%s'", slug)
		}
	})

	t.Run("without article.md", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "job-no-article")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		progress := RalphProgress{
			Features: []FeatureProgress{{Name: "Test", Status: "completed"}},
		}
		progressBytes, _ := json.Marshal(progress)
		os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644)

		slug := m.findArticleSlug(jobDir)
		if slug != "" {
			t.Errorf("Expected empty slug, got '%s'", slug)
		}
	})

	t.Run("without progress.json", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "job-no-progress")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		slug := m.findArticleSlug(jobDir)
		if slug != "" {
			t.Errorf("Expected empty slug, got '%s'", slug)
		}
	})
}

func TestReadErrorLog(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	t.Run("with log file", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "job-with-log")
		if err := os.MkdirAll(filepath.Join(jobDir, ".ralph"), 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		logContent := "Some error occurred during execution"
		os.WriteFile(filepath.Join(jobDir, ".ralph", "ralph.log"), []byte(logContent), 0644)

		errMsg := m.readErrorLog(jobDir)
		if errMsg != "ralph failed: "+logContent {
			t.Errorf("Unexpected error message: %s", errMsg)
		}
	})

	t.Run("without log file", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "job-no-log")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		errMsg := m.readErrorLog(jobDir)
		if errMsg != "ralph process exited unexpectedly" {
			t.Errorf("Expected 'ralph process exited unexpectedly', got '%s'", errMsg)
		}
	})

	t.Run("truncates long log", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "job-long-log")
		if err := os.MkdirAll(filepath.Join(jobDir, ".ralph"), 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		longLog := make([]byte, 2000)
		for i := range longLog {
			longLog[i] = 'x'
		}
		os.WriteFile(filepath.Join(jobDir, ".ralph", "ralph.log"), longLog, 0644)

		errMsg := m.readErrorLog(jobDir)
		if len(errMsg) > 1050 {
			t.Errorf("Expected error message to be truncated, got length %d", len(errMsg))
		}
	})
}

func TestGetRunningJobs(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	m := NewMonitor(db, ".pipeline", nil)

	models.CreatePipelineJob(db, &models.PipelineJob{
		Prompt: "Queued job",
		Status: models.PipelineStatusQueued,
	})
	models.CreatePipelineJob(db, &models.PipelineJob{
		Prompt: "Running job 1",
		Status: models.PipelineStatusRunning,
	})
	models.CreatePipelineJob(db, &models.PipelineJob{
		Prompt: "Running job 2",
		Status: models.PipelineStatusRunning,
	})
	models.CreatePipelineJob(db, &models.PipelineJob{
		Prompt: "Completed job",
		Status: models.PipelineStatusCompleted,
	})

	jobs, err := m.getRunningJobs()
	if err != nil {
		t.Fatalf("Failed to get running jobs: %v", err)
	}

	if len(jobs) != 2 {
		t.Errorf("Expected 2 running jobs, got %d", len(jobs))
	}

	for _, job := range jobs {
		if job.Status != models.PipelineStatusRunning {
			t.Errorf("Expected running status, got %s", job.Status)
		}
	}
}

func TestDetermineOutcome(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	t.Run("all features completed with article.md", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "outcome-success")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		progress := RalphProgress{
			Features: []FeatureProgress{
				{Name: "Research", Status: "completed"},
				{Name: "Writing", Status: "completed"},
			},
		}
		progressBytes, _ := json.Marshal(progress)
		os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644)
		os.WriteFile(filepath.Join(jobDir, "article.md"), []byte("# Article"), 0644)

		success, errMsg := m.determineOutcome(jobDir)
		if !success {
			t.Errorf("Expected success, got failure with error: %s", errMsg)
		}
	})

	t.Run("feature failed", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "outcome-failed-feature")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		progress := RalphProgress{
			Features: []FeatureProgress{
				{Name: "Research", Status: "completed"},
				{Name: "Writing", Status: "failed"},
			},
		}
		progressBytes, _ := json.Marshal(progress)
		os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644)

		success, errMsg := m.determineOutcome(jobDir)
		if success {
			t.Error("Expected failure, got success")
		}
		if !strings.Contains(errMsg, "Writing") || !strings.Contains(errMsg, "failed") {
			t.Errorf("Expected error about Writing failed, got: %s", errMsg)
		}
	})

	t.Run("feature incomplete", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "outcome-incomplete")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		progress := RalphProgress{
			Features: []FeatureProgress{
				{Name: "Research", Status: "completed"},
				{Name: "Writing", Status: "in_progress"},
			},
		}
		progressBytes, _ := json.Marshal(progress)
		os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644)

		success, errMsg := m.determineOutcome(jobDir)
		if success {
			t.Error("Expected failure, got success")
		}
		if !strings.Contains(errMsg, "Writing") || !strings.Contains(errMsg, "did not complete") {
			t.Errorf("Expected error about Writing not completing, got: %s", errMsg)
		}
	})

	t.Run("no article.md", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "outcome-no-article")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		progress := RalphProgress{
			Features: []FeatureProgress{
				{Name: "Research", Status: "completed"},
			},
		}
		progressBytes, _ := json.Marshal(progress)
		os.WriteFile(filepath.Join(jobDir, "progress.json"), progressBytes, 0644)

		success, errMsg := m.determineOutcome(jobDir)
		if success {
			t.Error("Expected failure, got success")
		}
		if !strings.Contains(errMsg, "no article.md") {
			t.Errorf("Expected error about missing article.md, got: %s", errMsg)
		}
	})

	t.Run("no progress.json", func(t *testing.T) {
		jobDir := filepath.Join(tmpDir, "outcome-no-progress")
		if err := os.MkdirAll(jobDir, 0755); err != nil {
			t.Fatalf("Failed to create job dir: %v", err)
		}

		success, errMsg := m.determineOutcome(jobDir)
		if success {
			t.Error("Expected failure, got success")
		}
		if errMsg == "" {
			t.Error("Expected error message, got empty string")
		}
	})
}

func TestMonitorDoesNotUpdateStillRunningProcess(t *testing.T) {
	db, err := database.Open(":memory:")
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}
	defer db.Close()

	tmpDir := t.TempDir()
	m := NewMonitor(db, tmpDir, nil)

	job := &models.PipelineJob{
		Prompt: "Test prompt",
		Status: models.PipelineStatusRunning,
	}
	now := time.Now()
	job.StartedAt = &now
	if err := models.CreatePipelineJob(db, job); err != nil {
		t.Fatalf("Failed to create test job: %v", err)
	}

	jobDir := filepath.Join(tmpDir, "job-"+strconv.FormatInt(job.ID, 10))
	if err := os.MkdirAll(jobDir, 0755); err != nil {
		t.Fatalf("Failed to create job dir: %v", err)
	}

	pid := os.Getpid()
	if err := os.WriteFile(filepath.Join(jobDir, "ralph.pid"), []byte(strconv.Itoa(pid)), 0644); err != nil {
		t.Fatalf("Failed to write PID file: %v", err)
	}

	m.checkJob(job)

	updated, err := models.GetPipelineJob(db, job.ID)
	if err != nil {
		t.Fatalf("Failed to get updated job: %v", err)
	}

	if updated.Status != models.PipelineStatusRunning {
		t.Errorf("Expected status to remain running, got %s", updated.Status)
	}
	if updated.CompletedAt != nil {
		t.Error("Expected CompletedAt to remain nil")
	}
}
