package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/retrieval"
	"github.com/quocnguyen/autonovel/internal/store"
	"github.com/quocnguyen/autonovel/internal/workflow"
)

// Config carries the workspace policy the server enforces.
type Config struct {
	Workspace string
	Strict    bool
	Home      string
}

type server struct {
	cfg Config
}

func (s *server) checked(projectPath string) (string, error) {
	if projectPath == "" {
		return "", errors.New("projectPath is required")
	}
	if err := workflow.CheckPathSafety(projectPath, workflow.PathPolicy{Workspace: s.cfg.Workspace, Strict: s.cfg.Strict, Home: s.cfg.Home}); err != nil {
		return "", err
	}
	return filepath.Abs(projectPath)
}

// logPath returns the project path to audit under, if it is allowed.
func (s *server) logPath(projectPath string) string {
	if projectPath == "" {
		return ""
	}
	p, err := s.checked(projectPath)
	if err != nil {
		return ""
	}
	return p
}

// resolveProjectFile maps a path under the project; anything escaping is refused.
func resolveProjectFile(projectPath, p string) (string, error) {
	target := p
	if !filepath.IsAbs(p) {
		target = filepath.Join(projectPath, p)
	}
	target, _ = filepath.Abs(target)
	rel, err := filepath.Rel(projectPath, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("refusing to read content outside project: %s", target)
	}
	return target, nil
}

func contentFrom(projectPath, content, contentPath string) (string, error) {
	if content != "" && contentPath != "" {
		return "", errors.New("provide either content or contentPath, not both")
	}
	if content != "" {
		return content, nil
	}
	if contentPath != "" {
		full, err := resolveProjectFile(projectPath, contentPath)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(full)
		return string(data), err
	}
	return "", errors.New("either content or contentPath is required")
}

var validSteps = map[string]bool{
	"novel_metadata": true, "story_bible": true, "style_guide": true, "architecture": true,
	"architecture_extension": true, "chapter": true, "memory_card": true, "continuity_review": true,
	"chapter_review": true, "chapter_revision": true, "cross_chapter_review": true, "complete": true,
}

var validStatuses = map[string]bool{"planted": true, "building": true, "paid": true, "dropped": true}

func rangeOf(start, end int) *domain.Range {
	if start > 0 && end > 0 {
		return &domain.Range{Start: start, End: end}
	}
	return nil
}

// ---- input types -----------------------------------------------------------

type startInput struct {
	Prompt               string `json:"prompt" jsonschema:"User idea / premise / genre, in any language."`
	Language             string `json:"language,omitempty" jsonschema:"Only en-US is supported."`
	OutputDir            string `json:"outputDir,omitempty" jsonschema:"Directory under the workspace. Default novels."`
	LengthPreset         string `json:"lengthPreset,omitempty" jsonschema:"short | medium | long. Default medium."`
	TargetChapters       int    `json:"targetChapters,omitempty" jsonschema:"Chapters in the first architecture batch. Default 5."`
	PlannedTotalChapters int    `json:"plannedTotalChapters,omitempty" jsonschema:"Whole-book target; overrides lengthPreset."`
	ChaptersPerRun       int    `json:"chaptersPerRun,omitempty" jsonschema:"Chapters to write before pausing at complete. Default 1."`
	Verbose              bool   `json:"verbose,omitempty"`
}

type listInput struct {
	OutputDir string `json:"outputDir,omitempty"`
	Verbose   bool   `json:"verbose,omitempty"`
}

type projectInput struct {
	ProjectPath string `json:"projectPath" jsonschema:"Absolute project path."`
	Verbose     bool   `json:"verbose,omitempty"`
}

type amendMetadataInput struct {
	ProjectPath string                  `json:"projectPath"`
	Content     string                  `json:"content,omitempty" jsonschema:"Full novel.json content; replaces the file."`
	Title       string                  `json:"title,omitempty"`
	Genre       string                  `json:"genre,omitempty"`
	Premise     string                  `json:"premise,omitempty"`
	Language    string                  `json:"language,omitempty"`
	Style       string                  `json:"style,omitempty"`
	CoreCast    []domain.CoreCastMember `json:"coreCast,omitempty"`
	Reason      string                  `json:"reason,omitempty"`
	Verbose     bool                    `json:"verbose,omitempty"`
}

type submitInput struct {
	ProjectPath string `json:"projectPath"`
	Step        string `json:"step"`
	Content     string `json:"content,omitempty"`
	ContentPath string `json:"contentPath,omitempty" jsonschema:"Project-relative file with the payload. Prefer for long content."`
	Verbose     bool   `json:"verbose,omitempty"`
}

type contextInput struct {
	ProjectPath string `json:"projectPath"`
	Purpose     string `json:"purpose"`
	Chapter     int    `json:"chapterNumber,omitempty"`
	Start       int    `json:"start,omitempty"`
	End         int    `json:"end,omitempty"`
	Verbose     bool   `json:"verbose,omitempty"`
}

