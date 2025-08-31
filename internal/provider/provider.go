package provider

import (
	"log"

	"github.com/gin-gonic/gin"
)

// Issue represents a parsed issue from any Git hosting platform
type Issue struct {
	ID          int
	Title       string
	Description string
}

// WebhookPayload represents the raw webhook data
type WebhookPayload struct {
	Headers map[string]string
	Body    map[string]interface{}
}

// Provider interface defines the contract for Git hosting platform implementations
type Provider interface {
	// Name returns the name of the provider (e.g., "gitlab", "github")
	Name() string
	
	// ValidateWebhook validates the incoming webhook signature/token
	ValidateWebhook(payload *WebhookPayload, secret string) error
	
	// ParseIssueWebhook extracts issue data from webhook payload
	ParseIssueWebhook(payload *WebhookPayload) (*Issue, error)
	
	// CreatePullRequest creates a pull/merge request
	CreatePullRequest(branch string, issueID int, title, description string) error
	
	// IsConfigured returns true if all required environment variables are set
	IsConfigured() bool
	
	// GetRequiredEnvVars returns list of required environment variables
	GetRequiredEnvVars() []string
}

// Registry manages available providers
type Registry struct {
	providers map[string]Provider
}

// NewRegistry creates a new provider registry
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
	}
}

// Register adds a provider to the registry
func (r *Registry) Register(provider Provider) {
	r.providers[provider.Name()] = provider
}

// Get retrieves a provider by name
func (r *Registry) Get(name string) (Provider, bool) {
	provider, exists := r.providers[name]
	return provider, exists
}

// GetConfigured returns all configured providers
func (r *Registry) GetConfigured() []Provider {
	var configured []Provider
	for _, provider := range r.providers {
		if provider.IsConfigured() {
			configured = append(configured, provider)
		}
	}
	return configured
}

// GetAll returns all registered providers
func (r *Registry) GetAll() map[string]Provider {
	return r.providers
}

// ParseWebhook attempts to parse webhook with all configured providers
func (r *Registry) ParseWebhook(c *gin.Context, secret string) (*Issue, Provider, error) {
	headers := make(map[string]string)
	for key, values := range c.Request.Header {
		if len(values) > 0 {
			headers[key] = values[0]
		}
	}
	
	var body map[string]interface{}
	if err := c.BindJSON(&body); err != nil {
		return nil, nil, err
	}
	
	payload := &WebhookPayload{
		Headers: headers,
		Body:    body,
	}
	
	// Log the raw webhook payload for debugging
	log.Printf("[WEBHOOK] Raw payload headers: %v", headers)
	log.Printf("[WEBHOOK] Raw payload body keys: %v", getBodyKeys(body))
	if objectKind, exists := body["object_kind"]; exists {
		log.Printf("[WEBHOOK] Raw payload object_kind: %v", objectKind)
	}
	
	// Try each configured provider
	configured := r.GetConfigured()
	for _, provider := range configured {
		log.Printf("[WEBHOOK] Trying provider: %s", provider.Name())
		// Validate webhook signature
		if err := provider.ValidateWebhook(payload, secret); err != nil {
			continue // Try next provider
		}
		
		// Try to parse issue
		issue, err := provider.ParseIssueWebhook(payload)
		if err != nil {
			continue // Try next provider
		}
		
		return issue, provider, nil
	}
	
	return nil, nil, &WebhookError{Message: "No provider could handle this webhook"}
}

// WebhookError represents a webhook parsing error
type WebhookError struct {
	Message string
}

func (e *WebhookError) Error() string {
	return e.Message
}

// Helper function to get body keys for logging
func getBodyKeys(body map[string]interface{}) []string {
	var keys []string
	for key := range body {
		keys = append(keys, key)
	}
	return keys
}