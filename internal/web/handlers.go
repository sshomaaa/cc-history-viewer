package web

import (
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/sshomaaa/cc-history-viewer/internal/history"
)

type messageView struct {
	Type            string
	Content         string
	RenderedContent template.HTML
	LineCount       int
	Timestamp       time.Time
	UUID            string
}

type sessionView struct {
	Session  history.Session
	Messages []messageView
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	projects, err := history.LoadProjects()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Calculate summary
	var totalSessions, totalMessages int
	var totalInputTokens, totalOutputTokens, totalCacheRead, totalCacheCreation int64
	for _, p := range projects {
		totalSessions += len(p.Sessions)
		for _, s := range p.Sessions {
			totalMessages += s.MessageCount
			totalInputTokens += s.InputTokens
			totalOutputTokens += s.OutputTokens
			totalCacheRead += s.CacheReadInputTokens
			totalCacheCreation += s.CacheCreationInputTokens
		}
	}

	data := struct {
		Projects []history.Project
		Summary  struct {
			TotalSessions      int
			TotalMessages      int
			TotalInputTokens   int64
			TotalOutputTokens  int64
			TotalCacheRead     int64
			TotalCacheCreation int64
		}
	}{
		Projects: projects,
		Summary: struct {
			TotalSessions      int
			TotalMessages      int
			TotalInputTokens   int64
			TotalOutputTokens  int64
			TotalCacheRead     int64
			TotalCacheCreation int64
		}{
			TotalSessions:      totalSessions,
			TotalMessages:      totalMessages,
			TotalInputTokens:   totalInputTokens,
			TotalOutputTokens:  totalOutputTokens,
			TotalCacheRead:     totalCacheRead,
			TotalCacheCreation: totalCacheCreation,
		},
	}

	if err := templates.ExecuteTemplate(w, "index.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func handleSession(w http.ResponseWriter, r *http.Request) {
	sessionID := strings.TrimPrefix(r.URL.Path, "/session/")
	if sessionID == "" {
		http.NotFound(w, r)
		return
	}

	detail, err := history.LoadSession(sessionID)
	if err != nil {
		http.Error(w, "Session not found", http.StatusNotFound)
		return
	}

	msgs := make([]messageView, len(detail.Messages))
	for i, msg := range detail.Messages {
		mv := messageView{
			Type:      msg.Type,
			Content:   msg.Content,
			Timestamp: msg.Timestamp,
			UUID:      msg.UUID,
			LineCount: strings.Count(msg.Content, "\n") + 1,
		}
		if msg.Type == "assistant" {
			mv.RenderedContent = template.HTML(renderMarkdown(msg.Content))
		}
		msgs[i] = mv
	}

	data := sessionView{
		Session:  detail.Session,
		Messages: msgs,
	}

	if err := templates.ExecuteTemplate(w, "session.html", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
