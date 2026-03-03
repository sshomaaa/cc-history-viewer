package history

import "time"

// Project represents a Claude Code project
type Project struct {
	Path         string
	DirName      string
	OriginalPath string
	Sessions     []Session
}

// Session represents a conversation session
type Session struct {
	ID           string
	ProjectPath  string
	Summary      string
	FirstPrompt  string
	MessageCount int
	Created      time.Time
	Modified     time.Time
	GitBranch    string
	FilePath     string
	// Token usage
	InputTokens              int64
	OutputTokens             int64
	CacheCreationInputTokens int64
	CacheReadInputTokens     int64
}

// Message represents a single message in a session
type Message struct {
	Type      string // "user", "assistant", or "tool_result"
	Content   string
	Timestamp time.Time
	UUID      string
}

// SessionDetail contains session info with messages
type SessionDetail struct {
	Session  Session
	Messages []Message
}
