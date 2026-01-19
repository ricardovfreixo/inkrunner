package handlers

import (
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/models"
)

type DashboardHandler struct {
	db        *sql.DB
	templates *template.Template
}

func NewDashboardHandler(db *sql.DB, templates *template.Template) *DashboardHandler {
	return &DashboardHandler{db: db, templates: templates}
}

type PlatformStatus struct {
	HasContent  bool
	IsPublished bool
}

type ArticleCard struct {
	Article   *models.Article
	Platforms map[models.Platform]PlatformStatus
}

type DashboardStats struct {
	Total     int
	Ready     int
	Published int
}

type CalendarDay struct {
	Date           time.Time
	Day            int
	IsCurrentMonth bool
	IsToday        bool
	HasPublished   bool
	HasScheduled   bool
	ArticleCount   int
}

type PipelineStatusData struct {
	CurrentJob   *models.PipelineJob
	RecentJobs   []*models.PipelineJob
	QueueLength  int
	ElapsedTime  string
}

type CalendarData struct {
	Year           int
	Month          time.Month
	MonthNum       string
	MonthName      string
	Days           []CalendarDay
	PrevMonth      string
	NextMonth      string
	Stats          DashboardStats
	SelectedDate   string
	Articles       []*ArticleCard
	PipelineStatus *PipelineStatusData
}

func (h *DashboardHandler) Index(c *gin.Context) {
	monthParam := c.Query("month")
	dateParam := c.Query("date")

	now := time.Now()
	year, month := now.Year(), now.Month()

	if monthParam != "" {
		parsed, err := time.Parse("2006-01", monthParam)
		if err == nil {
			year, month = parsed.Year(), parsed.Month()
		}
	}

	selectedDate := now.Format("2006-01-02")
	if dateParam != "" {
		if _, err := time.Parse("2006-01-02", dateParam); err == nil {
			selectedDate = dateParam
		}
	}

	data, err := h.buildCalendarData(year, month, selectedDate)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to load dashboard: %v", err)
		return
	}

	if c.GetHeader("HX-Request") == "true" {
		target := c.GetHeader("HX-Target")
		if target == "day-articles" {
			h.templates.ExecuteTemplate(c.Writer, "day_articles", data)
			return
		}
		h.templates.ExecuteTemplate(c.Writer, "calendar_content", data)
		return
	}

	h.templates.ExecuteTemplate(c.Writer, "dashboard", data)
}

func (h *DashboardHandler) buildCalendarData(year int, month time.Month, selectedDate string) (*CalendarData, error) {
	firstOfMonth := time.Date(year, month, 1, 0, 0, 0, 0, time.Local)

	startWeekday := int(firstOfMonth.Weekday())

	startDate := firstOfMonth.AddDate(0, 0, -startWeekday)

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)

	articlesByDate, err := h.getArticlesByDateRange(startDate, startDate.AddDate(0, 0, 42))
	if err != nil {
		return nil, err
	}

	days := make([]CalendarDay, 42)
	for i := 0; i < 42; i++ {
		d := startDate.AddDate(0, 0, i)
		dateKey := d.Format("2006-01-02")
		dayData := articlesByDate[dateKey]

		days[i] = CalendarDay{
			Date:           d,
			Day:            d.Day(),
			IsCurrentMonth: d.Month() == month,
			IsToday:        d.Year() == today.Year() && d.Month() == today.Month() && d.Day() == today.Day(),
			HasPublished:   dayData.hasPublished,
			HasScheduled:   dayData.hasScheduled,
			ArticleCount:   dayData.count,
		}
	}

	prevMonth := firstOfMonth.AddDate(0, -1, 0)
	nextMonth := firstOfMonth.AddDate(0, 1, 0)

	stats, err := h.calculateStats()
	if err != nil {
		return nil, err
	}

	articles, err := h.getArticlesForDate(selectedDate)
	if err != nil {
		return nil, err
	}

	cards := make([]*ArticleCard, 0, len(articles))
	for _, article := range articles {
		platforms, err := h.getPlatformStatuses(article.ID)
		if err != nil {
			return nil, err
		}
		cards = append(cards, &ArticleCard{
			Article:   article,
			Platforms: platforms,
		})
	}

	pipelineStatus, err := h.getPipelineStatus()
	if err != nil {
		return nil, err
	}

	return &CalendarData{
		Year:           year,
		Month:          month,
		MonthNum:       fmt.Sprintf("%02d", int(month)),
		MonthName:      month.String(),
		Days:           days,
		PrevMonth:      prevMonth.Format("2006-01"),
		NextMonth:      nextMonth.Format("2006-01"),
		Stats:          stats,
		SelectedDate:   selectedDate,
		Articles:       cards,
		PipelineStatus: pipelineStatus,
	}, nil
}

