package handlers

import (
	"database/sql"
	"html/template"
	"io"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"inkrunner/internal/auth"
)

type RouterConfig struct {
	DB          *sql.DB
	ResearchDir string
	Templates   *template.Template
	Logger      *log.Logger
}

func SetupRouter(cfg RouterConfig) *gin.Engine {
	r := gin.New()

	r.Use(recoveryMiddleware(cfg.Logger))
	r.Use(requestLogger(cfg.Logger))

	if cfg.Templates != nil {
		r.SetHTMLTemplate(cfg.Templates)
	}

	r.Static("/static", "web/static")

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	authHandler := NewAuthHandler(cfg.DB)
	r.GET("/login", authHandler.LoginPage)
	r.POST("/login", authHandler.Login)

	protected := r.Group("/")
	protected.Use(auth.RequireAuth())
	{
		dashboardHandler := NewDashboardHandler(cfg.DB, cfg.Templates)
		protected.GET("/", dashboardHandler.Index)
		protected.GET("/dashboard", dashboardHandler.Index)

		articleHandler := NewArticleHandlerWithTemplates(cfg.DB, cfg.ResearchDir, cfg.Templates)
		protected.GET("/articles", articleHandler.ListArticles)
		protected.GET("/articles/new", articleHandler.NewArticle)
		protected.GET("/articles/new/manual", articleHandler.NewArticleManual)
		protected.POST("/articles", articleHandler.CreateArticle)
		protected.GET("/articles/:slug/edit", articleHandler.EditArticle)
		protected.POST("/articles/:slug", articleHandler.UpdateArticle)
		protected.POST("/articles/:slug/delete", articleHandler.DeleteArticle)
		protected.POST("/articles/:slug/autosave", articleHandler.Autosave)
		protected.POST("/articles/:slug/autosave/twitter", articleHandler.AutosaveTwitter)
		protected.POST("/articles/:slug/autosave/linkedin", articleHandler.AutosaveLinkedIn)
		protected.POST("/articles/:slug/autosave/medium", articleHandler.AutosaveMedium)
		protected.POST("/articles/:slug/autosave/images", articleHandler.AutosaveImages)
		protected.POST("/articles/:slug/mark-ready", articleHandler.MarkReady)

		previewHandler := NewPreviewHandler(cfg.DB)
		protected.POST("/articles/:slug/preview", previewHandler.RenderPreview)

		promptsHandler := NewPromptsHandler(cfg.DB, cfg.ResearchDir, cfg.Templates)
		protected.GET("/articles/:slug/prompts", promptsHandler.GetPrompts)
		protected.POST("/articles/:slug/generate-prompts", promptsHandler.GeneratePrompts)
		protected.POST("/articles/:slug/prompts/:order", promptsHandler.UpdatePrompt)

		trackingHandler := NewTrackingHandler(cfg.DB)
		protected.GET("/articles/:slug/platform-status/:platform", trackingHandler.GetPlatformStatus)
		protected.POST("/articles/:slug/mark-copied/:platform", trackingHandler.MarkCopied)
		protected.POST("/articles/:slug/mark-published/:platform", trackingHandler.MarkPublished)

		publishHandler := NewPublishHandler(cfg.DB, cfg.ResearchDir, cfg.Templates)
		protected.POST("/articles/:slug/publish-website", publishHandler.PublishWebsite)

		imageHandler := NewImageHandler(cfg.DB, cfg.ResearchDir)
		protected.POST("/articles/:slug/upload-image/:order", imageHandler.UploadImage)
		protected.POST("/articles/:slug/delete-image/:order", imageHandler.DeleteImage)
		protected.GET("/articles/:slug/image/:filename", imageHandler.ServeImage)

		scheduleHandler := NewScheduleHandler(cfg.DB)
		protected.POST("/articles/:slug/schedule", scheduleHandler.Schedule)
		protected.POST("/articles/:slug/clear-schedule", scheduleHandler.ClearSchedule)

		pipelineHandler := NewPipelineHandler(cfg.DB, cfg.Templates)
		protected.POST("/articles/generate", pipelineHandler.Generate)
		protected.GET("/articles/review/:job_id", pipelineHandler.Review)
		protected.POST("/articles/pipeline/:job_id/cancel", pipelineHandler.Cancel)
		protected.POST("/articles/pipeline/:job_id/refine", pipelineHandler.Refine)
		protected.POST("/articles/pipeline/:job_id/start", pipelineHandler.Start)
		protected.POST("/articles/pipeline/:job_id/dismiss", pipelineHandler.Dismiss)

		settingsHandler := NewSettingsHandler(cfg.DB, cfg.Templates)
		protected.GET("/settings", settingsHandler.Settings)
		protected.POST("/settings/password", settingsHandler.ChangePassword)

		protected.GET("/logout", authHandler.Logout)
	}

	return r
}

func requestLogger(logger *log.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()
		method := c.Request.Method
		clientIP := c.ClientIP()

		if query != "" {
			path = path + "?" + query
		}

		logger.Printf("%s %s %s %d %v", clientIP, method, path, status, latency)
	}
}

func recoveryMiddleware(logger *log.Logger) gin.HandlerFunc {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	return func(c *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				logger.Printf("PANIC: %v", err)
				c.AbortWithStatus(500)
			}
		}()
		c.Next()
	}
}
