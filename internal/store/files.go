package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ReadOptional returns the file's text, or "" if it cannot be read.
func ReadOptional(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// ReadJSONArray decodes a JSON array file; missing or malformed yields nil.
func ReadJSONArray[T any](projectPath, rel string) []T {
	raw, err := os.ReadFile(filepath.Join(projectPath, filepath.FromSlash(rel)))
	if err != nil {
		return nil
	}
	var out []T
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

// ErrNoFile signals a file that is absent (used by callers that treat absence as data).
var ErrNoFile = errors.New("file missing")

// ChapterPath returns the project-relative path of a chapter's markdown.
func ChapterPath(n int) string { return filepath.Join("chapters", ChapterFileName(n)) }

// MemoryPath returns the project-relative path of a chapter's memory card.
func MemoryPath(n int) string { return filepath.Join("memory", MemoryFileName(n)) }

// ReadChapter returns the chapter text or "".
func ReadChapter(projectPath string, n int) string {
	return ReadOptional(filepath.Join(projectPath, ChapterPath(n)))
}

// ReadMemory returns the memory card JSON text or "".
func ReadMemory(projectPath string, n int) string {
	return ReadOptional(filepath.Join(projectPath, MemoryPath(n)))
}

// Errorf is a small helper so callers outside store can wrap store errors consistently.
func Errorf(format string, a ...any) error { return fmt.Errorf(format, a...) }
