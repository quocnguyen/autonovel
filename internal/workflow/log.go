package workflow

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// appendLine appends one JSON object per line, creating the directory if needed.
// Failures are ignored: logging must never break the workflow.
func appendLine(path string, v any) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(data, '\n'))
}

// AppendEvent writes one audit event to the project's event log.
func AppendEvent(projectPath string, ev map[string]any) {
	logEvent(projectPath, ev)
}

// EventQuery filters the event log. Zero values mean "no filter".
type EventQuery struct {
	Limit int
	Type  string
	RunID string
}

// QueryEvents returns the most recent matching events (newest last).
func QueryEvents(projectPath string, q EventQuery) []map[string]any {
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 500)
	events, _ := ReadAgentEvents(projectPath, 1<<30, q.Type)
	if q.RunID != "" {
		var filtered []map[string]any
		for _, ev := range events {
			if id, _ := ev["runId"].(string); id == q.RunID {
				filtered = append(filtered, ev)
			}
		}
		events = filtered
	}
	if len(events) > limit {
		events = events[len(events)-limit:]
	}
	return events
}