type saveChapterInput struct {
	ProjectPath string `json:"projectPath"`
	Chapter     int    `json:"chapterNumber"`
	Title       string `json:"title"`
	Content     string `json:"content,omitempty"`
	ContentPath string `json:"contentPath,omitempty"`
	Verbose     bool   `json:"verbose,omitempty"`
}

type chapterInput struct {
	ProjectPath string `json:"projectPath"`
	Chapter     int    `json:"chapterNumber"`
	Verbose     bool   `json:"verbose,omitempty"`
}

type reviseInput struct {
	ProjectPath string `json:"projectPath"`
	Chapter     int    `json:"chapterNumber"`
	Feedback    string `json:"feedback,omitempty"`
	Verbose     bool   `json:"verbose,omitempty"`
}

type crossReviewInput struct {
	ProjectPath string `json:"projectPath"`
	Start       int    `json:"start,omitempty"`
	End         int    `json:"end,omitempty"`
	Verbose     bool   `json:"verbose,omitempty"`
}

type retrieveInput struct {
	ProjectPath  string   `json:"projectPath"`
	Query        string   `json:"query"`
	TopK         int      `json:"topK,omitempty" jsonschema:"1-50. Default 6."`
	Types        []string `json:"types,omitempty" jsonschema:"chapter | bible | memory"`
	ChapterStart int      `json:"chapterStart,omitempty"`
	ChapterEnd   int      `json:"chapterEnd,omitempty"`
}

type amendBibleInput struct {
	ProjectPath string `json:"projectPath"`
	Content     string `json:"content"`
	Reason      string `json:"reason,omitempty"`
	Verbose     bool   `json:"verbose,omitempty"`
}

type pathOnlyInput struct {
	ProjectPath string `json:"projectPath"`
}

type threadsInput struct {
	ProjectPath string `json:"projectPath"`
	Status      string `json:"status,omitempty"`
}

// updateThreadInput uses explicit clear flags where the TypeScript API accepted null.
type updateThreadInput struct {
	ProjectPath          string  `json:"projectPath"`
	ID                   string  `json:"id"`
	Status               string  `json:"status,omitempty"`
	PlannedPayoffAt      *int64  `json:"plannedPayoffAt,omitempty"`
	ClearPlannedPayoffAt bool    `json:"clearPlannedPayoffAt,omitempty" jsonschema:"Remove plannedPayoffAt."`
	PaidOffAt            *int64  `json:"paidOffAt,omitempty"`
	ClearPaidOffAt       bool    `json:"clearPaidOffAt,omitempty"`
	DroppedAt            *int64  `json:"droppedAt,omitempty"`
	ClearDroppedAt       bool    `json:"clearDroppedAt,omitempty"`
	Description          string  `json:"description,omitempty"`
	Notes                *string `json:"notes,omitempty"`
	ClearNotes           bool    `json:"clearNotes,omitempty"`
}

type forkInput struct {
	SourceProjectPath string `json:"sourceProjectPath"`
	Label             string `json:"label,omitempty"`
}

type deleteChapterInput struct {
	ProjectPath string `json:"projectPath"`
	Chapter     int    `json:"chapterNumber"`
}

type continueInput struct {
	ProjectPath    string `json:"projectPath"`
	ChaptersPerRun int    `json:"chaptersPerRun,omitempty"`
	Verbose        bool   `json:"verbose,omitempty"`
}

