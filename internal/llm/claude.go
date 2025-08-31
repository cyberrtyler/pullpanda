package llm

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/go-resty/resty/v2"
)

func CallClaude(title, desc, context string) (string, error) {
	client := resty.New()
	model := os.Getenv("CLAUDE_MODEL")
	if model == "" {
		model = "claude-3-5-sonnet-20241022" // Default to current model
	}
	
	payload := map[string]interface{}{
		"model":      model,
		"max_tokens": 4000,
		"system":     "You are an AI developer. Generate a valid unified diff to fix the issue. For new files, use format: 'diff --git a/file b/file\\nnew file mode 100644\\nindex 0000000..hash\\n--- /dev/null\\n+++ b/file'. For existing files, use standard unified diff with proper --- and +++ headers. Only return the diff, no explanations or markdown code blocks.",
		"messages": []map[string]string{
			{"role": "user", "content": fmt.Sprintf("Issue: %s\n\nDescription: %s\n\nRepository Context:\n%s\n\nGenerate a unified diff to fix this issue. Make sure the line numbers in your diff accurately match the actual file content shown above. Pay careful attention to the exact line numbers where changes should be made.", title, desc, context)},
		},
	}
	
	// Retry logic for overloaded errors
	maxRetries := 3
	for attempt := 1; attempt <= maxRetries; attempt++ {
		resp, err := client.R().
			SetHeader("x-api-key", os.Getenv("CLAUDE_API_KEY")).
			SetHeader("Content-Type", "application/json").
			SetHeader("anthropic-version", "2023-06-01").
			SetBody(payload).
			Post("https://api.anthropic.com/v1/messages")
		if err != nil {
			return "", err
		}

		var out map[string]interface{}
		if err := json.Unmarshal(resp.Body(), &out); err != nil {
			return "", fmt.Errorf("failed to parse Claude API response: %w", err)
		}
		
		// Check for API errors
		if errorMsg, exists := out["error"]; exists {
			errorMap, ok := errorMsg.(map[string]interface{})
			if ok {
				if errorType, exists := errorMap["type"]; exists && errorType == "overloaded_error" {
					if attempt < maxRetries {
						time.Sleep(time.Duration(attempt) * time.Second)
						continue
					}
				}
			}
			return "", fmt.Errorf("Claude API error: %v", errorMsg)
		}
		
		// Safely extract content
		content, ok := out["content"].([]interface{})
		if !ok || len(content) == 0 {
			return "", fmt.Errorf("invalid response format: missing content array")
		}
		
		firstContent, ok := content[0].(map[string]interface{})
		if !ok {
			return "", fmt.Errorf("invalid response format: content[0] is not an object")
		}
		
		text, ok := firstContent["text"].(string)
		if !ok {
			return "", fmt.Errorf("invalid response format: missing text field")
		}
		
		return text, nil
	}
	
	return "", fmt.Errorf("max retries exceeded")
}
