package main

import (
	"log"
	"os"

	"github.com/joho/godotenv"
	"pullpanda/internal/db"
	"pullpanda/internal/provider"
	"pullpanda/internal/provider/github"
	"pullpanda/internal/provider/gitlab"
	"pullpanda/internal/server"
)

func main() {
    // Load .env file
    if err := godotenv.Load(); err != nil {
        log.Println("No .env file found, relying on environment variables")
    }

    // Initialize provider registry to check configurations
    registry := provider.NewRegistry()
    registry.Register(gitlab.New())
    registry.Register(github.New())

    // Check for required base environment variables
    baseRequired := []string{"CLAUDE_API_KEY", "REPO_CLONE_URL"}
    for _, v := range baseRequired {
        if os.Getenv(v) == "" {
            log.Fatalf("Missing required environment variable: %s", v)
        }
    }

    // Check provider configurations
    configured := registry.GetConfigured()
    if len(configured) == 0 {
        log.Println("WARNING: No Git providers are configured!")
        log.Println("Configure at least one of the following:")
        
        all := registry.GetAll()
        for name, provider := range all {
            log.Printf("  %s provider requires: %v", name, provider.GetRequiredEnvVars())
        }
        
        log.Println("Server will start but won't be able to process webhooks or create pull requests.")
    } else {
        log.Printf("Found %d configured provider(s):", len(configured))
        for _, p := range configured {
            log.Printf("  - %s", p.Name())
        }
    }
    
    log.Println("Environment variables validated successfully")

    // Init DB
    log.Println("Initializing database...")
    database, err := db.Init("issues.db")
    if err != nil {
        log.Fatalf("Failed to initialize database: %v", err)
    }
    defer database.Close()
    log.Println("Database initialized successfully")

    // Start server
    log.Println("Starting PullPanda server...")
    r := server.New(database)
    log.Println("Server running on :5000")
    log.Println("Health check: http://localhost:5000/health")
    if err := r.Run(":5000"); err != nil {
        log.Fatalf("Server failed to start: %v", err)
    }
}
