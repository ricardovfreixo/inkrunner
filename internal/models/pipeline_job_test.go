package models

import (
	"database/sql"
	"testing"
	"time"
)

func TestCreateAndGetPipelineJob(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	job := &PipelineJob{
		Prompt: "Write an article about Go concurrency",
		Status: PipelineStatusQueued,
	}

	if err := CreatePipelineJob(db, job); err != nil {
		t.Fatalf("CreatePipelineJob failed: %v", err)
	}

	if job.ID == 0 {
		t.Error("expected ID to be set after creation")
	}

	got, err := GetPipelineJob(db, job.ID)
	if err != nil {
		t.Fatalf("GetPipelineJob failed: %v", err)
	}

	if got.Prompt != job.Prompt {
		t.Errorf("prompt mismatch: got %s, want %s", got.Prompt, job.Prompt)
	}
	if got.Status != PipelineStatusQueued {
		t.Errorf("status mismatch: got %s, want %s", got.Status, PipelineStatusQueued)
	}
	if got.PRDContent != nil {
		t.Errorf("expected nil PRDContent, got %v", got.PRDContent)
	}
}

func TestCreatePipelineJobDefaultStatus(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	job := &PipelineJob{
		Prompt: "Test prompt",
	}

	if err := CreatePipelineJob(db, job); err != nil {
		t.Fatalf("CreatePipelineJob failed: %v", err)
	}

	got, _ := GetPipelineJob(db, job.ID)
	if got.Status != PipelineStatusQueued {
		t.Errorf("expected default status queued, got %s", got.Status)
	}
}

func TestUpdatePipelineJob(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	job := &PipelineJob{
		Prompt: "Original prompt",
		Status: PipelineStatusQueued,
	}
	CreatePipelineJob(db, job)

	prdContent := "# Article PRD\n\nContent here"
	now := time.Now()
	job.Status = PipelineStatusRunning
	job.PRDContent = &prdContent
	job.StartedAt = &now

	if err := UpdatePipelineJob(db, job); err != nil {
		t.Fatalf("UpdatePipelineJob failed: %v", err)
	}

	got, _ := GetPipelineJob(db, job.ID)
	if got.Status != PipelineStatusRunning {
		t.Errorf("status not updated: got %s", got.Status)
	}
	if got.PRDContent == nil || *got.PRDContent != prdContent {
		t.Errorf("PRDContent not updated")
	}
	if got.StartedAt == nil {
		t.Error("StartedAt not set")
	}
}

func TestGetQueuedJobs(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	CreatePipelineJob(db, &PipelineJob{Prompt: "Job 1", Status: PipelineStatusQueued})
	CreatePipelineJob(db, &PipelineJob{Prompt: "Job 2", Status: PipelineStatusQueued})
	CreatePipelineJob(db, &PipelineJob{Prompt: "Job 3", Status: PipelineStatusRunning})

	jobs, err := GetQueuedJobs(db)
	if err != nil {
		t.Fatalf("GetQueuedJobs failed: %v", err)
	}
	if len(jobs) != 2 {
		t.Errorf("expected 2 queued jobs, got %d", len(jobs))
	}
}

func TestGetCurrentRunningJob(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	CreatePipelineJob(db, &PipelineJob{Prompt: "Queued job", Status: PipelineStatusQueued})

	now := time.Now()
	runningJob := &PipelineJob{Prompt: "Running job", Status: PipelineStatusRunning, StartedAt: &now}
	CreatePipelineJob(db, runningJob)

	got, err := GetCurrentRunningJob(db)
	if err != nil {
		t.Fatalf("GetCurrentRunningJob failed: %v", err)
	}
	if got.Prompt != "Running job" {
		t.Errorf("expected running job, got %s", got.Prompt)
	}
}

func TestGetCurrentRunningJobNotFound(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	CreatePipelineJob(db, &PipelineJob{Prompt: "Queued job", Status: PipelineStatusQueued})

	_, err := GetCurrentRunningJob(db)
	if err != sql.ErrNoRows {
		t.Errorf("expected ErrNoRows when no running job, got %v", err)
	}
}

func TestPipelineJobWithAllFields(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	prdContent := "# PRD Content"
	errorMsg := "Some error"
	articleSlug := "my-article"
	now := time.Now()
	completed := now.Add(time.Hour)

	job := &PipelineJob{
		Prompt:       "Full job",
		Status:       PipelineStatusCompleted,
		PRDContent:   &prdContent,
		ErrorMessage: &errorMsg,
		ArticleSlug:  &articleSlug,
		StartedAt:    &now,
		CompletedAt:  &completed,
	}

	if err := CreatePipelineJob(db, job); err != nil {
		t.Fatalf("CreatePipelineJob failed: %v", err)
	}

	got, _ := GetPipelineJob(db, job.ID)
	if got.PRDContent == nil || *got.PRDContent != prdContent {
		t.Errorf("PRDContent mismatch")
	}
	if got.ErrorMessage == nil || *got.ErrorMessage != errorMsg {
		t.Errorf("ErrorMessage mismatch")
	}
	if got.ArticleSlug == nil || *got.ArticleSlug != articleSlug {
		t.Errorf("ArticleSlug mismatch")
	}
}

func TestPipelineStatusConstants(t *testing.T) {
	statuses := []struct {
		status PipelineStatus
		value  string
	}{
		{PipelineStatusQueued, "queued"},
		{PipelineStatusGeneratingPRD, "generating_prd"},
		{PipelineStatusReviewing, "reviewing"},
		{PipelineStatusRunning, "running"},
		{PipelineStatusCompleted, "completed"},
		{PipelineStatusFailed, "failed"},
		{PipelineStatusCancelled, "cancelled"},
	}

	for _, tc := range statuses {
		if string(tc.status) != tc.value {
			t.Errorf("status constant %s has wrong value: got %s, want %s", tc.status, tc.status, tc.value)
		}
	}
}

func TestIsRalphRunning(t *testing.T) {
	db, cleanup := setupTestDB(t)
	defer cleanup()

	running, err := IsRalphRunning(db)
	if err != nil {
		t.Fatalf("IsRalphRunning failed: %v", err)
	}
	if running {
		t.Error("expected no running jobs initially")
	}

	CreatePipelineJob(db, &PipelineJob{Prompt: "Queued job", Status: PipelineStatusQueued})
	CreatePipelineJob(db, &PipelineJob{Prompt: "Reviewing job", Status: PipelineStatusReviewing})

	running, err = IsRalphRunning(db)
	if err != nil {
		t.Fatalf("IsRalphRunning failed: %v", err)
	}
	if running {
		t.Error("expected no running jobs with only queued and reviewing")
	}

	CreatePipelineJob(db, &PipelineJob{Prompt: "Running job", Status: PipelineStatusRunning})

	running, err = IsRalphRunning(db)
	if err != nil {
		t.Fatalf("IsRalphRunning failed: %v", err)
	}
	if !running {
		t.Error("expected running job to be detected")
	}
}
