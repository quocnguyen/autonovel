package workflow

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/store"
)

// ProjectSummary is one row of the project list.
type ProjectSummary struct {
	ProjectID            string              `json:"projectId"`
	ProjectPath          string              `json:"projectPath"`
	Title                string              `json:"title,omitempty"`
	Genre                string              `json:"genre,omitempty"`
	Language             string              `json:"language"`
	CurrentStep          domain.WorkflowStep `json:"currentStep"`
	CurrentChapter       int                 `json:"currentChapter"`
	TargetChapters       int                 `json:"targetChapters"`
	PlannedTotalChapters int                 `json:"plannedTotalChapters"`
	CompletedSteps       int                 `json:"completedSteps"`
	ChaptersWritten      int                 `json:"chaptersWritten"`
	UpdatedAt            string              `json:"updatedAt"`
	CreatedAt            string              `json:"createdAt"`
}

var chapterKey = regexp.MustCompile(`^chapter-\d+$`)

func summarize(projectPath string) (ProjectSummary, bool) {
	s, err := store.LoadState(projectPath)
	if err != nil {
		return ProjectSummary{}, false
	}
	sum := ProjectSummary{
		ProjectID:            s.ProjectID,
		ProjectPath:          projectPath,
		Language:             s.Language,
		CurrentStep:          s.CurrentStep,
		CurrentChapter:       s.CurrentChapter,
		TargetChapters:       s.TargetChapters,
		PlannedTotalChapters: s.PlannedTotalChapters,
		CompletedSteps:       len(s.CompletedSteps),
		UpdatedAt:            s.UpdatedAt,
		CreatedAt:            s.CreatedAt,
	}
	if sum.PlannedTotalChapters == 0 {
		sum.PlannedTotalChapters = s.TargetChapters
	}
	if meta, err := store.LoadNovelMetadata(projectPath); err == nil {
		sum.Title, sum.Genre = meta.Title, meta.Genre
	}
	for k := range s.Files {
		if chapterKey.MatchString(k) {
			sum.ChaptersWritten++
		}
	}
	return sum, true
}

