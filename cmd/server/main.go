package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"inkrunner/internal/auth"
	"inkrunner/internal/database"
	"inkrunner/internal/handlers"
	"inkrunner/internal/pipeline"
	"inkrunner/internal/seed"
)

func main() {
	logger := log.New(os.Stdout, "[inkrunner] ", log.LstdFlags)

	if err := godotenv.Load(); err != nil {
		logger.Println("No .env file found, using environment variables")
	}

	dbPath := os.Getenv("DATABASE_PATH")
	if dbPath == "" {
		dbPath = "inkrunner.db"
	}

	db, err := database.Open(dbPath)
	if err != nil {
		logger.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()
	logger.Printf("Database initialized at %s", dbPath)

	researchDir := os.Getenv("RESEARCH_DIR")
	if researchDir == "" {
		researchDir = "research"
	}

	result, err := seed.FromResearch(db, researchDir)
	if err != nil {
		logger.Printf("Warning: failed to seed from research: %v", err)
	} else if result.ArticlesImported > 0 {
		logger.Printf("Seeded %d articles with %d platform versions from research directory",
			result.ArticlesImported, result.VersionsImported)
	}

	if err := auth.SeedAdminUser(db); err != nil {
		logger.Fatalf("Failed to seed admin user: %v", err)
	}

	auth.InitStore()

	templatesDir := os.Getenv("TEMPLATES_DIR")
	if templatesDir == "" {
		templatesDir = "internal/templates"
	}

	templates, err := handlers.LoadTemplates(templatesDir)
	if err != nil {
		logger.Fatalf("Failed to load templates: %v", err)
	}

	cfg := handlers.RouterConfig{
		DB:          db,
		ResearchDir: researchDir,
		Templates:   templates,
		Logger:      logger,
	}
	router := handlers.SetupRouter(cfg)

	pipelineDir := os.Getenv("PIPELINE_DIR")
	if pipelineDir == "" {
		pipelineDir = ".pipeline"
	}

	monitorCtx, monitorCancel := context.WithCancel(context.Background())
	monitor := pipeline.NewMonitor(db, pipelineDir, logger)
	go monitor.Start(monitorCtx)

	port := os.Getenv("PORT")
	if port == "" {
		port = "9080"
	}

	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		logger.Printf("Starting inkrunner on port %s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("Server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	logger.Println("Shutting down server...")

	monitorCancel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Fatalf("Server forced to shutdown: %v", err)
	}

	logger.Println("Server stopped")
}
