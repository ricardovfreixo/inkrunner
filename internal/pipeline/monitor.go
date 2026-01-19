package pipeline

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"inkrunner/internal/models"
)

type Monitor struct {
	db          *sql.DB
	pipelineDir string
	interval    time.Duration
	logger      *log.Logger
}

type RalphProgress struct {
	Features []FeatureProgress `json:"features"`
}

type FeatureProgress struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

func NewMonitor(db *sql.DB, pipelineDir string, logger *log.Logger) *Monitor {
	if logger == nil {
		logger = log.New(os.Stdout, "[pipeline-monitor] ", log.LstdFlags)
	}
	return &Monitor{
		db:          db,
		pipelineDir: pipelineDir,
		interval:    5 * time.Second,
		logger:      logger,
	}
}

func (m *Monitor) Start(ctx context.Context) {
	m.logger.Println("Starting pipeline monitor")
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			m.logger.Println("Pipeline monitor stopped")
			return
		case <-ticker.C:
			m.checkRunningJobs()
		}
	}
}

func (m *Monitor) checkRunningJobs() {
	jobs, err := m.getRunningJobs()
	if err != nil {
		m.logger.Printf("Error getting running jobs: %v", err)
		return
	}

	for _, job := range jobs {
		m.checkJob(job)
	}
}