type forceInput struct {
	ProjectPath string `json:"projectPath"`
	Chapter     int    `json:"chapterNumber,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type redoInput struct {
	ProjectPath string `json:"projectPath"`
	Step        string `json:"step"`
	Chapter     int    `json:"chapterNumber,omitempty"`
}

type eventsInput struct {
	ProjectPath string `json:"projectPath"`
	Limit       int    `json:"limit,omitempty"`
	Type        string `json:"type,omitempty"`
}

type runsInput struct {
	ProjectPath string `json:"projectPath"`
	Limit       int    `json:"limit,omitempty"`
}

type runLogInput struct {
	ProjectPath string `json:"projectPath"`
	RunID       string `json:"runId"`
	Limit       int    `json:"limit,omitempty"`
}

type artifactInput struct {
	ProjectPath string `json:"projectPath"`
	Path        string `json:"path"`
}

// ---- registration ----------------------------------------------------------

// register adds a typed tool that writes start/end/error events to the project log.
func register[In any](srv *mcpsdk.Server, s *server, name, desc string, pathOf func(In) string,
	fn func(In) (*mcpsdk.CallToolResult, error)) {
	mcpsdk.AddTool(srv, &mcpsdk.Tool{Name: name, Description: desc},
		func(_ context.Context, _ *mcpsdk.CallToolRequest, in In) (*mcpsdk.CallToolResult, any, error) {
			runID := store.NewID()
			started := time.Now()
			logPath := s.logPath(pathOf(in))
			workflow.AppendEvent(logPath, map[string]any{"type": "tool_call_start", "runId": runID, "tool": name})
			res, err := fn(in)
			dur := time.Since(started).Milliseconds()
			if err != nil {
				workflow.AppendEvent(logPath, map[string]any{"type": "tool_call_error", "level": "error", "runId": runID, "tool": name,
					"durationMs": dur, "error": map[string]string{"message": err.Error()}})
				return nil, nil, err
			}
			workflow.AppendEvent(logPath, map[string]any{"type": "tool_call_end", "runId": runID, "tool": name, "durationMs": dur})
			return res, nil, nil
		})
}

func pathField[T any](get func(T) string) func(T) string { return get }

func (s *server) registerTools(srv *mcpsdk.Server) {
	register(srv, s, "start_novel_project",
		"Create a local novel project and return the first generation instruction. Returns a markdown summary by default; pass verbose=true for the full raw state JSON.",
		func(startInput) string { return "" }, s.startProject)

	register(srv, s, "list_projects",
		"List all autonovel projects under the workspace, sorted by most recently updated.",
		func(listInput) string { return "" }, s.listProjects)

	register(srv, s, "get_project_status",
		"Return a compact summary of a project: current step, chapters written, open threads, latest review verdict, completion state.",
		pathField(func(in projectInput) string { return in.ProjectPath }), s.projectStatus)

	register(srv, s, "amend_novel_metadata",
		"Update novel.json metadata. If the title changes the project directory is renamed; use the returned projectPath afterwards.",
		pathField(func(in amendMetadataInput) string { return in.ProjectPath }), s.amendMetadata)

	register(srv, s, "get_next_step",
		"Return the next required generation step for a novel project. Large prompts/contexts are returned as previews plus fullContextPath.",
		pathField(func(in projectInput) string { return in.ProjectPath }), s.nextStep)

	register(srv, s, "submit_step_result",
		"Submit host-generated content for validation, saving and workflow advancement. Use contentPath for long payloads.",
		pathField(func(in submitInput) string { return in.ProjectPath }), s.submit)

	register(srv, s, "get_context",
		"Build purpose-specific context for generation, memory extraction, review or revision.",
		pathField(func(in contextInput) string { return in.ProjectPath }), s.context)

	register(srv, s, "save_chapter",
		"Submit a generated chapter through the workflow. Requires currentStep=\"chapter\". Advances to chapter_review.",
		pathField(func(in saveChapterInput) string { return in.ProjectPath }), s.saveChapter)

	register(srv, s, "generate_chapter",
		"Build the chapter-generation context for a chapter without changing workflow state.",
		pathField(func(in chapterInput) string { return in.ProjectPath }), s.generateChapter)

	register(srv, s, "extract_memory_card",
		"Build the memory-extraction context for a chapter without changing workflow state.",
		pathField(func(in chapterInput) string { return in.ProjectPath }), s.extractMemory)

	register(srv, s, "review_chapter",
		"Ask the host to review a chapter. Switches into the chapter_review side-track and returns its prompt and context.",
		pathField(func(in chapterInput) string { return in.ProjectPath }), s.reviewChapter)

	register(srv, s, "revise_chapter",
		"Ask the host to rewrite a chapter based on review feedback. The previous version is archived under chapters/.versions/.",
		pathField(func(in reviseInput) string { return in.ProjectPath }), s.reviseChapter)

	register(srv, s, "retrieve",
		"Lexical BM25 retrieval over chapter paragraphs, story-bible sections and memory cards.",
		pathField(func(in retrieveInput) string { return in.ProjectPath }), s.retrieve)

	register(srv, s, "cross_chapter_review",
		"Ask the host to review a chapter range for cross-chapter continuity conflicts. Defaults to all generated chapters.",
		pathField(func(in crossReviewInput) string { return in.ProjectPath }), s.crossReview)

	register(srv, s, "amend_story_bible",
		"Replace the story bible. The old version is archived under story-bible-versions/ and the index is rebuilt.",
		pathField(func(in amendBibleInput) string { return in.ProjectPath }), s.amendBible)

	register(srv, s, "list_bible_versions",
		"List archived story-bible versions for a project, oldest first.",
		pathField(func(in pathOnlyInput) string { return in.ProjectPath }), s.listBibleVersions)

	register(srv, s, "list_threads",
		"List foreshadow threads for a project, optionally filtered by status.",
		pathField(func(in threadsInput) string { return in.ProjectPath }), s.listThreads)

	register(srv, s, "update_thread",
		"Update one foreshadow thread. Use the clear* flags to remove a timestamp or notes.",
		pathField(func(in updateThreadInput) string { return in.ProjectPath }), s.updateThread)

	register(srv, s, "fork_project",
		"Copy a project to a new sibling directory with a new projectId, to try alternate branches.",
		pathField(func(in forkInput) string { return in.SourceProjectPath }), s.fork)

	register(srv, s, "delete_chapter",
		"Delete a chapter, its memory card, its review and archived versions; rewinds the workflow if needed.",
		pathField(func(in deleteChapterInput) string { return in.ProjectPath }), s.deleteChapter)

	register(srv, s, "continue_novel_project",
		"Resume a project paused at complete because its per-run budget ran out. Sets a new chaptersPerRun budget.",
		pathField(func(in continueInput) string { return in.ProjectPath }), s.continueProject)

	register(srv, s, "force_advance",
		"Force-exit a stuck chapter_review or chapter_revision gate to memory_card and record it in forceAdvanced.",
		pathField(func(in forceInput) string { return in.ProjectPath }), s.forceAdvance)

	register(srv, s, "redo_step",
		"Roll the workflow back to a step. Files produced by that step are removed; the host must regenerate.",
		pathField(func(in redoInput) string { return in.ProjectPath }), s.redoStep)

	register(srv, s, "get_recent_events",
		"Return recent audit events for a project. Large payloads are summarised, not echoed.",
		pathField(func(in eventsInput) string { return in.ProjectPath }), s.recentEvents)

	register(srv, s, "list_runs",
		"List recent MCP tool runs for a project, grouped by runId with status and duration.",
		pathField(func(in runsInput) string { return in.ProjectPath }), s.listRuns)

	register(srv, s, "get_run_log",
		"Return audit events for one MCP tool runId.",
		pathField(func(in runLogInput) string { return in.ProjectPath }), s.runLog)

	register(srv, s, "get_artifact_summary",
		"Return a size and sha256 summary for a project artifact without exposing its content.",
		pathField(func(in artifactInput) string { return in.ProjectPath }), s.artifactSummary)
}

// ---- handlers --------------------------------------------------------------

func (s *server) startProject(in startInput) (*mcpsdk.CallToolResult, error) {
	if strings.TrimSpace(in.Prompt) == "" {
		return nil, errors.New("prompt is required")
	}
	lang := in.Language
	if lang == "" {
		lang = "en-US"
	}
	if lang != "en-US" {
		return nil, fmt.Errorf("unsupported language %q; use en-US", lang)
	}
	preset := domain.NovelLengthPreset(in.LengthPreset)
	if preset == "" {
		preset = domain.LengthMedium
	}
	if preset != domain.LengthShort && preset != domain.LengthMedium && preset != domain.LengthLong {
		return nil, errors.New("lengthPreset must be short, medium or long")
	}
	outDir := in.OutputDir
	if outDir == "" {
		outDir = "novels"
	}
	if _, err := s.checked(filepath.Join(s.cfg.Workspace, outDir)); err != nil {
		return nil, err
	}
	state, err := store.CreateProject(store.CreateProjectInput{
		WorkspaceRoot: s.cfg.Workspace, Prompt: in.Prompt, Language: lang, OutputDir: outDir,
		TargetChapters: in.TargetChapters, LengthPreset: preset,
		PlannedTotalChapters: in.PlannedTotalChapters, ChaptersPerRun: in.ChaptersPerRun,
	})
	if err != nil {
		return nil, err
	}
	inst, err := workflow.GetNextStep(state.ProjectPath)
	if err != nil {
		return nil, err
	}
	next, err := boundInstruction(inst)
	if err != nil {
		return nil, err
	}
	perRun := 1
	if state.ChaptersPerRun != nil {
		perRun = *state.ChaptersPerRun
	}
	return toolResult{
		Title: "Project created",
		Bullets: []bullet{
			{"📁", "Path", "`" + state.ProjectPath + "`"},
			{"🎯", "Chapters", fmt.Sprintf("%d (first architecture batch) of %d planned — %s", state.TargetChapters, state.PlannedTotalChapters, state.LengthPreset)},
			{"⏸", "Per-run budget", fmt.Sprintf("%d chapter(s) — workflow will pause at `complete`; call `continue_novel_project` to write more", perRun)},
			{"⏭", "Next step", "`" + string(inst.CurrentStep) + "`"},
			{"📝", "Expected", inst.ExpectedFormat},
		},
		Sections: []section{{Heading: "Instruction", Body: orDefault(inst.Instruction, "(see fullContextPath in raw)")}},
		Verbose:  in.Verbose,
		Raw:      map[string]any{"state": state, "next": next},
	}.render(), nil
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func (s *server) listProjects(in listInput) (*mcpsdk.CallToolResult, error) {
	outDir := in.OutputDir
	if outDir == "" {
		outDir = "novels"
	}
	if _, err := s.checked(filepath.Join(s.cfg.Workspace, outDir)); err != nil {
		return nil, err
	}
	projects := workflow.ListProjects(s.cfg.Workspace, outDir)
	if len(projects) == 0 {
		return toolResult{Status: "info", Title: "No projects in /" + outDir}.render(), nil
	}
	rows := []string{"| Title | Step | Progress | Path |", "|---|---|---|---|"}
	for _, p := range projects {
		title := p.Title
		if title == "" {
			title = "(no title yet)"
		}
		total := p.PlannedTotalChapters
		if total == 0 {
			total = p.TargetChapters
		}
		rows = append(rows, fmt.Sprintf("| %s | `%s` | %d/%d | `%s` |", title, p.CurrentStep, p.ChaptersWritten, total, p.ProjectPath))
	}
	return toolResult{
		Status:   "info",
		Title:    fmt.Sprintf("Found %d project(s)", len(projects)),
		Sections: []section{{Heading: "Projects", Body: strings.Join(rows, "\n")}},
		Verbose:  in.Verbose,
		Raw:      projects,
	}.render(), nil
}

func (s *server) projectStatus(in projectInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	st, err := workflow.GetProjectStatus(p)
	if err != nil {
		return nil, err
	}
	total := st.PlannedTotalChapters
	bullets := []bullet{
		{"📁", "Path", "`" + st.ProjectPath + "`"},
		{"⏭", "Current step", "`" + string(st.CurrentStep) + "`"},
		{"📖", "Chapters", fmt.Sprintf("%d / %d", st.ChaptersWritten, total)},
		{"✅", "Completed steps", fmt.Sprint(st.CompletedSteps)},
	}
	if n := len(st.OpenThreads); n > 0 {
		head := st.OpenThreads
		suffix := ""
		if n > 3 {
			head = head[:3]
			suffix = "…"
		}
		bullets = append(bullets, bullet{"🧵", "Open threads", fmt.Sprintf("%d — %s%s", n, strings.Join(head, "; "), suffix)})
	}
	if len(st.ForceAdvanced) > 0 {
		bullets = append(bullets, bullet{"⚠️", "Force-advanced chapters", joinInts(st.ForceAdvanced)})
	}
	if r := st.LatestReview; r != nil {
		parts := []string{r.Type}
		if r.Status != "" {
			parts = append(parts, r.Status)
		}
		if r.ChapterNumber > 0 {
			parts = append(parts, fmt.Sprintf("ch %d", r.ChapterNumber))
		}
		if r.IssueCount != nil {
			parts = append(parts, fmt.Sprintf("%d issues", *r.IssueCount))
		}
		bullets = append(bullets, bullet{"📋", "Latest review", strings.Join(parts, ", ")})
	}
	if st.Done {
		bullets = append(bullets, bullet{"🎉", "Status", "**complete**"})
	}
	title := st.Title
	if title == "" {
		title = "(untitled)"
	}
	return toolResult{Status: "info", Title: title, Bullets: bullets, Verbose: in.Verbose, Raw: st}.render(), nil
}

func joinInts(v []int) string {
	out := make([]string, len(v))
	for i, n := range v {
		out[i] = fmt.Sprint(n)
	}
	return strings.Join(out, ", ")
}

func (s *server) amendMetadata(in amendMetadataInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	req := workflow.AmendMetadataInput{ProjectPath: p, Content: in.Content}
	set := func(dst **string, v string) {
		if v != "" {
			*dst = &v
		}
	}
	set(&req.Title, in.Title)
	set(&req.Genre, in.Genre)
	set(&req.Premise, in.Premise)
	set(&req.Language, in.Language)
	set(&req.Style, in.Style)
	if in.CoreCast != nil {
		req.CoreCast = &in.CoreCast
	}
	res, err := workflow.AmendNovelMetadata(req)
	if err != nil {
		return nil, err
	}
	bullets := []bullet{
		{"📁", "Path", "`" + res.ProjectPath + "`"},
		{"💾", "Saved", "`" + res.SavedPath + "`"},
	}
	title := "Metadata amended"
	if res.Renamed {
		title = "Metadata amended + project renamed"
		bullets = append(bullets, bullet{"⚠️", "Renamed", fmt.Sprintf("previously `%s` — use the new projectPath above for all subsequent calls", res.OldProjectPath)})
	}
	return toolResult{Title: title, Bullets: bullets, Verbose: in.Verbose, Raw: res}.render(), nil
}

func (s *server) nextStep(in projectInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	inst, err := workflow.GetNextStep(p)
	if err != nil {
		return nil, err
	}
	bound, err := boundInstruction(inst)
	if err != nil {
		return nil, err
	}
	return formatBoundInstruction("Next step", bound, nil, in.Verbose), nil
}

func (s *server) submit(in submitInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	if !validSteps[in.Step] {
		return nil, fmt.Errorf("unknown step %q", in.Step)
	}
	content, err := contentFrom(p, in.Content, in.ContentPath)
	if err != nil {
		return nil, err
	}
	res, err := workflow.SubmitStepResult(p, domain.WorkflowStep(in.Step), content)
	if err != nil {
		return nil, err
	}
	c := compactSubmitResult(res)
	if !c.Validation.OK {
		return formatSubmitFailure(fmt.Sprintf("submit_step_result rejected (%s)", in.Step), c, in.Verbose), nil
	}
	return formatSubmitSuccess(in.Step+" submitted", c, in.Verbose), nil
}

var contextPurposes = map[string]workflow.ContextPurpose{
	"chapter_generation":     workflow.PurposeChapterGeneration,
	"style_guide":            workflow.PurposeStyleGuide,
	"architecture_extension": workflow.PurposeArchitectureExtension,
	"memory_extraction":      workflow.PurposeMemoryExtraction,
	"continuity_review":      workflow.PurposeContinuityReview,
	"revision":               workflow.PurposeRevision,
	"chapter_review":         workflow.PurposeChapterReview,
	"cross_chapter_review":   workflow.PurposeCrossChapterReview,
}

func (s *server) context(in contextInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	purpose, ok := contextPurposes[in.Purpose]
	if !ok {
		return nil, fmt.Errorf("unknown purpose %q", in.Purpose)
	}
	rng := rangeOf(in.Start, in.End)
	text := workflow.BuildContext(workflow.ContextInput{ProjectPath: p, Purpose: purpose, Chapter: in.Chapter, Range: rng})
	bound, err := boundContext(p, "context-"+in.Purpose, text, map[string]any{"projectPath": p, "purpose": in.Purpose, "chapterNumber": in.Chapter})
	if err != nil {
		return nil, err
	}
	extra := []bullet{{"🎯", "Purpose", in.Purpose}}
	if in.Chapter > 0 {
		extra = append(extra, bullet{"📖", "Chapter", fmt.Sprint(in.Chapter)})
	}
	if rng != nil {
		extra = append(extra, bullet{"📏", "Range", fmt.Sprintf("%d-%d", rng.Start, rng.End)})
	}
	return formatBoundContext("get_context", bound, extra, "", in.Verbose), nil
}

func (s *server) saveChapter(in saveChapterInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	content, err := contentFrom(p, in.Content, in.ContentPath)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Title) == "" {
		return nil, errors.New("title is required")
	}
	st, err := store.LoadState(p)
	if err != nil {
		return nil, err
	}
	if st.CurrentStep != domain.StepChapter || st.CurrentChapter != in.Chapter {
		return nil, fmt.Errorf("save_chapter requires currentStep=\"chapter\" and currentChapter=%d; got currentStep=\"%s\", currentChapter=%d",
			in.Chapter, st.CurrentStep, st.CurrentChapter)
	}
	res, err := workflow.SubmitStepResult(p, domain.StepChapter, "# "+in.Title+"\n\n"+content)
	if err != nil {
		return nil, err
	}
	c := compactSubmitResult(res)
	if !c.Validation.OK {
		return formatSubmitFailure(fmt.Sprintf("save_chapter rejected (ch %d)", in.Chapter), c, in.Verbose), nil
	}
	return formatSubmitSuccess(fmt.Sprintf("Chapter %d saved", in.Chapter), c, in.Verbose), nil
}

func (s *server) generateChapter(in chapterInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	text := workflow.BuildContext(workflow.ContextInput{ProjectPath: p, Purpose: workflow.PurposeChapterGeneration, Chapter: in.Chapter})
	bound, err := boundContext(p, fmt.Sprintf("generate-chapter-%d", in.Chapter), text, map[string]any{"projectPath": p, "chapterNumber": in.Chapter,
		"hint": "Persist the result via submit_step_result(step=\"chapter\") when the workflow currentStep is \"chapter\"; the workflow then requires chapter_review before memory_card."})
	if err != nil {
		return nil, err
	}
	return formatBoundContext(fmt.Sprintf("generate_chapter — chapter %d", in.Chapter), bound,
		[]bullet{{"📖", "Chapter", fmt.Sprint(in.Chapter)}},
		"Submit via submit_step_result(step=\"chapter\") when workflow currentStep is \"chapter\".", in.Verbose), nil
}

func (s *server) extractMemory(in chapterInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	text := workflow.BuildContext(workflow.ContextInput{ProjectPath: p, Purpose: workflow.PurposeMemoryExtraction, Chapter: in.Chapter})
	bound, err := boundContext(p, fmt.Sprintf("memory-extraction-%d", in.Chapter), text, map[string]any{"projectPath": p, "chapterNumber": in.Chapter,
		"hint": "Submit the extracted memory card via submit_step_result with step=\"memory_card\" when the workflow currentStep matches."})
	if err != nil {
		return nil, err
	}
	return formatBoundContext(fmt.Sprintf("extract_memory_card — chapter %d", in.Chapter), bound,
		[]bullet{{"📖", "Chapter", fmt.Sprint(in.Chapter)}},
		"Submit via submit_step_result(step=\"memory_card\") when workflow currentStep matches.", in.Verbose), nil
}

func (s *server) reviewChapter(in chapterInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	inst, err := workflow.RequestSideTrack(workflow.RequestSideTrackInput{ProjectPath: p, Step: domain.StepChapterReview, Chapter: in.Chapter})
	if err != nil {
		return nil, err
	}
	bound, err := boundInstruction(inst)
	if err != nil {
		return nil, err
	}
	return formatBoundInstruction(fmt.Sprintf("Review chapter %d", in.Chapter), bound,
		[]bullet{{"📖", "Chapter", fmt.Sprint(in.Chapter)}}, in.Verbose), nil
}

func (s *server) reviseChapter(in reviseInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	inst, err := workflow.RequestSideTrack(workflow.RequestSideTrackInput{ProjectPath: p, Step: domain.StepChapterRevision, Chapter: in.Chapter, Feedback: in.Feedback})
	if err != nil {
		return nil, err
	}
	bound, err := boundInstruction(inst)
	if err != nil {
		return nil, err
	}
	extra := []bullet{{"📖", "Chapter", fmt.Sprint(in.Chapter)}}
	if in.Feedback != "" {
		fb := truncateRunes(in.Feedback, 200)
		if fb != in.Feedback {
			fb += "…"
		}
		extra = append(extra, bullet{"💬", "Feedback", fb})
	}
	return formatBoundInstruction(fmt.Sprintf("Revise chapter %d", in.Chapter), bound, extra, in.Verbose), nil
}

func (s *server) retrieve(in retrieveInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Query) == "" {
		return nil, errors.New("query is required")
	}
	topK := in.TopK
	if topK == 0 {
		topK = 6
	}
	if topK < 1 || topK > 50 {
		return nil, errors.New("topK must be between 1 and 50")
	}
	opt := retrieval.Options{TopK: topK, Types: in.Types}
	if in.ChapterStart > 0 && in.ChapterEnd > 0 {
		opt.ChapterRange = &[2]int{in.ChapterStart, in.ChapterEnd}
	}
	return jsonResult(map[string]any{"query": in.Query, "hits": retrieval.Search(p, in.Query, opt)}), nil
}

func (s *server) crossReview(in crossReviewInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	rng := rangeOf(in.Start, in.End)
	inst, err := workflow.RequestSideTrack(workflow.RequestSideTrackInput{ProjectPath: p, Step: domain.StepCrossChapterReview, Range: rng})
	if err != nil {
		return nil, err
	}
	bound, err := boundInstruction(inst)
	if err != nil {
		return nil, err
	}
	var extra []bullet
	if rng != nil {
		extra = append(extra, bullet{"📏", "Range", fmt.Sprintf("%d-%d", rng.Start, rng.End)})
	}
	return formatBoundInstruction("Cross-chapter review", bound, extra, in.Verbose), nil
}

func (s *server) amendBible(in amendBibleInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	res, err := workflow.AmendStoryBible(p, in.Content)
	if err != nil {
		return nil, err
	}
	bullets := []bullet{
		{"📚", "Bible version", fmt.Sprint(res.BibleVersion)},
		{"💾", "Saved", "`" + res.SavedPath + "`"},
	}
	if res.ArchivedPath != "" {
		bullets = append(bullets, bullet{"🗄️", "Archived prior", "`" + res.ArchivedPath + "`"})
	}
	if in.Reason != "" {
		bullets = append(bullets, bullet{"💬", "Reason", in.Reason})
	}
	return toolResult{Title: fmt.Sprintf("Story bible amended (v%d)", res.BibleVersion), Bullets: bullets, Verbose: in.Verbose, Raw: res}.render(), nil
}

func (s *server) listBibleVersions(in pathOnlyInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	return jsonResult(map[string]any{"versions": store.ListStoryBibleVersions(p)}), nil
}

func (s *server) listThreads(in threadsInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	if in.Status != "" && !validStatuses[in.Status] {
		return nil, fmt.Errorf("unknown status %q", in.Status)
	}
	var out []domain.Thread
	for _, t := range store.LoadThreads(p) {
		if in.Status == "" || string(t.Status) == in.Status {
			out = append(out, t)
		}
	}
	return jsonResult(map[string]any{"threads": out}), nil
}

func (s *server) updateThread(in updateThreadInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	var patch store.ThreadPatch
	if in.Status != "" {
		if !validStatuses[in.Status] {
			return nil, fmt.Errorf("unknown status %q", in.Status)
		}
		st := domain.ThreadStatus(in.Status)
		patch.Status = &st
	}
	patch.PlannedPayoffAt, patch.ClearPlannedPayoffAt = in.PlannedPayoffAt, in.ClearPlannedPayoffAt
	patch.PaidOffAt, patch.ClearPaidOffAt = in.PaidOffAt, in.ClearPaidOffAt
	patch.DroppedAt, patch.ClearDroppedAt = in.DroppedAt, in.ClearDroppedAt
	if in.Description != "" {
		d := in.Description
		patch.Description = &d
	}
	patch.Notes, patch.ClearNotes = in.Notes, in.ClearNotes
	t, err := store.UpdateThread(p, in.ID, patch)
	if err != nil {
		return nil, err
	}
	return jsonResult(t), nil
}

func (s *server) fork(in forkInput) (*mcpsdk.CallToolResult, error) {
	src, err := s.checked(in.SourceProjectPath)
	if err != nil {
		return nil, err
	}
	path, id, err := workflow.ForkProject(src, in.Label)
	if err != nil {
		return nil, err
	}
	return jsonResult(map[string]any{"newProjectPath": path, "newProjectId": id}), nil
}

func (s *server) deleteChapter(in deleteChapterInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	res, err := workflow.DeleteChapter(p, in.Chapter)
	if err != nil {
		return nil, err
	}
	return jsonResult(res), nil
}

func (s *server) continueProject(in continueInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	res, err := workflow.ContinueProject(p, in.ChaptersPerRun)
	if err != nil {
		return nil, err
	}
	if res.AlreadyAtEnd {
		return toolResult{Status: "info", Title: "Project already at end", Bullets: []bullet{
			{"📁", "Path", "`" + p + "`"},
			{"📖", "Chapter", fmt.Sprint(res.CurrentChapter)},
			{"⏭", "Current step", "`" + string(res.CurrentStep) + "`"},
		}, Verbose: in.Verbose, Raw: res}.render(), nil
	}
	inst, err := workflow.GetNextStep(p)
	if err != nil {
		return nil, err
	}
	next, err := boundInstruction(inst)
	if err != nil {
		return nil, err
	}
	return toolResult{
		Title: "Project resumed",
		Bullets: []bullet{
			{"📁", "Path", "`" + p + "`"},
			{"📖", "Chapter", fmt.Sprint(res.CurrentChapter)},
			{"⏸", "Per-run budget", fmt.Sprintf("%d chapter(s)", res.ChaptersPerRun)},
			{"⏭", "Next step", "`" + string(inst.CurrentStep) + "`"},
			{"📝", "Expected", inst.ExpectedFormat},
		},
		Sections: []section{{Heading: "Instruction", Body: orDefault(inst.Instruction, "(see fullContextPath in raw)")}},
		Verbose:  in.Verbose,
		Raw:      map[string]any{"state": res, "next": next},
	}.render(), nil
}

func (s *server) forceAdvance(in forceInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	res, err := workflow.ForceAdvance(p, in.Chapter)
	if err != nil {
		return nil, err
	}
	return jsonResult(res), nil
}

var redoSteps = map[string]bool{"novel_metadata": true, "story_bible": true, "style_guide": true, "architecture": true,
	"chapter": true, "memory_card": true, "continuity_review": true}

func (s *server) redoStep(in redoInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	if !redoSteps[in.Step] {
		return nil, fmt.Errorf("redo_step does not support step %q", in.Step)
	}
	res, err := workflow.RedoStep(p, domain.WorkflowStep(in.Step), in.Chapter)
	if err != nil {
		return nil, err
	}
	return jsonResult(res), nil
}

func (s *server) recentEvents(in eventsInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	return jsonResult(map[string]any{"events": workflow.QueryEvents(p, workflow.EventQuery{Limit: in.Limit, Type: in.Type})}), nil
}

func (s *server) listRuns(in runsInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	type run struct {
		RunID      string `json:"runId"`
		Tool       string `json:"tool,omitempty"`
		StartedAt  string `json:"startedAt"`
		EndedAt    string `json:"endedAt,omitempty"`
		Status     string `json:"status"`
		DurationMs any    `json:"durationMs,omitempty"`
	}
	byID := map[string]*run{}
	var order []string
	for _, ev := range workflow.QueryEvents(p, workflow.EventQuery{Limit: 500}) {
		id, _ := ev["runId"].(string)
		if id == "" {
			continue
		}
		r, ok := byID[id]
		if !ok {
			r = &run{RunID: id, StartedAt: fmt.Sprint(ev["ts"]), Status: "running"}
			byID[id] = r
			order = append(order, id)
		}
		if t, _ := ev["tool"].(string); t != "" {
			r.Tool = t
		}
		switch ev["type"] {
		case "tool_call_end":
			r.EndedAt, r.Status, r.DurationMs = fmt.Sprint(ev["ts"]), "ok", ev["durationMs"]
		case "tool_call_error":
			r.EndedAt, r.Status, r.DurationMs = fmt.Sprint(ev["ts"]), "error", ev["durationMs"]
		}
	}
	var out []*run
	for i := len(order) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, byID[order[i]])
	}
	return jsonResult(map[string]any{"runs": out}), nil
}

func (s *server) runLog(in runLogInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	if in.RunID == "" {
		return nil, errors.New("runId is required")
	}
	return jsonResult(map[string]any{"events": workflow.QueryEvents(p, workflow.EventQuery{RunID: in.RunID, Limit: in.Limit})}), nil
}

func (s *server) artifactSummary(in artifactInput) (*mcpsdk.CallToolResult, error) {
	p, err := s.checked(in.ProjectPath)
	if err != nil {
		return nil, err
	}
	full, err := resolveProjectFile(p, in.Path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(full)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	rel, _ := filepath.Rel(p, full)
	return jsonResult(map[string]any{
		"path": rel, "absolutePath": full, "bytes": info.Size(),
		"modifiedAt": info.ModTime().UTC().Format(time.RFC3339), "sha256": hex.EncodeToString(h.Sum(nil)),
	}), nil
}
