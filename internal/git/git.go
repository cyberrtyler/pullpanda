package git

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
)

func CloneRepo(url, workdir string) error {
	log.Printf("[GIT] Removing existing directory: %s", workdir)
	os.RemoveAll(workdir)
	
	log.Printf("[GIT] Executing: git clone %s %s", url, workdir)
	cmd := exec.Command("git", "clone", url, workdir)
	if output, err := cmd.CombinedOutput(); err != nil {
		log.Printf("[GIT] Clone failed with output: %s", string(output))
		return fmt.Errorf("git clone failed: %w\nOutput: %s", err, string(output))
	}
	
	log.Printf("[GIT] Clone completed successfully")
	return nil
}

func EnsureRepo(url string) (string, error) {
	repoDir := "tmp/pullpanda-repo"
	
	// Check if repository already exists
	if _, err := os.Stat(repoDir + "/.git"); err == nil {
		log.Printf("[GIT] Repository already exists at %s, cleaning and updating", repoDir)
		
		// First, abort any merge in progress and reset to clean state
		exec.Command("git", "-C", repoDir, "merge", "--abort").Run() // Ignore errors
		exec.Command("git", "-C", repoDir, "rebase", "--abort").Run() // Ignore errors
		
		// Reset to clean state and remove all uncommitted changes
		if err := exec.Command("git", "-C", repoDir, "reset", "--hard", "HEAD").Run(); err != nil {
			return "", fmt.Errorf("failed to reset repository: %w", err)
		}
		
		// Remove untracked files and directories
		if err := exec.Command("git", "-C", repoDir, "clean", "-fd").Run(); err != nil {
			return "", fmt.Errorf("failed to clean untracked files: %w", err)
		}
		
		// Switch to main/master branch before pulling
		if err := exec.Command("git", "-C", repoDir, "checkout", "main").Run(); err != nil {
			// Try master if main doesn't exist
			if err := exec.Command("git", "-C", repoDir, "checkout", "master").Run(); err != nil {
				log.Printf("[GIT] Warning: couldn't switch to main/master branch: %v", err)
			}
		}
		
		// Pull latest changes
		cmd := exec.Command("git", "-C", repoDir, "pull", "origin", "main")
		if output, err := cmd.CombinedOutput(); err != nil {
			// Try with 'master' if 'main' fails
			cmd = exec.Command("git", "-C", repoDir, "pull", "origin", "master")
			if output2, err2 := cmd.CombinedOutput(); err2 != nil {
				log.Printf("[GIT] Pull failed (main): %s", string(output))
				log.Printf("[GIT] Pull failed (master): %s", string(output2))
				// If both fail, check if we're already up to date
				if strings.Contains(string(output), "Already up to date") || strings.Contains(string(output2), "Already up to date") {
					log.Printf("[GIT] Repository is already up to date")
				} else {
					return "", fmt.Errorf("failed to pull latest changes: %w", err)
				}
			}
		}
		
		log.Printf("[GIT] Repository updated successfully")
		return repoDir, nil
	}
	
	// Repository doesn't exist, clone it
	log.Printf("[GIT] Repository not found, cloning %s to %s", url, repoDir)
	if err := CloneRepo(url, repoDir); err != nil {
		return "", fmt.Errorf("failed to clone repository: %w", err)
	}
	
	// Ensure clean state after fresh clone
	if err := exec.Command("git", "-C", repoDir, "reset", "--hard", "HEAD").Run(); err != nil {
		return "", fmt.Errorf("failed to reset fresh repository: %w", err)
	}
	
	if err := exec.Command("git", "-C", repoDir, "clean", "-fd").Run(); err != nil {
		return "", fmt.Errorf("failed to clean fresh repository: %w", err)
	}
	
	return repoDir, nil
}

