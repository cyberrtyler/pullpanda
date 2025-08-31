package server

import (
	"crypto/rand"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"pullpanda/internal/db"
	"pullpanda/internal/git"
	"pullpanda/internal/llm"
	"pullpanda/internal/provider"
	"pullpanda/internal/provider/github"
	"pullpanda/internal/provider/gitlab"

	"github.com/gin-gonic/gin"
)

// processIssue handles the core issue processing logic
func processIssue(database *sql.DB, registry *provider.Registry, id int) (string, error) {
	issue, err := db.GetIssue(database, id)
	if err != nil {
		return "", fmt.Errorf("issue %d not found: %v", id, err)
	}

	// Ensure repository is available in /tmp/
	repoURL := os.Getenv("REPO_CLONE_URL")
	log.Printf("[PROCESS] Ensuring repository %s is available", repoURL)
	tmpDir, err := git.EnsureRepo(repoURL)
	if err != nil {
		log.Printf("[PROCESS] Repository setup failed: %v", err)
		return "", fmt.Errorf("failed to ensure repository: %v", err)
	}
	log.Printf("[PROCESS] Repository ready at %s", tmpDir)

	// Setup git config
	log.Printf("[PROCESS] Setting up git config")
	if err := git.SetupGitConfig(tmpDir); err != nil {
		return "", fmt.Errorf("failed to setup git config: %v", err)
	}

	// Read repository context
	log.Printf("[PROCESS] Reading repository context")
	context := ""
	
	// Include directory structure first
	if dirStructure, err := exec.Command("find", tmpDir, "-type", "f", "-name", "*.go", "-o", "-name", "*.js", "-o", "-name", "*.py", "-o", "-name", "*.md", "-o", "-name", "*.json", "-o", "-name", "*.yaml", "-o", "-name", "*.yml").Output(); err == nil {
		context += "=== DIRECTORY STRUCTURE ===\n" + string(dirStructure) + "\n\n"
	}
	
	// Include README if it exists with line numbers
	if readme, err := os.ReadFile(fmt.Sprintf("%s/README.md", tmpDir)); err == nil {
		lines := strings.Split(string(readme), "\n")
		numberedContent := ""
		for i, line := range lines {
			numberedContent += fmt.Sprintf("%4d: %s\n", i+1, line)
		}
		context += "=== README.md (with line numbers) ===\n" + numberedContent + "\n\n"
		log.Printf("[PROCESS] README.md length: %d characters, %d lines", len(readme), len(lines))
	} else {
		log.Printf("[PROCESS] No README.md found in target repository")
	}
	
	// Include any files mentioned in the issue or common files to check
	commonFiles := []string{"package.json", "go.mod", "Cargo.toml", "requirements.txt", "Makefile", "Dockerfile"}
	for _, file := range commonFiles {
		if content, err := os.ReadFile(fmt.Sprintf("%s/%s", tmpDir, file)); err == nil {
			context += fmt.Sprintf("=== %s ===\n%s\n\n", file, string(content))
			log.Printf("[PROCESS] Found %s (%d chars)", file, len(content))
		}
	}
	
	log.Printf("[PROCESS] Total context length: %d characters", len(context))
	
	log.Printf("[PROCESS] Calling Claude API for issue: %s", issue.Title)
	diff, err := llm.CallClaude(issue.Title, issue.Description, context)
	if err != nil {
		return "", fmt.Errorf("Claude API failed: %v", err)
	}

	// Apply changes
	log.Printf("[PROCESS] Applying diff")
	if err := git.ApplyDiff(tmpDir, diff); err != nil {
		return "", fmt.Errorf("failed to apply diff: %v", err)
	}

	// Generate unique branch name with UUID
	uuid := generateShortUUID()
	branchName := fmt.Sprintf("fix-issue-%d-%s", id, uuid)
	commitMessage := fmt.Sprintf("Fix for issue #%d", id)
	log.Printf("[PROCESS] Committing and pushing branch %s", branchName)
	if err := git.CommitAndPush(tmpDir, branchName, commitMessage); err != nil {
		return "", fmt.Errorf("failed to commit and push: %v", err)
	}

	// Create pull/merge request using any configured provider
	log.Printf("[PROCESS] Creating pull/merge request")
	configured := registry.GetConfigured()
	if len(configured) == 0 {
		return "", fmt.Errorf("no Git providers configured")
	}
	
	// Use the first configured provider for creating PR/MR
	selectedProvider := configured[0]
	log.Printf("[PROCESS] Using %s provider for pull/merge request", selectedProvider.Name())
	
	if err := selectedProvider.CreatePullRequest(branchName, id, issue.Title, issue.Description); err != nil {
		return "", fmt.Errorf("failed to create pull/merge request: %v", err)
	}

	// Mark as done only if everything succeeded
	if err := db.MarkDone(database, id); err != nil {
		return "", fmt.Errorf("failed to mark issue as done: %v", err)
	}

	log.Printf("[PROCESS] Successfully processed issue %d - branch: %s", id, branchName)
	return branchName, nil
}

