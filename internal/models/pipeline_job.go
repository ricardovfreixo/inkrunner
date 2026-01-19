package models

import (
	"database/sql"
	"time"
)

type PipelineStatus string

const (
	PipelineStatusQueued        PipelineStatus = "queued"
	PipelineStatusGeneratingPRD PipelineStatus = "generating_prd"
	PipelineStatusReviewing     PipelineStatus = "reviewing"
	PipelineStatusRunning       PipelineStatus = "running"
	PipelineStatusCompleted     PipelineStatus = "completed"
	PipelineStatusFailed        PipelineStatus = "failed"
	PipelineStatusCancelled     PipelineStatus = "cancelled"
)

type PipelineJob struct {
	ID           int64
	Prompt       string
	Status       PipelineStatus
	PRDContent   *string
	ErrorMessage *string
	ArticleSlug  *string
	CreatedAt    time.Time
	StartedAt    *time.Time
	CompletedAt  *time.Time
	DismissedAt  *time.Time
}

func CreatePipelineJob(db *sql.DB, job *PipelineJob) error {
	job.CreatedAt = time.Now()
	if job.Status == "" {
		job.Status = PipelineStatusQueued
	}
	res, err := db.Exec(`
		INSERT INTO pipeline_jobs (prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at, dismissed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, job.Prompt, job.Status, job.PRDContent, job.ErrorMessage, job.ArticleSlug, job.CreatedAt, job.StartedAt, job.CompletedAt, job.DismissedAt)
	if err != nil {
		return err
	}
	job.ID, err = res.LastInsertId()
	return err
}

func GetPipelineJob(db *sql.DB, id int64) (*PipelineJob, error) {
	job := &PipelineJob{}
	err := db.QueryRow(`
		SELECT id, prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at, dismissed_at
		FROM pipeline_jobs WHERE id = ?
	`, id).Scan(&job.ID, &job.Prompt, &job.Status, &job.PRDContent, &job.ErrorMessage, &job.ArticleSlug, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.DismissedAt)
	if err != nil {
		return nil, err
	}
	return job, nil
}

func UpdatePipelineJob(db *sql.DB, job *PipelineJob) error {
	_, err := db.Exec(`
		UPDATE pipeline_jobs SET prompt = ?, status = ?, prd_content = ?, error_message = ?, article_slug = ?, started_at = ?, completed_at = ?, dismissed_at = ?
		WHERE id = ?
	`, job.Prompt, job.Status, job.PRDContent, job.ErrorMessage, job.ArticleSlug, job.StartedAt, job.CompletedAt, job.DismissedAt, job.ID)
	return err
}

func GetQueuedJobs(db *sql.DB) ([]*PipelineJob, error) {
	rows, err := db.Query(`
		SELECT id, prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at, dismissed_at
		FROM pipeline_jobs WHERE status = ? ORDER BY created_at ASC
	`, PipelineStatusQueued)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []*PipelineJob
	for rows.Next() {
		job := &PipelineJob{}
		if err := rows.Scan(&job.ID, &job.Prompt, &job.Status, &job.PRDContent, &job.ErrorMessage, &job.ArticleSlug, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.DismissedAt); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func GetCurrentRunningJob(db *sql.DB) (*PipelineJob, error) {
	job := &PipelineJob{}
	err := db.QueryRow(`
		SELECT id, prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at, dismissed_at
		FROM pipeline_jobs WHERE status IN (?, ?, ?) ORDER BY started_at DESC LIMIT 1
	`, PipelineStatusGeneratingPRD, PipelineStatusReviewing, PipelineStatusRunning).Scan(&job.ID, &job.Prompt, &job.Status, &job.PRDContent, &job.ErrorMessage, &job.ArticleSlug, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.DismissedAt)
	if err != nil {
		return nil, err
	}
	return job, nil
}

func IsRalphRunning(db *sql.DB) (bool, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM pipeline_jobs WHERE status = ?`, PipelineStatusRunning).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func GetRecentCompletedOrFailedJobs(db *sql.DB, limit int) ([]*PipelineJob, error) {
	rows, err := db.Query(`
		SELECT id, prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at, dismissed_at
		FROM pipeline_jobs
		WHERE status IN (?, ?) AND dismissed_at IS NULL
		ORDER BY completed_at DESC
		LIMIT ?
	`, PipelineStatusCompleted, PipelineStatusFailed, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []*PipelineJob
	for rows.Next() {
		job := &PipelineJob{}
		if err := rows.Scan(&job.ID, &job.Prompt, &job.Status, &job.PRDContent, &job.ErrorMessage, &job.ArticleSlug, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.DismissedAt); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func GetQueueLength(db *sql.DB) (int, error) {
	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM pipeline_jobs WHERE status = ?`, PipelineStatusQueued).Scan(&count)
	return count, err
}

func DismissPipelineJob(db *sql.DB, id int64) error {
	now := time.Now()
	_, err := db.Exec(`UPDATE pipeline_jobs SET dismissed_at = ? WHERE id = ?`, now, id)
	return err
}

func GetNextQueuedJob(db *sql.DB) (*PipelineJob, error) {
	job := &PipelineJob{}
	err := db.QueryRow(`
		SELECT id, prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at, dismissed_at
		FROM pipeline_jobs WHERE status = ? ORDER BY created_at ASC LIMIT 1
	`, PipelineStatusQueued).Scan(&job.ID, &job.Prompt, &job.Status, &job.PRDContent, &job.ErrorMessage, &job.ArticleSlug, &job.CreatedAt, &job.StartedAt, &job.CompletedAt, &job.DismissedAt)
	if err != nil {
		return nil, err
	}
	return job, nil
}