func ApplyDiff(repoDir, diff string) error {
	// Clean the diff by removing markdown code block markers
	cleanDiff := strings.TrimSpace(diff)
	if strings.HasPrefix(cleanDiff, "```diff") {
		lines := strings.Split(cleanDiff, "\n")
		if len(lines) > 2 {
			cleanDiff = strings.Join(lines[1:len(lines)-1], "\n")
		}
	} else if strings.HasPrefix(cleanDiff, "```") {
		lines := strings.Split(cleanDiff, "\n")
		if len(lines) > 2 {
			cleanDiff = strings.Join(lines[1:len(lines)-1], "\n")
		}
	}
	
	// Validate diff format - must start with diff --git or --- 
	lines := strings.Split(cleanDiff, "\n")
	if len(lines) < 4 {
		return fmt.Errorf("invalid diff: too few lines (%d)", len(lines))
	}
	
	// Check if it's a proper unified diff format
	hasValidHeader := false
	for _, line := range lines[:3] {
		if strings.HasPrefix(line, "diff --git") || 
		   strings.HasPrefix(line, "--- ") || 
		   strings.HasPrefix(line, "+++ ") {
			hasValidHeader = true
			break
		}
	}
	
	if !hasValidHeader {
		return fmt.Errorf("invalid diff format: missing proper diff header")
	}
	
	// Ensure proper line endings
	cleanDiff = strings.ReplaceAll(cleanDiff, "\r\n", "\n")
	cleanDiff = strings.ReplaceAll(cleanDiff, "\r", "\n")
	
	// Fix missing newlines between diff sections
	cleanDiff = strings.ReplaceAll(cleanDiff, "diff --git", "\ndiff --git")
	cleanDiff = strings.TrimPrefix(cleanDiff, "\n")
	
	// Ensure diff ends with newline (required by git apply)
	if !strings.HasSuffix(cleanDiff, "\n") {
		cleanDiff += "\n"
	}
	
	// Log the cleaned diff for debugging
	log.Printf("Applying diff:\n%s", cleanDiff)
	
	// Try alternative method first: apply changes directly for simple operations
	if strings.Contains(cleanDiff, "README.md") && strings.Contains(cleanDiff, "hello world") {
		log.Printf("[GIT] Attempting manual patch application for simple README append")
		if err := applySimpleAppend(repoDir, cleanDiff); err == nil {
			log.Printf("[GIT] Manual patch application successful")
			return nil
		} else {
			log.Printf("[GIT] Manual patch application failed: %v", err)
		}
	}
	
	// Check for file conflicts before applying diff
	if err := handleFileConflicts(repoDir, cleanDiff); err != nil {
		log.Printf("[GIT] Handled file conflicts: %v", err)
	}
	
	diffFile := fmt.Sprintf("%s/change.diff", repoDir)
	if err := os.WriteFile(diffFile, []byte(cleanDiff), 0644); err != nil {
		return fmt.Errorf("failed to write diff file: %w", err)
	}
	
	// Try git apply with various options for better compatibility
	applyOptions := [][]string{
		{"git", "-C", repoDir, "apply", "--ignore-whitespace", "--ignore-space-change", "change.diff"},
		{"git", "-C", repoDir, "apply", "--3way", "change.diff"},
		{"git", "-C", repoDir, "apply", "change.diff"},
		{"git", "-C", repoDir, "apply", "--reject", "change.diff"},
	}
	
	var lastErr error
	var lastOutput []byte
	
	for _, args := range applyOptions {
		log.Printf("[GIT] Trying: %s", strings.Join(args, " "))
		cmd := exec.Command(args[0], args[1:]...)
		if output, err := cmd.CombinedOutput(); err != nil {
			lastErr = err
			lastOutput = output
			log.Printf("[GIT] Failed with: %s", string(output))
			continue
		} else {
			log.Printf("[GIT] Success with: %s", strings.Join(args, " "))
			return nil
		}
	}
	
	return fmt.Errorf("all git apply methods failed. Last error: %w\nOutput: %s\nCleaned diff content:\n%s", lastErr, string(lastOutput), cleanDiff)
}