func New(database *sql.DB) *gin.Engine {
	r := gin.Default()
	
	// Initialize provider registry
	registry := provider.NewRegistry()
	registry.Register(gitlab.New())
	registry.Register(github.New())

	// Add health check endpoint
	r.GET("/health", func(c *gin.Context) {
		configured := registry.GetConfigured()
		c.JSON(http.StatusOK, gin.H{
			"status":             "healthy",
			"timestamp":          time.Now().Unix(),
			"version":            "1.0.0",
			"configured_providers": len(configured),
		})
	})
	
	// Add provider status endpoint
	r.GET("/providers", func(c *gin.Context) {
		all := registry.GetAll()
		configured := registry.GetConfigured()
		
		providerStatus := make(map[string]gin.H)
		for name, provider := range all {
			providerStatus[name] = gin.H{
				"configured":     provider.IsConfigured(),
				"required_vars":  provider.GetRequiredEnvVars(),
			}
		}
		
		c.JSON(http.StatusOK, gin.H{
			"total_providers":      len(all),
			"configured_providers": len(configured),
			"providers":           providerStatus,
		})
	})

	r.POST("/webhook", func(c *gin.Context) {
		log.Printf("[WEBHOOK] Received webhook request from %s", c.ClientIP())
		
		// Check if any providers are configured
		configured := registry.GetConfigured()
		if len(configured) == 0 {
			log.Printf("[WEBHOOK] No configured providers available")
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "No Git providers configured"})
			return
		}
		
		log.Printf("[WEBHOOK] Available providers: %d configured", len(configured))
		
		// Try to parse webhook with configured providers
		webhookSecret := os.Getenv("WEBHOOK_SECRET")
		issue, usedProvider, err := registry.ParseWebhook(c, webhookSecret)
		if err != nil {
			log.Printf("[WEBHOOK] Failed to parse webhook: %v", err)
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Failed to parse webhook: %v", err)})
			return
		}

		log.Printf("[WEBHOOK] Successfully parsed %s webhook for issue %d: %s", usedProvider.Name(), issue.ID, issue.Title)

		// Insert issue into database
		if err := db.InsertIssue(database, issue.ID, issue.Title, issue.Description); err != nil {
			log.Printf("[WEBHOOK] Failed to store issue %d: %v", issue.ID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Failed to store issue: %v", err)})
			return
		}

		log.Printf("[WEBHOOK] Successfully stored issue %d: %s", issue.ID, issue.Title)
		
		// Automatically trigger processing in a goroutine to avoid blocking the webhook response
		go func() {
			log.Printf("[WEBHOOK] Auto-processing issue %d: %s", issue.ID, issue.Title)
			if branchName, err := processIssue(database, registry, issue.ID); err != nil {
				log.Printf("[WEBHOOK] Auto-processing failed for issue %d: %v", issue.ID, err)
			} else {
				log.Printf("[WEBHOOK] Auto-processing completed for issue %d - branch: %s", issue.ID, branchName)
			}
		}()
		
		c.JSON(http.StatusOK, gin.H{
			"status":    "ok", 
			"issue_id":  issue.ID,
			"provider":  usedProvider.Name(),
			"auto_processing": "started",
		})
	})

	r.GET("/pending", func(c *gin.Context) {
		log.Printf("[PENDING] Request from %s", c.ClientIP())
		issues, err := db.ListPending(database)
		if err != nil {
			log.Printf("[PENDING] Database error: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error"})
			return
		}
		log.Printf("[PENDING] Found %d pending issues", len(issues))
		c.JSON(http.StatusOK, issues)
	})

	r.POST("/process/:id", func(c *gin.Context) {
		var id int
		fmt.Sscanf(c.Param("id"), "%d", &id)
		log.Printf("[PROCESS] Manual processing for issue %d from %s", id, c.ClientIP())
		
		if branchName, err := processIssue(database, registry, id); err != nil {
			log.Printf("[PROCESS] Manual processing failed for issue %d: %v", id, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		} else {
			c.JSON(http.StatusOK, gin.H{"status": "done", "branch": branchName})
		}
	})

	return r
}

// generateShortUUID generates an 8-character UUID
func generateShortUUID() string {
	bytes := make([]byte, 4) // 4 bytes = 8 hex characters
	rand.Read(bytes)
	return fmt.Sprintf("%x", bytes)
}
