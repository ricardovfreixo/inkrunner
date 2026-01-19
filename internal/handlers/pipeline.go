package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

type PipelineHandler struct {
	db          *sql.DB
	templates   *template.Template
	pipelineDir string
	researchDir string
}

func NewPipelineHandler(db *sql.DB, templates *template.Template) *PipelineHandler {
	return &PipelineHandler{
		db:          db,
		templates:   templates,
		pipelineDir: ".pipeline",
		researchDir: "research",
	}
}

func NewPipelineHandlerWithDir(db *sql.DB, templates *template.Template, pipelineDir string) *PipelineHandler {
	return &PipelineHandler{
		db:          db,
		templates:   templates,
		pipelineDir: pipelineDir,
		researchDir: "research",
	}
}

func NewPipelineHandlerWithDirs(db *sql.DB, templates *template.Template, pipelineDir, researchDir string) *PipelineHandler {
	return &PipelineHandler{
		db:          db,
		templates:   templates,
		pipelineDir: pipelineDir,
		researchDir: researchDir,
	}
}

func (h *PipelineHandler) Generate(c *gin.Context) {
	prompt := c.PostForm("prompt")
	if prompt == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Prompt is required"})
		return
	}

	job := &models.PipelineJob{
		Prompt: prompt,
		Status: models.PipelineStatusGeneratingPRD,
	}
	now := time.Now()
	job.StartedAt = &now

	if err := models.CreatePipelineJob(h.db, job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create pipeline job"})
		return
	}

	outputFile := filepath.Join(h.pipelineDir, fmt.Sprintf("job-%d.md", job.ID))

	claudePrompt := buildClaudePrompt(prompt)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "claude",
		"-p", claudePrompt,
		"--no-input",
		"--dangerously-skip-permissions",
		"--output-file", outputFile,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		errMsg := fmt.Sprintf("Claude CLI failed: %v - %s", err, string(output))
		if ctx.Err() == context.DeadlineExceeded {
			errMsg = "Claude CLI timed out after 120 seconds"
		}
		if updateErr := models.UpdatePipelineJob(h.db, &models.PipelineJob{
			ID:           job.ID,
			Prompt:       job.Prompt,
			Status:       models.PipelineStatusFailed,
			ErrorMessage: &errMsg,
			StartedAt:    job.StartedAt,
			CompletedAt:  &now,
		}); updateErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update job status"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  errMsg,
			"job_id": job.ID,
		})
		return
	}

	prdContent, err := os.ReadFile(outputFile)
	if err != nil {
		errMsg := fmt.Sprintf("Failed to read generated PRD: %v", err)
		models.UpdatePipelineJob(h.db, &models.PipelineJob{
			ID:           job.ID,
			Prompt:       job.Prompt,
			Status:       models.PipelineStatusFailed,
			ErrorMessage: &errMsg,
			StartedAt:    job.StartedAt,
			CompletedAt:  &now,
		})
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  errMsg,
			"job_id": job.ID,
		})
		return
	}

	prdStr := string(prdContent)
	job.PRDContent = &prdStr
	job.Status = models.PipelineStatusReviewing

	if err := models.UpdatePipelineJob(h.db, job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update job with PRD content"})
		return
	}

	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/articles/review/%d", job.ID))
}

func (h *PipelineHandler) Review(c *gin.Context) {
	idStr := c.Param("job_id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		h.renderError(c, http.StatusBadRequest, "Invalid job ID")
		return
	}

	job, err := models.GetPipelineJob(h.db, id)
	if err == sql.ErrNoRows {
		h.renderError(c, http.StatusNotFound, "Job not found")
		return
	}
	if err != nil {
		h.renderError(c, http.StatusInternalServerError, "Failed to load job")
		return
	}

	prdContent := ""
	if job.PRDContent != nil {
		prdContent = *job.PRDContent
	}

	errorMessage := ""
	if job.ErrorMessage != nil {
		errorMessage = *job.ErrorMessage
	}

	data := gin.H{
		"Job":          job,
		"PRDContent":   prdContent,
		"ErrorMessage": errorMessage,
	}

	if h.templates != nil {
		c.Status(http.StatusOK)
		h.templates.ExecuteTemplate(c.Writer, "pipeline_review", data)
		return
	}

	c.HTML(http.StatusOK, "pipeline_review", data)
}