func (m *Monitor) getRunningJobs() ([]*models.PipelineJob, error) {
	rows, err := m.db.Query(`
		SELECT id, prompt, status, prd_content, error_message, article_slug, created_at, started_at, completed_at
		FROM pipeline_jobs WHERE status = ?
	`, models.PipelineStatusRunning)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var jobs []*models.PipelineJob
	for rows.Next() {
		job := &models.PipelineJob{}
		if err := rows.Scan(&job.ID, &job.Prompt, &job.Status, &job.PRDContent, &job.ErrorMessage, &job.ArticleSlug, &job.CreatedAt, &job.StartedAt, &job.CompletedAt); err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (m *Monitor) checkJob(job *models.PipelineJob) {
	jobDir := filepath.Join(m.pipelineDir, "job-"+strconv.FormatInt(job.ID, 10))

	pid, err := m.readPID(jobDir)
	if err != nil {
		m.logger.Printf("Job %d: failed to read PID: %v", job.ID, err)
		return
	}

	if m.isProcessRunning(pid) {
		return
	}

	m.logger.Printf("Job %d: ralph process (PID %d) has exited", job.ID, pid)

	now := time.Now()
	job.CompletedAt = &now

	success, errMsg := m.determineOutcome(jobDir)
	if success {
		articleSlug := m.findArticleSlug(jobDir)
		if articleSlug != "" {
			job.ArticleSlug = &articleSlug
		}
		job.Status = models.PipelineStatusCompleted
		m.logger.Printf("Job %d: completed successfully, article_slug=%s", job.ID, articleSlug)
	} else {
		job.Status = models.PipelineStatusFailed
		job.ErrorMessage = &errMsg
		m.logger.Printf("Job %d: failed with error: %s", job.ID, errMsg)
	}

	if err := models.UpdatePipelineJob(m.db, job); err != nil {
		m.logger.Printf("Job %d: failed to update status: %v", job.ID, err)
		return
	}

	m.processQueue()
}

func (m *Monitor) readPID(jobDir string) (int, error) {
	pidFile := filepath.Join(jobDir, "ralph.pid")
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(string(data))
}

func (m *Monitor) isProcessRunning(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}

	err = process.Signal(syscall.Signal(0))
	return err == nil
}

func (m *Monitor) determineOutcome(jobDir string) (success bool, errMsg string) {
	progressPath := filepath.Join(jobDir, "progress.json")
	data, err := os.ReadFile(progressPath)
	if err != nil {
		return false, m.readErrorLog(jobDir)
	}

	var progress RalphProgress
	if err := json.Unmarshal(data, &progress); err != nil {
		return false, "failed to parse progress.json: " + err.Error()
	}

	for _, feature := range progress.Features {
		if feature.Status == "failed" {
			return false, "feature '" + feature.Name + "' failed"
		}
		if feature.Status != "completed" {
			return false, "feature '" + feature.Name + "' did not complete (status: " + feature.Status + ")"
		}
	}

	articlePath := filepath.Join(jobDir, "article.md")
	if _, err := os.Stat(articlePath); err != nil {
		return false, "ralph completed but no article.md was generated"
	}

	return true, ""
}

func (m *Monitor) findArticleSlug(jobDir string) string {
	progressPath := filepath.Join(jobDir, "progress.json")
	data, err := os.ReadFile(progressPath)
	if err != nil {
		return ""
	}

	var progress RalphProgress
	if err := json.Unmarshal(data, &progress); err != nil {
		return ""
	}

	articlePath := filepath.Join(jobDir, "article.md")
	if _, err := os.Stat(articlePath); err == nil {
		return filepath.Base(jobDir)
	}

	return ""
}

func (m *Monitor) readErrorLog(jobDir string) string {
	logPath := filepath.Join(jobDir, ".ralph", "ralph.log")
	data, err := os.ReadFile(logPath)
	if err != nil {
		return "ralph process exited unexpectedly"
	}

	content := string(data)
	if len(content) > 1000 {
		content = content[len(content)-1000:]
	}

	return "ralph failed: " + content
}

func (m *Monitor) ReadProgress(jobID int64) (*RalphProgress, error) {
	jobDir := filepath.Join(m.pipelineDir, "job-"+strconv.FormatInt(jobID, 10))
	progressPath := filepath.Join(jobDir, "progress.json")

	data, err := os.ReadFile(progressPath)
	if err != nil {
		return nil, err
	}

	var progress RalphProgress
	if err := json.Unmarshal(data, &progress); err != nil {
		return nil, err
	}

	return &progress, nil
}

func (m *Monitor) processQueue() {
	nextJob, err := models.GetNextQueuedJob(m.db)
	if err == sql.ErrNoRows {
		m.logger.Println("No queued jobs to process")
		return
	}
	if err != nil {
		m.logger.Printf("Failed to get next queued job: %v", err)
		return
	}

	m.logger.Printf("Starting next queued job: %d", nextJob.ID)
	if err := m.startJob(nextJob); err != nil {
		m.logger.Printf("Failed to start job %d: %v", nextJob.ID, err)
	}
}

func (m *Monitor) startJob(job *models.PipelineJob) error {
	if job.PRDContent == nil || *job.PRDContent == "" {
		errMsg := "PRD content is required before starting"
		job.Status = models.PipelineStatusFailed
		job.ErrorMessage = &errMsg
		now := time.Now()
		job.CompletedAt = &now
		return models.UpdatePipelineJob(m.db, job)
	}

	jobDir := filepath.Join(m.pipelineDir, fmt.Sprintf("job-%d", job.ID))
	if err := os.MkdirAll(jobDir, 0755); err != nil {
		return fmt.Errorf("failed to create job directory: %w", err)
	}

	prdPath := filepath.Join(jobDir, "PRD.md")
	if err := os.WriteFile(prdPath, []byte(*job.PRDContent), 0644); err != nil {
		return fmt.Errorf("failed to write PRD file: %w", err)
	}

	now := time.Now()
	job.Status = models.PipelineStatusRunning
	job.StartedAt = &now

	if err := models.UpdatePipelineJob(m.db, job); err != nil {
		return fmt.Errorf("failed to update job status: %w", err)
	}

	cmd := exec.Command("ralph", "--headless", prdPath)
	cmd.Dir = jobDir
	if err := cmd.Start(); err != nil {
		errMsg := fmt.Sprintf("Failed to start ralph: %v", err)
		job.Status = models.PipelineStatusFailed
		job.ErrorMessage = &errMsg
		models.UpdatePipelineJob(m.db, job)
		return fmt.Errorf("failed to start ralph: %w", err)
	}

	pidFile := filepath.Join(jobDir, "ralph.pid")
	os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0644)

	m.logger.Printf("Job %d: started ralph with PID %d", job.ID, cmd.Process.Pid)
	return nil
}
