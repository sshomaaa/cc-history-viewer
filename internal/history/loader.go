package history

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// sessionsIndex represents the sessions-index.json structure
type sessionsIndex struct {
	Version      int            `json:"version"`
	Entries      []sessionEntry `json:"entries"`
	OriginalPath string         `json:"originalPath"`
}

type sessionEntry struct {
	SessionID    string `json:"sessionId"`
	FullPath     string `json:"fullPath"`
	FileMtime    int64  `json:"fileMtime"`
	FirstPrompt  string `json:"firstPrompt"`
	Summary      string `json:"summary"`
	MessageCount int    `json:"messageCount"`
	Created      string `json:"created"`
	Modified     string `json:"modified"`
	GitBranch    string `json:"gitBranch"`
	ProjectPath  string `json:"projectPath"`
}

// rawMessage represents a message line in the JSONL file
type rawMessage struct {
	Type      string `json:"type"`
	UUID      string `json:"uuid"`
	Timestamp string `json:"timestamp"`
	Message   *struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	} `json:"message"`
}

// GetClaudeDir returns the Claude config directory path.
// Priority: $CLAUDE_CONFIG_DIR > ~/.config/claude > ~/.claude
func GetClaudeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	for _, dir := range []string{
		os.Getenv("CLAUDE_CONFIG_DIR"),
		filepath.Join(home, ".config/claude"),
		filepath.Join(home, ".claude"),
	} {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(dir); err == nil {
			return dir, nil
		}
	}
	return "", fmt.Errorf("Claude config directory not found (tried $CLAUDE_CONFIG_DIR, ~/.config/claude, and ~/.claude)")
}

// LoadProjects loads all projects from the Claude projects directory
func LoadProjects() ([]Project, error) {
	claudeDir, err := GetClaudeDir()
	if err != nil {
		return nil, err
	}

	projectsDir := filepath.Join(claudeDir, "projects")
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, err
	}

	var projects []Project
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		projectDir := filepath.Join(projectsDir, entry.Name())
		indexPath := filepath.Join(projectDir, "sessions-index.json")

		indexData, err := os.ReadFile(indexPath)
		if err != nil {
			// Fallback: load from .jsonl files directly
			project, fallbackErr := loadProjectFromJSONL(projectDir, entry.Name())
			if fallbackErr == nil && len(project.Sessions) > 0 {
				projects = append(projects, *project)
			}
			continue
		}

		var index sessionsIndex
		if err := json.Unmarshal(indexData, &index); err != nil {
			continue
		}

		project := Project{
			Path:         projectDir,
			DirName:      entry.Name(),
			OriginalPath: index.OriginalPath,
		}

		for _, e := range index.Entries {
			created, _ := time.Parse(time.RFC3339, e.Created)
			modified, _ := time.Parse(time.RFC3339, e.Modified)

			session := Session{
				ID:           e.SessionID,
				ProjectPath:  e.ProjectPath,
				Summary:      e.Summary,
				FirstPrompt:  e.FirstPrompt,
				MessageCount: e.MessageCount,
				Created:      created,
				Modified:     modified,
				GitBranch:    e.GitBranch,
				FilePath:     e.FullPath,
			}

			// Load token usage from JSONL file
			if tokenInfo, err := scanTokenUsage(e.FullPath); err == nil {
				session.InputTokens = tokenInfo.InputTokens
				session.OutputTokens = tokenInfo.OutputTokens
				session.CacheCreationInputTokens = tokenInfo.CacheCreationInputTokens
				session.CacheReadInputTokens = tokenInfo.CacheReadInputTokens
			}

			project.Sessions = append(project.Sessions, session)
		}

		// Sort sessions by modified time (newest first)
		sort.Slice(project.Sessions, func(i, j int) bool {
			return project.Sessions[i].Modified.After(project.Sessions[j].Modified)
		})

		if len(project.Sessions) > 0 {
			projects = append(projects, project)
		}
	}

	// Sort projects by most recent session
	sort.Slice(projects, func(i, j int) bool {
		if len(projects[i].Sessions) == 0 {
			return false
		}
		if len(projects[j].Sessions) == 0 {
			return true
		}
		return projects[i].Sessions[0].Modified.After(projects[j].Sessions[0].Modified)
	})

	return projects, nil
}