func (h *PipelineHandler) renderError(c *gin.Context, status int, message string) {
	data := gin.H{"Error": message}
	if h.templates != nil {
		c.Status(status)
		h.templates.ExecuteTemplate(c.Writer, "error", data)
		return
	}
	c.JSON(status, gin.H{"error": message})
}

func (h *PipelineHandler) Cancel(c *gin.Context) {
	idStr := c.Param("job_id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}

	job, err := models.GetPipelineJob(h.db, id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load job"})
		return
	}

	if job.Status == models.PipelineStatusCompleted || job.Status == models.PipelineStatusCancelled || job.Status == models.PipelineStatusFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot cancel job in status: " + string(job.Status)})
		return
	}

	if job.Status == models.PipelineStatusRunning {
		h.killRalphProcess(id)
	}

	jobDir := filepath.Join(h.pipelineDir, fmt.Sprintf("job-%d", id))
	os.RemoveAll(jobDir)

	if job.ArticleSlug != nil && *job.ArticleSlug != "" {
		article, err := models.GetArticleBySlug(h.db, *job.ArticleSlug)
		if err == nil && article != nil {
			researchPath := filepath.Join(h.researchDir, article.ResearchPath)
			os.RemoveAll(researchPath)
			models.DeleteArticle(h.db, article.ID)
		}
	}

	now := time.Now()
	job.Status = models.PipelineStatusCancelled
	job.CompletedAt = &now

	if err := models.UpdatePipelineJob(h.db, job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to cancel job"})
		return
	}

	c.Redirect(http.StatusSeeOther, "/dashboard")
}

func (h *PipelineHandler) killRalphProcess(jobID int64) {
	pidFile := filepath.Join(h.pipelineDir, fmt.Sprintf("job-%d", jobID), "ralph.pid")
	pidData, err := os.ReadFile(pidFile)
	if err != nil {
		return
	}

	pid, err := strconv.Atoi(string(pidData))
	if err != nil {
		return
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		return
	}

	proc.Signal(syscall.SIGTERM)
}

func (h *PipelineHandler) Refine(c *gin.Context) {
	idStr := c.Param("job_id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}

	job, err := models.GetPipelineJob(h.db, id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load job"})
		return
	}

	if job.Status != models.PipelineStatusReviewing {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Can only refine jobs in reviewing status"})
		return
	}

	prdContent := c.PostForm("prd_content")
	if prdContent == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "PRD content is required"})
		return
	}

	refinementPrompt := buildRefinementPrompt(prdContent)
	outputFile := filepath.Join(h.pipelineDir, fmt.Sprintf("job-%d-refined.md", job.ID))

	ctx, cancel := context.WithTimeout(c.Request.Context(), 120*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "claude",
		"-p", refinementPrompt,
		"--no-input",
		"--dangerously-skip-permissions",
		"--output-file", outputFile,
	)

	output, err := cmd.CombinedOutput()
	if err != nil {
		errMsg := fmt.Sprintf("Claude CLI failed: %v - %s", err, string(output))
		if ctx.Err() == context.DeadlineExceeded {
			errMsg = "Claude CLI timed out after 120 seconds"
		}
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  errMsg,
			"job_id": job.ID,
		})
		return
	}

	refinedContent, err := os.ReadFile(outputFile)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":  fmt.Sprintf("Failed to read refined PRD: %v", err),
			"job_id": job.ID,
		})
		return
	}

	refinedStr := string(refinedContent)
	job.PRDContent = &refinedStr

	if err := models.UpdatePipelineJob(h.db, job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update PRD content"})
		return
	}

	c.Redirect(http.StatusSeeOther, fmt.Sprintf("/articles/review/%d", job.ID))
}

func buildRefinementPrompt(modifiedPRD string) string {
	return fmt.Sprintf(`Clean up and improve this PRD while preserving the user's intent:

%s

IMPORTANT:
- Fix any formatting issues
- Ensure consistent PRD structure
- Preserve all user-specified requirements
- Keep the format compatible with ralph execution
- Output ONLY the cleaned PRD content, no explanations`, modifiedPRD)
}

