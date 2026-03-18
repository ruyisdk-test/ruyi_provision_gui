package provision

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/go-git/go-git/v5"
)

// ProgressWriter is an io.Writer that sends progress updates to a channel
type ProgressWriter struct {
	statusChan chan<- string
	prefix     string
	buffer     bytes.Buffer
}

func (pw *ProgressWriter) Write(p []byte) (n int, err error) {
	n = len(p)
	pw.buffer.Write(p)

	// Process complete lines
	for {
		line, err := pw.buffer.ReadString('\n')
		if err != nil {
			if err != io.EOF {
				// Partial line, keep in buffer
				return n, nil
			}
		}
		if line == "" {
			return n, nil
		}

		// Clean up the line
		line = strings.TrimSpace(line)
		if line != "" {
			// Skip "remote:" prefix if present
			if strings.HasPrefix(line, "remote: ") {
				line = strings.TrimPrefix(line, "remote: ")
			}
			// Send progress update
			select {
			case pw.statusChan <- pw.prefix + line:
			default:
				// Channel full, skip
			}
		}

		if err == io.EOF {
			return n, nil
		}
	}
}

// EnsureRepo clones the repository if repoDir does not exist.
func EnsureRepo(repoDir, repoURL, branch string) (*git.Repository, error) {
	err := EnsureRepoWithProgress(repoDir, repoURL, branch, nil)
	if err != nil {
		return nil, err
	}
	return git.PlainOpen(repoDir)
}

// EnsureRepoWithProgress clones the repository with progress updates.
// If the primary URL fails, it will try alternative mirrors.
func EnsureRepoWithProgress(repoDir, repoURL, branch string, statusChan chan<- string) error {
	info, err := os.Stat(repoDir)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("repo path is not a directory: %s", repoDir)
		}
		// Check if it's a valid git repo
		_, err := git.PlainOpen(repoDir)
		if err == nil {
			if statusChan != nil {
				statusChan <- "Repository already exists"
			}
			return nil
		}
		// Directory exists but not a valid repo - remove and re-clone
		if statusChan != nil {
			statusChan <- "Removing invalid directory..."
		}
		os.RemoveAll(repoDir)
	}
	if !os.IsNotExist(err) && err != nil {
		// Some other error - try to remove and recreate
		os.RemoveAll(repoDir)
	}

	// Try multiple mirrors if clone fails
	mirrors := []string{repoURL}
	// Add Gitee mirror if using GitHub
	if strings.Contains(repoURL, "github.com") {
		mirrors = append([]string{"https://gitee.com/mirrors/packages-index"}, mirrors...)
	}

	var lastErr error
	for i, mirrorURL := range mirrors {
		if i > 0 {
			if statusChan != nil {
				statusChan <- fmt.Sprintf("Trying mirror %d/%d: %s", i+1, len(mirrors), mirrorURL)
			}
		}

		lastErr = tryClone(repoDir, mirrorURL, branch, statusChan)
		if lastErr == nil {
			// Success!
			if statusChan != nil {
				statusChan <- fmt.Sprintf("Successfully cloned from %s", mirrorURL)
			}
			return nil
		}

		// Clean up failed attempt
		os.RemoveAll(repoDir)

		if statusChan != nil {
			statusChan <- fmt.Sprintf("Failed to clone from %s: %v", mirrorURL, lastErr)
		}
	}

	return fmt.Errorf("all mirrors failed, last error: %w", lastErr)
}

func tryClone(repoDir, repoURL, branch string, statusChan chan<- string) error {
	if repoURL == "" {
		return fmt.Errorf("repo URL is empty")
	}

	// Create parent directory
	parentDir := filepath.Dir(repoDir)
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		return fmt.Errorf("create parent dir: %w", err)
	}

	if statusChan != nil {
		statusChan <- "Starting clone..."
	}

	// Use system git for better compatibility and progress reporting
	var cmd *exec.Cmd
	gitCmd := "git"
	if runtime.GOOS == "windows" {
		gitCmd = "git.exe"
	}

	// Add more retry options for better reliability
	args := []string{
		"clone",
		"-b", branch,
		"--single-branch",
		"--progress",
		"--depth", "1", // Shallow clone for faster download
		repoURL,
		repoDir,
	}

	cmd = exec.Command(gitCmd, args...)

	if statusChan != nil {
		cmd.Stdout = &ProgressWriter{statusChan: statusChan, prefix: ""}
		cmd.Stderr = &ProgressWriter{statusChan: statusChan, prefix: ""}
		statusChan <- fmt.Sprintf("Cloning from %s (branch: %s)...", repoURL, branch)
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("clone failed: %w", err)
	}

	// Verify the clone worked
	_, err := git.PlainOpen(repoDir)
	if err != nil {
		return fmt.Errorf("clone verification failed: %w", err)
	}

	return nil
}