// loadProjectFromJSONL loads project info by scanning .jsonl files directly
// This is used as a fallback when sessions-index.json doesn't exist
func loadProjectFromJSONL(projectDir, dirName string) (*Project, error) {
	files, err := os.ReadDir(projectDir)
	if err != nil {
		return nil, err
	}

	project := &Project{
		Path:    projectDir,
		DirName: dirName,
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".jsonl") {
			continue
		}

		filePath := filepath.Join(projectDir, file.Name())
		session, err := scanSessionFromJSONL(filePath)
		if err != nil {
			continue
		}

		// Set original path from the first session's cwd
		if project.OriginalPath == "" && session.ProjectPath != "" {
			project.OriginalPath = session.ProjectPath
		}

		project.Sessions = append(project.Sessions, *session)
	}

	// Sort sessions by modified time (newest first)
	sort.Slice(project.Sessions, func(i, j int) bool {
		return project.Sessions[i].Modified.After(project.Sessions[j].Modified)
	})

	return project, nil
}

// scanSessionFromJSONL extracts session info from a .jsonl file
func scanSessionFromJSONL(filePath string) (*Session, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	// Get file info for modified time fallback
	fileInfo, err := file.Stat()
	if err != nil {
		return nil, err
	}

	// Extract session ID from filename
	baseName := filepath.Base(filePath)
	sessionID := strings.TrimSuffix(baseName, ".jsonl")

	session := &Session{
		ID:       sessionID,
		FilePath: filePath,
		Modified: fileInfo.ModTime(),
	}

	scanner := bufio.NewScanner(file)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	var messageCount int
	var firstTimestamp, lastTimestamp time.Time
	var firstUserMessage string
	var inputTokens, outputTokens, cacheCreationTokens, cacheReadTokens int64

	for scanner.Scan() {
		var entry map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}

		entryType, _ := entry["type"].(string)

		// Skip non-message entries
		if entryType != "user" && entryType != "assistant" {
			continue
		}

		messageCount++

		// Extract token usage from assistant messages
		if entryType == "assistant" {
			if msg, ok := entry["message"].(map[string]any); ok {
				if usage, ok := msg["usage"].(map[string]any); ok {
					if v, ok := usage["input_tokens"].(float64); ok {
						inputTokens += int64(v)
					}
					if v, ok := usage["output_tokens"].(float64); ok {
						outputTokens += int64(v)
					}
					if v, ok := usage["cache_creation_input_tokens"].(float64); ok {
						cacheCreationTokens += int64(v)
					}
					if v, ok := usage["cache_read_input_tokens"].(float64); ok {
						cacheReadTokens += int64(v)
					}
				}
			}
		}

		// Parse timestamp
		if ts, ok := entry["timestamp"].(string); ok {
			if t, err := time.Parse(time.RFC3339, ts); err == nil {
				if firstTimestamp.IsZero() {
					firstTimestamp = t
				}
				lastTimestamp = t
			}
		}

		// Get project path from cwd (first occurrence)
		if session.ProjectPath == "" {
			if cwd, ok := entry["cwd"].(string); ok {
				session.ProjectPath = cwd
			}
		}

		// Get git branch (first occurrence)
		if session.GitBranch == "" {
			if branch, ok := entry["gitBranch"].(string); ok {
				session.GitBranch = branch
			}
		}

		// Get first user message for summary
		if entryType == "user" && firstUserMessage == "" {
			if msg, ok := entry["message"].(map[string]any); ok {
				if content, ok := msg["content"].(string); ok {
					firstUserMessage = content
				}
			}
		}
	}

	if messageCount == 0 {
		return nil, os.ErrNotExist
	}

	session.MessageCount = messageCount
	session.FirstPrompt = firstUserMessage
	session.Summary = firstUserMessage
	session.InputTokens = inputTokens
	session.OutputTokens = outputTokens
	session.CacheCreationInputTokens = cacheCreationTokens
	session.CacheReadInputTokens = cacheReadTokens

	if !firstTimestamp.IsZero() {
		session.Created = firstTimestamp
	}
	if !lastTimestamp.IsZero() {
		session.Modified = lastTimestamp
	}

	return session, nil
}

