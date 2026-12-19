package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/quocnguyen/autonovel/internal/domain"
)

// NewID returns a random 128-bit identifier formatted as a UUID v4.
func NewID() string {
	b := make([]byte, 16)
	if _, err := randRead(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// LengthPreset chooses the planned whole-book chapter count.
type LengthPreset = domain.NovelLengthPreset

var lengthTotals = map[LengthPreset]int{
	domain.LengthShort:  12,
	domain.LengthMedium: 100,
	domain.LengthLong:   1_000_000,
}

// PlannedTotalForLengthPreset returns the default whole-book chapter count.
func PlannedTotalForLengthPreset(p LengthPreset) int { return lengthTotals[p] }

// LengthPresetLabel is the human label used in prompts and status output.
func LengthPresetLabel(p LengthPreset) string {
	switch p {
	case domain.LengthShort:
		return "short (~12 chapters)"
	case domain.LengthMedium:
		return "medium (~100 chapters)"
	default:
		return "long / open-ended"
	}
}

// CreateProjectInput mirrors CreateProjectInput in projectStore.ts.
type CreateProjectInput struct {
	WorkspaceRoot        string
	Prompt               string
	Language             string
	OutputDir            string
	TargetChapters       int
	LengthPreset         LengthPreset
	PlannedTotalChapters int
	ChaptersPerRun       int
}

var projectDirs = []string{
	"architecture",
	"chapters",
	"chapters/.versions",
	"story-bible-versions",
	"memory",
	"reviews",
	"reviews/chapter",
	"reviews/cross",
	".agent-recovery",
	".agent-logs",
}

// EnsureProjectDirectories creates the standard project layout.
func EnsureProjectDirectories(projectPath string) error {
	if err := os.MkdirAll(projectPath, 0o755); err != nil {
		return err
	}
	for _, d := range projectDirs {
		if err := os.MkdirAll(filepath.Join(projectPath, filepath.FromSlash(d)), 0o755); err != nil {
			return err
		}
	}
	return nil
}

func assertInsideWorkspace(root, target string) error {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("refusing to write outside workspace: %s", target)
	}
	return nil
}

// CreateProject creates a new project directory and its initial state file.
func CreateProject(in CreateProjectInput) (domain.AgentState, error) {
	root, err := filepath.Abs(in.WorkspaceRoot)
	if err != nil {
		return domain.AgentState{}, err
	}
	baseDir := in.OutputDir
	if baseDir == "" {
		baseDir = "novels"
	}
	targetChapters := in.TargetChapters
	if targetChapters == 0 {
		targetChapters = 5
	}
	targetChapters = max(1, targetChapters)
	preset := in.LengthPreset
	if preset == "" {
		preset = domain.LengthMedium
	}
	planned := in.PlannedTotalChapters
	if planned == 0 {
		planned = PlannedTotalForLengthPreset(preset)
	}
	planned = max(targetChapters, planned)
	perRun := in.ChaptersPerRun
	if perRun == 0 {
		perRun = 1
	}
	prefix := in.Prompt
	if len(prefix) > 48 {
		prefix = prefix[:48]
	}
	slug := fmt.Sprintf("%s-%s", MakeProjectSlug(prefix), randHex(3))
	projectPath := filepath.Join(root, baseDir, slug)
	if err := assertInsideWorkspace(root, projectPath); err != nil {
		return domain.AgentState{}, err
	}
	if err := EnsureProjectDirectories(projectPath); err != nil {
		return domain.AgentState{}, err
	}
	lang := in.Language
	if lang == "" {
		lang = "en-US"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	runStart := 1
	perRunPtr := perRun
	state := domain.AgentState{
		ProjectID:            NewID(),
		ProjectPath:          projectPath,
		InitialPrompt:        in.Prompt,
		Language:             lang,
		TargetChapters:       targetChapters,
		LengthPreset:         preset,
		PlannedTotalChapters: planned,
		ChaptersPerRun:       &perRunPtr,
		RunStartChapter:      &runStart,
		CurrentStep:          domain.StepNovelMetadata,
		CurrentChapter:       1,
		CompletedSteps:       []domain.WorkflowStep{},
		Files:                map[string]string{},
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	if err := SaveState(state); err != nil {
		return domain.AgentState{}, err
	}
	return state, nil
}

// LoadState reads agent-state.json.
func LoadState(projectPath string) (domain.AgentState, error) {
	var s domain.AgentState
	raw, err := os.ReadFile(filepath.Join(projectPath, "agent-state.json"))
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("parse agent-state.json: %w", err)
	}
	if s.Files == nil {
		s.Files = map[string]string{}
	}
	if s.CompletedSteps == nil {
		s.CompletedSteps = []domain.WorkflowStep{}
	}
	return s, nil
}

// SaveState writes agent-state.json, stamping updatedAt.
func SaveState(s domain.AgentState) error {
	s.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return WriteJSON(filepath.Join(s.ProjectPath, "agent-state.json"), s)
}

// WriteJSON writes an indented JSON file atomically (temp file + rename).
func WriteJSON(fullPath string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(fullPath, append(data, '\n'))
}

func writeAtomic(fullPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return err
	}
	tmp := fullPath + ".tmp-" + randHex(4)
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, fullPath)
}

// SaveJSONFile writes a JSON value under the project and returns its full path.
func SaveJSONFile(projectPath, rel string, v any) (string, error) {
	full := filepath.Join(projectPath, filepath.FromSlash(rel))
	return full, WriteJSON(full, v)
}

// SaveMarkdownFile writes text under the project, ensuring a trailing newline.
func SaveMarkdownFile(projectPath, rel, content string) (string, error) {
	full := filepath.Join(projectPath, filepath.FromSlash(rel))
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return full, writeAtomic(full, []byte(content))
}

// SaveRecoveryFile keeps a rejected submission so the host can retry without losing it.
func SaveRecoveryFile(projectPath, step, content string) (string, error) {
	safe := strings.ToLower(regexp.MustCompile(`[^a-zA-Z0-9_-]+`).ReplaceAllString(step, "-"))
	rel := fmt.Sprintf(".agent-recovery/failed-%s-%d.txt", safe, time.Now().UnixMilli())
	return SaveMarkdownFile(projectPath, rel, content)
}

// ArchiveFile copies the current content of rel into versionRel if rel exists.
// It returns "" when there is nothing to archive.
func ArchiveFile(projectPath, rel, versionRel string) (string, error) {
	data, err := os.ReadFile(filepath.Join(projectPath, filepath.FromSlash(rel)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	return SaveMarkdownFile(projectPath, versionRel, string(data))
}

// RenameProjectForTitle renames the project directory after its novel title,
// keeping the 6-hex suffix, and returns the (possibly unchanged) new path.
func RenameProjectForTitle(projectPath, title string) (string, error) {
	parent := filepath.Dir(projectPath)
	current := filepath.Base(projectPath)
	suffixRe := regexp.MustCompile(`-([a-fA-F0-9]{6})$`)
	slug := MakeProjectSlug(title)
	next := slug
	if m := suffixRe.FindStringSubmatch(current); m != nil {
		next = slug + "-" + m[1]
	}
	if next == current {
		return projectPath, nil
	}
	candidate := filepath.Join(parent, next)
	for i := 2; ; i++ {
		if candidate == projectPath {
			return projectPath, nil
		}
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			break
		}
		if i >= 100 {
			return "", fmt.Errorf("unable to find available project directory for %s", next)
		}
		candidate = filepath.Join(parent, fmt.Sprintf("%s-%d", next, i))
	}
	if err := os.Rename(projectPath, candidate); err != nil {
		return "", err
	}
	return candidate, nil
}