func (h *PipelineHandler) Start(c *gin.Context) {
	idStr := c.Param("job_id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}

	job, err := models.GetPipelineJob(h.db, id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load job"})
		return
	}

	if job.Status != models.PipelineStatusReviewing {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Can only start jobs in reviewing status"})
		return
	}

	if job.PRDContent == nil || *job.PRDContent == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "PRD content is required before starting"})
		return
	}

	isRunning, err := models.IsRalphRunning(h.db)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to check pipeline status"})
		return
	}
	if isRunning {
		c.JSON(http.StatusConflict, gin.H{"error": "Pipeline busy"})
		return
	}

	jobDir := filepath.Join(h.pipelineDir, fmt.Sprintf("job-%d", job.ID))
	if err := os.MkdirAll(jobDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create job directory"})
		return
	}

	prdPath := filepath.Join(jobDir, "PRD.md")
	if err := os.WriteFile(prdPath, []byte(*job.PRDContent), 0644); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to write PRD file"})
		return
	}

	now := time.Now()
	job.Status = models.PipelineStatusRunning
	job.StartedAt = &now

	if err := models.UpdatePipelineJob(h.db, job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start job"})
		return
	}

	cmd := exec.Command("ralph", "--headless", prdPath)
	cmd.Dir = jobDir
	if err := cmd.Start(); err != nil {
		errMsg := fmt.Sprintf("Failed to start ralph: %v", err)
		job.Status = models.PipelineStatusFailed
		job.ErrorMessage = &errMsg
		models.UpdatePipelineJob(h.db, job)
		c.JSON(http.StatusInternalServerError, gin.H{"error": errMsg})
		return
	}

	pidFile := filepath.Join(jobDir, "ralph.pid")
	os.WriteFile(pidFile, []byte(strconv.Itoa(cmd.Process.Pid)), 0644)

	c.Redirect(http.StatusSeeOther, "/dashboard")
}

func buildClaudePrompt(userPrompt string) string {
	return fmt.Sprintf(`You are generating a PRD (Product Requirements Document) for the Inkrunner article generation system.

The user wants to create an article about: %s

Generate a PRD in the following format. The PRD will be executed by ralph to generate a complete article.

IMPORTANT: Output ONLY the PRD content, no explanations or surrounding text.

---

# Article: [Title based on the prompt]

Generate an article about the given topic with proper research, structure, and engaging content.

**Target Platform:** Blog/Website
**Word Count:** 1500-2500 words
**Tone:** Professional but accessible

## Research Phase

Gather background information and key points for the article.

Execution: sequential
Model: sonnet

- [ ] Research the main topic and identify key themes
- [ ] Find relevant statistics, examples, or case studies
- [ ] Outline the article structure with main sections

Acceptance: Research notes compiled with at least 5 key points
Acceptance: Article outline created with 4-6 main sections

## Content Generation

Write the article content following the outline.

Execution: sequential
Model: opus

- [ ] Write compelling introduction that hooks the reader
- [ ] Develop each main section with detailed content
- [ ] Add relevant examples and supporting evidence
- [ ] Write conclusion with key takeaways
- [ ] Create article metadata (title, description, tags)

Acceptance: Article has clear introduction, body sections, and conclusion
Acceptance: Content is well-structured with smooth transitions
Acceptance: Article metadata is complete

## Final Review

Polish and finalize the article.

Execution: sequential
Model: sonnet

- [ ] Review for clarity and readability
- [ ] Check for factual accuracy
- [ ] Ensure consistent tone throughout
- [ ] Output final article.md file

Acceptance: Article passes quality review
Acceptance: Final article.md file created in output directory

---

Now generate the PRD for the user's request.`, userPrompt)
}

func (h *PipelineHandler) Dismiss(c *gin.Context) {
	idStr := c.Param("job_id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}

	job, err := models.GetPipelineJob(h.db, id)
	if err == sql.ErrNoRows {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to load job"})
		return
	}

	if job.Status != models.PipelineStatusCompleted && job.Status != models.PipelineStatusFailed && job.Status != models.PipelineStatusCancelled {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Can only dismiss completed, failed, or cancelled jobs"})
		return
	}

	if err := models.DismissPipelineJob(h.db, id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to dismiss job"})
		return
	}

	if c.GetHeader("HX-Request") == "true" {
		c.Header("HX-Redirect", "/dashboard")
		c.Status(http.StatusOK)
		return
	}

	c.Redirect(http.StatusSeeOther, "/dashboard")
}