// ListProjects summarises every project under workspace/outputDir, newest first.
func ListProjects(workspaceRoot, outputDir string) []ProjectSummary {
	if outputDir == "" {
		outputDir = "novels"
	}
	entries, err := os.ReadDir(filepath.Join(workspaceRoot, outputDir))
	if err != nil {
		return nil
	}
	var out []ProjectSummary
	for _, e := range entries {
		if sum, ok := summarize(filepath.Join(workspaceRoot, outputDir, e.Name())); ok {
			out = append(out, sum)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out
}

// ProjectStatus is the detailed view of one project.
type ProjectStatus struct {
	ProjectSummary
	PendingAction  *domain.PendingAction `json:"pendingAction,omitempty"`
	Files          map[string]string     `json:"files"`
	OpenThreads    []string              `json:"openThreads"`
	LatestReview   *LatestReview         `json:"latestReview,omitempty"`
	RevisionCounts map[int]int           `json:"revisionCounts"`
	ForceAdvanced  []int                 `json:"forceAdvanced"`
	Done           bool                  `json:"done"`
}

// LatestReview points at the most recently written review file.
type LatestReview struct {
	Type          string `json:"type"`
	Path          string `json:"path"`
	Status        string `json:"status,omitempty"`
	ChapterNumber int    `json:"chapterNumber,omitempty"`
	IssueCount    *int   `json:"issueCount,omitempty"`
}

// GetProjectStatus gathers the status view for a project.
func GetProjectStatus(projectPath string) (ProjectStatus, error) {
	sum, ok := summarize(projectPath)
	if !ok {
		return ProjectStatus{}, fmt.Errorf("not an autonovel project: %s", projectPath)
	}
	s, err := store.LoadState(projectPath)
	if err != nil {
		return ProjectStatus{}, err
	}
	return ProjectStatus{
		ProjectSummary: sum,
		PendingAction:  s.PendingAction,
		Files:          s.Files,
		OpenThreads:    collectOpenThreads(projectPath, s.Files),
		LatestReview:   latestReview(projectPath, s.Files),
		RevisionCounts: s.RevisionCounts,
		ForceAdvanced:  s.ForceAdvanced,
		Done:           s.CurrentStep == domain.StepComplete,
	}, nil
}

func collectOpenThreads(projectPath string, files map[string]string) []string {
	var out []string
	seen := map[string]bool{}
	var keys []string
	for k := range files {
		if strings.HasPrefix(k, "memory-") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		raw, err := os.ReadFile(filepath.Join(projectPath, files[k]))
		if err != nil {
			continue
		}
		var parsed struct {
			OpenThreads []string `json:"openThreads"`
		}
		if json.Unmarshal(raw, &parsed) != nil {
			continue
		}
		for _, t := range parsed.OpenThreads {
			if t != "" && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

func latestReview(projectPath string, files map[string]string) *LatestReview {
	type cand struct {
		typ, rel string
	}
	var cands []cand
	var keys []string
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch {
		case strings.HasPrefix(k, "review-chapter-"):
			cands = append(cands, cand{"chapter", files[k]})
		case strings.HasPrefix(k, "review-cross-"):
			cands = append(cands, cand{"cross", files[k]})
		}
	}
	if rel, ok := files["continuityReview"]; ok {
		cands = append(cands, cand{"continuity", rel})
	}
	var best *cand
	var bestMod int64
	for i := range cands {
		info, err := os.Stat(filepath.Join(projectPath, cands[i].rel))
		if err != nil {
			continue
		}
		if m := info.ModTime().UnixNano(); best == nil || m > bestMod {
			best, bestMod = &cands[i], m
		}
	}
	if best == nil {
		return nil
	}
	out := &LatestReview{Type: best.typ, Path: best.rel}
	raw, err := os.ReadFile(filepath.Join(projectPath, best.rel))
	if err != nil {
		return out
	}
	var parsed struct {
		Status        string            `json:"status"`
		ChapterNumber int               `json:"chapterNumber"`
		Issues        []json.RawMessage `json:"issues"`
	}
	if json.Unmarshal(raw, &parsed) == nil {
		out.Status = parsed.Status
		out.ChapterNumber = parsed.ChapterNumber
		n := len(parsed.Issues)
		out.IssueCount = &n
	}
	return out
}

// ---- agent events ----------------------------------------------------------

// ReadAgentEvents returns the last `limit` events (default 50, max 500),
// optionally filtered by type.
func ReadAgentEvents(projectPath string, limit int, typ string) ([]map[string]any, error) {
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 500)
	f, err := os.Open(filepath.Join(projectPath, ".agent-logs", "events.jsonl"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var events []map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var ev map[string]any
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		if typ != "" {
			if t, _ := ev["type"].(string); t != typ {
				continue
			}
		}
		events = append(events, ev)
	}
	if len(events) > limit {
		events = events[len(events)-limit:]
	}
	return events, sc.Err()
}

// ---- path safety -----------------------------------------------------------

// PathPolicy is the input to CheckPathSafety.
type PathPolicy struct {
	Workspace string
	Strict    bool
	Home      string
}

var blockedPosix = []string{
	"/etc", "/usr", "/bin", "/sbin", "/boot", "/dev", "/proc", "/sys", "/root",
	"/System", "/Library", "/Applications", "/private/etc", "/private/sbin", "/private/usr",
}

func within(child, parent string) bool {
	if child == parent {
		return true
	}
	return strings.HasPrefix(child, strings.TrimSuffix(parent, "/")+"/")
}

// CheckPathSafety rejects system directories always, and paths outside the
// workspace when strict mode is on. Errors carry the user-facing reason.
func CheckPathSafety(requested string, p PathPolicy) error {
	abs, err := filepath.Abs(requested)
	if err != nil {
		return err
	}
	insideHome := p.Home != "" && within(abs, p.Home)
	if !insideHome {
		for _, sp := range blockedPosix {
			if within(abs, sp) {
				return fmt.Errorf("refusing to write to a system directory: %s (matched %s)", abs, sp)
			}
		}
	}
	if p.Strict {
		if p.Workspace == "" {
			return errors.New("strict workspace mode requires AUTONOVEL_WORKSPACE to be set")
		}
		root, _ := filepath.Abs(p.Workspace)
		if !within(abs, root) {
			return fmt.Errorf("strict mode: %s is outside the workspace (%s)", abs, root)
		}
	}
	return nil
}
