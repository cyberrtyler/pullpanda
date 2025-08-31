package gitlab

import (
	"fmt"
	"log"
	"os"

	"pullpanda/internal/provider"

	"github.com/go-resty/resty/v2"
)

type GitLabProvider struct{}

func New() *GitLabProvider {
	return &GitLabProvider{}
}

func (g *GitLabProvider) Name() string {
	return "gitlab"
}

func (g *GitLabProvider) ValidateWebhook(payload *provider.WebhookPayload, secret string) error {
	log.Printf("[GITLAB] Validating webhook - secret configured: %t", secret != "")
	
	if secret == "" {
		log.Printf("[GITLAB] No webhook secret configured, skipping validation")
		return nil // No validation if no secret is configured
	}

	token := payload.Headers["X-Gitlab-Token"]
	log.Printf("[GITLAB] Looking for X-Gitlab-Token header, found: %t", token != "")
	
	if token == "" {
		log.Printf("[GITLAB] Missing X-Gitlab-Token header")
		return fmt.Errorf("missing X-Gitlab-Token header")
	}

	if token != secret {
		log.Printf("[GITLAB] Invalid webhook token")
		return fmt.Errorf("invalid webhook token")
	}

	log.Printf("[GITLAB] Webhook validation passed")
	return nil
}

func (g *GitLabProvider) ParseIssueWebhook(payload *provider.WebhookPayload) (*provider.Issue, error) {
	// Log the webhook details for debugging
	log.Printf("[GITLAB] Processing webhook payload")
	if objectKindVal, exists := payload.Body["object_kind"]; exists {
		log.Printf("[GITLAB] Webhook object_kind: %v", objectKindVal)
	} else {
		log.Printf("[GITLAB] Webhook missing object_kind field")
	}
	
	// Check if this is an issue event
	objectKind, ok := payload.Body["object_kind"].(string)
	if !ok || objectKind != "issue" {
		log.Printf("[GITLAB] Webhook rejected: not an issue event (object_kind=%v, ok=%v)", objectKind, ok)
		return nil, fmt.Errorf("not an issue event")
	}

	// Get object attributes
	attrs, ok := payload.Body["object_attributes"].(map[string]interface{})
	if !ok {
		log.Printf("[GITLAB] Webhook missing object_attributes field")
		return nil, fmt.Errorf("missing object_attributes")
	}

	// Check action
	action, ok := attrs["action"].(string)
	if !ok || action != "open" {
		log.Printf("[GITLAB] Webhook rejected: not an open action (action=%v, ok=%v)", action, ok)
		return nil, fmt.Errorf("not an open action")
	}
	
	log.Printf("[GITLAB] Valid issue webhook: action=%s", action)

	// Extract issue data
	iid, ok := attrs["iid"].(float64)
	if !ok {
		return nil, fmt.Errorf("invalid or missing issue iid")
	}

	title, ok := attrs["title"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid or missing issue title")
	}

	description, ok := attrs["description"].(string)
	if !ok {
		description = "" // Description is optional
	}

	return &provider.Issue{
		ID:          int(iid),
		Title:       title,
		Description: description,
	}, nil
}

func (g *GitLabProvider) CreatePullRequest(branch string, issueID int, title, description string) error {
	token := os.Getenv("GITLAB_TOKEN")
	if token == "" {
		return fmt.Errorf("GITLAB_TOKEN environment variable not set")
	}

	projectID := os.Getenv("GITLAB_PROJECT_ID")
	if projectID == "" {
		return fmt.Errorf("GITLAB_PROJECT_ID environment variable not set")
	}

	client := resty.New()
	resp, err := client.R().
		SetHeader("PRIVATE-TOKEN", token).
		SetBody(map[string]interface{}{
			"source_branch": branch,
			"target_branch": "main",
			"title":         fmt.Sprintf("Fix for issue #%d", issueID),
			"description":   fmt.Sprintf("Automated fix for issue #%d", issueID),
		}).
		Post(fmt.Sprintf("https://gitlab.com/api/v4/projects/%s/merge_requests", projectID))

	if err != nil {
		return fmt.Errorf("failed to make GitLab API request: %w", err)
	}

	if resp.StatusCode() >= 400 {
		return fmt.Errorf("GitLab API error (status %d): %s", resp.StatusCode(), resp.String())
	}

	return nil
}

func (g *GitLabProvider) IsConfigured() bool {
	requiredVars := g.GetRequiredEnvVars()
	for _, envVar := range requiredVars {
		if os.Getenv(envVar) == "" {
			return false
		}
	}
	return true
}

func (g *GitLabProvider) GetRequiredEnvVars() []string {
	return []string{"GITLAB_TOKEN", "GITLAB_PROJECT_ID"}
}

// Legacy function for backward compatibility
func CreateMergeRequest(branch string, issueID int) error {
	provider := New()
	return provider.CreatePullRequest(branch, issueID, "", "")
}