func (h *DashboardHandler) getPipelineStatus() (*PipelineStatusData, error) {
	status := &PipelineStatusData{}

	currentJob, err := models.GetCurrentRunningJob(h.db)
	if err != nil && err.Error() != "sql: no rows in result set" {
		return nil, err
	}
	status.CurrentJob = currentJob

	if currentJob != nil && currentJob.StartedAt != nil {
		elapsed := time.Since(*currentJob.StartedAt)
		if elapsed < time.Minute {
			status.ElapsedTime = fmt.Sprintf("%ds", int(elapsed.Seconds()))
		} else if elapsed < time.Hour {
			status.ElapsedTime = fmt.Sprintf("%dm %ds", int(elapsed.Minutes()), int(elapsed.Seconds())%60)
		} else {
			status.ElapsedTime = fmt.Sprintf("%dh %dm", int(elapsed.Hours()), int(elapsed.Minutes())%60)
		}
	}

	recentJobs, err := models.GetRecentCompletedOrFailedJobs(h.db, 5)
	if err != nil {
		return nil, err
	}
	status.RecentJobs = recentJobs

	queueLen, err := models.GetQueueLength(h.db)
	if err != nil {
		return nil, err
	}
	status.QueueLength = queueLen

	return status, nil
}

type dayArticleData struct {
	count        int
	hasPublished bool
	hasScheduled bool
}

func (h *DashboardHandler) getArticlesByDateRange(start, end time.Time) (map[string]dayArticleData, error) {
	result := make(map[string]dayArticleData)

	rows, err := h.db.Query(`
		SELECT SUBSTR(created_at, 1, 10) as date, status, COUNT(*) as count
		FROM articles
		WHERE SUBSTR(created_at, 1, 10) >= ? AND SUBSTR(created_at, 1, 10) < ?
		GROUP BY SUBSTR(created_at, 1, 10), status
	`, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var dateStr string
		var status string
		var count int
		if err := rows.Scan(&dateStr, &status, &count); err != nil {
			return nil, err
		}

		data := result[dateStr]
		data.count += count
		if status == string(models.StatusPublished) {
			data.hasPublished = true
		}
		result[dateStr] = data
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	schedRows, err := h.db.Query(`
		SELECT SUBSTR(scheduled_at, 1, 10) as date, COUNT(*) as count
		FROM articles
		WHERE scheduled_at IS NOT NULL
		AND SUBSTR(scheduled_at, 1, 10) >= ? AND SUBSTR(scheduled_at, 1, 10) < ?
		GROUP BY SUBSTR(scheduled_at, 1, 10)
	`, start.Format("2006-01-02"), end.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer schedRows.Close()

	for schedRows.Next() {
		var dateStr string
		var count int
		if err := schedRows.Scan(&dateStr, &count); err != nil {
			return nil, err
		}

		data := result[dateStr]
		data.hasScheduled = true
		result[dateStr] = data
	}

	return result, schedRows.Err()
}

func (h *DashboardHandler) getArticlesForDate(dateStr string) ([]*models.Article, error) {
	rows, err := h.db.Query(`
		SELECT id, slug, title, description, status, created_at, updated_at, research_path, scheduled_at
		FROM articles
		WHERE SUBSTR(created_at, 1, 10) = ? OR SUBSTR(scheduled_at, 1, 10) = ?
		ORDER BY created_at DESC
	`, dateStr, dateStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var articles []*models.Article
	for rows.Next() {
		a := &models.Article{}
		if err := rows.Scan(&a.ID, &a.Slug, &a.Title, &a.Description, &a.Status, &a.CreatedAt, &a.UpdatedAt, &a.ResearchPath, &a.ScheduledAt); err != nil {
			return nil, err
		}
		articles = append(articles, a)
	}
	return articles, rows.Err()
}

func (h *DashboardHandler) getPlatformStatuses(articleID int64) (map[models.Platform]PlatformStatus, error) {
	platforms := map[models.Platform]PlatformStatus{
		models.PlatformTwitter:  {},
		models.PlatformLinkedIn: {},
		models.PlatformMedium:   {},
		models.PlatformWebsite:  {},
	}

	versions, err := models.GetPlatformVersionsByArticle(h.db, articleID)
	if err != nil {
		return nil, err
	}

	for _, v := range versions {
		status := PlatformStatus{
			HasContent:  v.Content != "",
			IsPublished: v.PublishedAt != nil,
		}
		platforms[v.Platform] = status
	}

	return platforms, nil
}

func (h *DashboardHandler) calculateStats() (DashboardStats, error) {
	var stats DashboardStats

	err := h.db.QueryRow(`SELECT COUNT(*) FROM articles`).Scan(&stats.Total)
	if err != nil {
		return stats, err
	}

	err = h.db.QueryRow(`SELECT COUNT(*) FROM articles WHERE status = ?`, models.StatusReady).Scan(&stats.Ready)
	if err != nil {
		return stats, err
	}

	err = h.db.QueryRow(`SELECT COUNT(*) FROM articles WHERE status = ?`, models.StatusPublished).Scan(&stats.Published)
	if err != nil {
		return stats, err
	}

	return stats, nil
}
