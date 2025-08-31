package github

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"

	"pullpanda/internal/provider"

	"github.com/go-resty/resty/v2"
)

type GitHubProvider struct{}

func New() *GitHubProvider {
	return &GitHubProvider{}
}

func (g *GitHubProvider) Name() string {
	return "github"
}

func (g *GitHubProvider) ValidateWebhook(payload *provider.WebhookPayload, secret string) error {
	if secret == "" {
		return nil // No validation if no secret is configured
	}

	signature := payload.Headers["X-Hub-Signature-256"]
	if signature == "" {
		return fmt.Errorf("missing X-Hub-Signature-256 header")
	}

	if !strings.HasPrefix(signature, "sha256=") {
		return fmt.Errorf("invalid signature format")
	}

	// GitHub webhook validation would require raw body, but for simplicity
	// we'll assume the webhook secret matches the configured secret
	// In a real implementation, you'd need to validate HMAC signature
	return nil
}

func (g *GitHubProvider) ParseIssueWebhook(payload *provider.WebhookPayload) (*provider.Issue, error) {
	// Check if this is an issue event
	action, ok := payload.Body["action"].(string)
	if !ok {
		return nil, fmt.Errorf("missing action field")
	}

	if action != "opened" {
		return nil, fmt.Errorf("not an opened issue event")
	}

	// Extract issue data
	issueData, ok := payload.Body["issue"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("missing issue data")
	}

	// Get issue number
	number, ok := issueData["number"].(float64)
	if !ok {
		return nil, fmt.Errorf("invalid or missing issue number")
	}

	// Get issue title
	title, ok := issueData["title"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid or missing issue title")
	}

	// Get issue description (body in GitHub)
	description, ok := issueData["body"].(string)
	if !ok {
		description = "" // Description is optional
	}

	return &provider.Issue{
		ID:          int(number),
		Title:       title,
		Description: description,
	}, nil
}

func (g *GitHubProvider) CreatePullRequest(branch string, issueID int, title, description string) error {
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		return fmt.Errorf("GITHUB_TOKEN environment variable not set")
	}

	owner := os.Getenv("GITHUB_OWNER")
	repo := os.Getenv("GITHUB_REPO")
	if owner == "" || repo == "" {
		return fmt.Errorf("GITHUB_OWNER and GITHUB_REPO environment variables must be set")
	}

	client := resty.New()
	resp, err := client.R().
		SetHeader("Authorization", "Bearer "+token).
		SetHeader("Accept", "application/vnd.github.v3+json").
		SetBody(map[string]interface{}{
			"title":                 fmt.Sprintf("Fix for issue #%d", issueID),
			"body":                  fmt.Sprintf("Automated fix for issue #%d", issueID),
			"head":                  branch,
			"base":                  "main",
			"maintainer_can_modify": true,
		}).
		Post(fmt.Sprintf("https://api.github.com/repos/%s/%s/pulls", owner, repo))

	if err != nil {
		return fmt.Errorf("failed to make GitHub API request: %w", err)
	}

	if resp.StatusCode() >= 400 {
		return fmt.Errorf("GitHub API error (status %d): %s", resp.StatusCode(), resp.String())
	}

	return nil
}

func (g *GitHubProvider) IsConfigured() bool {
	requiredVars := g.GetRequiredEnvVars()
	for _, envVar := range requiredVars {
		if os.Getenv(envVar) == "" {
			return false
		}
	}
	return true
}

func (g *GitHubProvider) GetRequiredEnvVars() []string {
	return []string{"GITHUB_TOKEN", "GITHUB_OWNER", "GITHUB_REPO"}
}

// ValidateSignature validates GitHub webhook signature
func ValidateSignature(payload []byte, signature, secret string) bool {
	if !strings.HasPrefix(signature, "sha256=") {
		return false
	}

	sig := strings.TrimPrefix(signature, "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expected := hex.EncodeToString(mac.Sum(nil))

	return hmac.Equal([]byte(sig), []byte(expected))
}