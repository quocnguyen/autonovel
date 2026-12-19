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