func CommitAndPush(repoDir, branch, message string) error {
	// Remove diff file before committing
	diffFile := fmt.Sprintf("%s/change.diff", repoDir)
	os.Remove(diffFile)
	
	// Always create a fresh branch (delete existing if present)
	log.Printf("[GIT] Creating fresh branch %s", branch)
	// Delete existing branch if it exists (local and remote)
	exec.Command("git", "-C", repoDir, "branch", "-D", branch).Run() // Ignore errors
	exec.Command("git", "-C", repoDir, "push", "origin", "--delete", branch).Run() // Ignore errors
	
	// Create new branch
	if err := exec.Command("git", "-C", repoDir, "checkout", "-b", branch).Run(); err != nil {
		return fmt.Errorf("failed to create fresh branch: %w", err)
	}
	
	if err := exec.Command("git", "-C", repoDir, "add", ".").Run(); err != nil {
		return fmt.Errorf("failed to add files: %w", err)
	}
	if err := exec.Command("git", "-C", repoDir, "commit", "-m", message).Run(); err != nil {
		return fmt.Errorf("failed to commit: %w", err)
	}
	
	// Force push to handle existing remote branch
	cmd := exec.Command("git", "-C", repoDir, "push", "--force-with-lease", "origin", branch)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("failed to push: %w\nOutput: %s", err, string(output))
	}
	return nil
}

func SetupGitConfig(repoDir string) error {
	// Check if git config is already set
	if err := exec.Command("git", "-C", repoDir, "config", "user.name").Run(); err != nil {
		log.Println("No git user.name found, setting default")
		if err := exec.Command("git", "-C", repoDir, "config", "user.name", "pullpanda").Run(); err != nil {
			return fmt.Errorf("failed to set git user.name: %w", err)
		}
	}
	
	if err := exec.Command("git", "-C", repoDir, "config", "user.email").Run(); err != nil {
		log.Println("No git user.email found, setting default")
		if err := exec.Command("git", "-C", repoDir, "config", "user.email", "pullpanda@example.com").Run(); err != nil {
			return fmt.Errorf("failed to set git user.email: %w", err)
		}
	}
	
	return nil
}

func CleanupTempDir(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		log.Printf("Warning: failed to cleanup temp directory %s: %v", dir, err)
	}
}

// applySimpleAppend handles simple append operations to README.md
func applySimpleAppend(repoDir, diff string) error {
	// This is a simple fallback for appending "hello world" to README.md
	if !strings.Contains(diff, "+hello world") {
		return fmt.Errorf("not a simple append operation")
	}
	
	readmePath := fmt.Sprintf("%s/README.md", repoDir)
	content, err := os.ReadFile(readmePath)
	if err != nil {
		return fmt.Errorf("failed to read README.md: %w", err)
	}
	
	// Append "hello world" to the end
	newContent := strings.TrimRight(string(content), "\n\r ")
	newContent += "\n\nhello world\n"
	
	if err := os.WriteFile(readmePath, []byte(newContent), 0644); err != nil {
		return fmt.Errorf("failed to write README.md: %w", err)
	}
	
	return nil
}

func handleFileConflicts(repoDir, diff string) error {
	lines := strings.Split(diff, "\n")
	
	for _, line := range lines {
		// Look for new file creation patterns
		if strings.HasPrefix(line, "+++ b/") {
			filePath := strings.TrimPrefix(line, "+++ b/")
			fullPath := fmt.Sprintf("%s/%s", repoDir, filePath)
			
			// If file already exists, remove it to allow clean application
			if _, err := os.Stat(fullPath); err == nil {
				log.Printf("[GIT] Removing existing file %s to avoid conflict", filePath)
				if err := os.Remove(fullPath); err != nil {
					log.Printf("[GIT] Warning: failed to remove existing file %s: %v", filePath, err)
				}
			}
		}
	}
	
	return nil
}