// scanTokenUsage extracts only token usage from a JSONL file (lightweight scan)
func scanTokenUsage(filePath string) (*Session, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var inputTokens, outputTokens, cacheCreationTokens, cacheReadTokens int64

	scanner := bufio.NewScanner(file)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	for scanner.Scan() {
		var entry map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}

		entryType, _ := entry["type"].(string)
		if entryType != "assistant" {
			continue
		}

		if msg, ok := entry["message"].(map[string]any); ok {
			if usage, ok := msg["usage"].(map[string]any); ok {
				if v, ok := usage["input_tokens"].(float64); ok {
					inputTokens += int64(v)
				}
				if v, ok := usage["output_tokens"].(float64); ok {
					outputTokens += int64(v)
				}
				if v, ok := usage["cache_creation_input_tokens"].(float64); ok {
					cacheCreationTokens += int64(v)
				}
				if v, ok := usage["cache_read_input_tokens"].(float64); ok {
					cacheReadTokens += int64(v)
				}
			}
		}
	}

	return &Session{
		InputTokens:              inputTokens,
		OutputTokens:             outputTokens,
		CacheCreationInputTokens: cacheCreationTokens,
		CacheReadInputTokens:     cacheReadTokens,
	}, nil
}

// LoadSession loads a single session's messages
func LoadSession(sessionID string) (*SessionDetail, error) {
	projects, err := LoadProjects()
	if err != nil {
		return nil, err
	}

	// Find the session
	var targetSession *Session
	for _, p := range projects {
		for i := range p.Sessions {
			if p.Sessions[i].ID == sessionID {
				targetSession = &p.Sessions[i]
				break
			}
		}
		if targetSession != nil {
			break
		}
	}

	if targetSession == nil {
		return nil, os.ErrNotExist
	}

	// Load messages from JSONL file
	file, err := os.Open(targetSession.FilePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var messages []Message
	scanner := bufio.NewScanner(file)
	// Increase buffer size for large lines
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	for scanner.Scan() {
		var raw rawMessage
		if err := json.Unmarshal(scanner.Bytes(), &raw); err != nil {
			continue
		}

		if raw.Type != "user" && raw.Type != "assistant" {
			continue
		}

		if raw.Message == nil {
			continue
		}

		content, msgType := extractMessage(raw.Message.Content, raw.Type)
		if content == "" {
			continue
		}

		timestamp, _ := time.Parse(time.RFC3339, raw.Timestamp)

		msg := Message{
			Type:      msgType,
			Content:   content,
			Timestamp: timestamp,
			UUID:      raw.UUID,
		}
		messages = append(messages, msg)
	}

	return &SessionDetail{
		Session:  *targetSession,
		Messages: messages,
	}, nil
}

// extractMessage extracts text content and determines message type
func extractMessage(content any, originalType string) (string, string) {
	switch v := content.(type) {
	case string:
		return v, originalType
	case []any:
		var textParts []string
		var toolResults []string
		hasText := false

		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if m["type"] == "text" {
					if text, ok := m["text"].(string); ok {
						textParts = append(textParts, text)
						hasText = true
					}
				}
				if m["type"] == "tool_result" {
					if text, ok := m["content"].(string); ok {
						toolResults = append(toolResults, text)
					}
				}
			}
		}

		// If only tool results, return as tool_result type
		if !hasText && len(toolResults) > 0 {
			return strings.Join(toolResults, "\n---\n"), "tool_result"
		}

		// If has text content, return as original type (user)
		if hasText {
			return strings.Join(textParts, "\n"), originalType
		}

		// If has tool results alongside text, combine them
		if len(toolResults) > 0 {
			all := append(textParts, toolResults...)
			return strings.Join(all, "\n"), originalType
		}
	}
	return "", originalType
}
