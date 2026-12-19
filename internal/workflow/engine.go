package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/prompts"
	"github.com/quocnguyen/autonovel/internal/store"
)

// Instruction is what the host receives to produce the next step's output.
type Instruction struct {
	ProjectID      string              `json:"projectId"`
	ProjectPath    string              `json:"projectPath"`
	CurrentStep    domain.WorkflowStep `json:"currentStep"`
	Instruction    string              `json:"instruction"`
	ExpectedFormat string              `json:"expectedFormat"`
	Context        string              `json:"context"`
	Segments       []PromptSegment     `json:"segments"`
	ModelHint      domain.ModelHint    `json:"modelHint"`
}

// PromptSegment is a cache-aware piece of the instruction.
type PromptSegment = prompts.Segment

// Validation reports whether a submission was accepted.
type Validation struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// SubmitResult is returned from SubmitStepResult.
type SubmitResult struct {
	Validation   Validation        `json:"validation"`
	State        domain.AgentState `json:"state"`
	SavedPaths   []string          `json:"savedPaths"`
	RecoveryPath string            `json:"recoveryPath,omitempty"`
	Next         *Instruction      `json:"next,omitempty"`
}

var modelHints = map[domain.WorkflowStep]domain.ModelHint{
	domain.StepNovelMetadata:         domain.HintStandard,
	domain.StepStoryBible:            domain.HintPremium,
	domain.StepStyleGuide:            domain.HintStandard,
	domain.StepArchitecture:          domain.HintPremium,
	domain.StepArchitectureExtension: domain.HintPremium,
	domain.StepChapter:               domain.HintPremium,
	domain.StepMemoryCard:            domain.HintCheap,
	domain.StepContinuityReview:      domain.HintStandard,
	domain.StepChapterReview:         domain.HintStandard,
	domain.StepChapterRevision:       domain.HintPremium,
	domain.StepCrossChapterReview:    domain.HintStandard,
	domain.StepNovelMetadataAmend:    domain.HintStandard,
	domain.StepStoryBibleAmend:       domain.HintStandard,
	domain.StepComplete:              domain.HintCheap,
}

// contextFor returns the packed context for a step, or "" when the step needs none.
func contextFor(s domain.AgentState) string {
	in := ContextInput{ProjectPath: s.ProjectPath}
	switch s.CurrentStep {
	case domain.StepStyleGuide:
		in.Purpose = PurposeStyleGuide
	case domain.StepArchitectureExtension:
		in.Purpose, in.Chapter = PurposeArchitectureExtension, s.CurrentChapter
	case domain.StepChapter:
		in.Purpose, in.Chapter = PurposeChapterGeneration, s.CurrentChapter
	case domain.StepMemoryCard:
		in.Purpose, in.Chapter = PurposeMemoryExtraction, s.CurrentChapter
	case domain.StepContinuityReview:
		in.Purpose = PurposeContinuityReview
	case domain.StepChapterReview:
		in.Purpose, in.Chapter = PurposeChapterReview, chapterFor(s)
	case domain.StepChapterRevision:
		in.Purpose, in.Chapter = PurposeRevision, chapterFor(s)
		if s.PendingAction != nil {
			in.Feedback = s.PendingAction.Feedback
		}
	case domain.StepCrossChapterReview:
		in.Purpose = PurposeCrossChapterReview
		if s.PendingAction != nil {
			in.Range = s.PendingAction.Range
		}
	default:
		return ""
	}
	return BuildContext(in)
}

func chapterFor(s domain.AgentState) int {
	if s.PendingAction != nil && s.PendingAction.ChapterNumber > 0 {
		return s.PendingAction.ChapterNumber
	}
	return s.CurrentChapter
}

// InstructionFor builds the instruction for the state's current step.
func InstructionFor(s domain.AgentState) (Instruction, error) {
	base := Instruction{
		ProjectID:   s.ProjectID,
		ProjectPath: s.ProjectPath,
		CurrentStep: s.CurrentStep,
	}
	if s.CurrentStep == domain.StepComplete {
		const text = "The workflow is complete."
		base.Instruction = text
		base.ExpectedFormat = "No output required"
		base.Segments = []PromptSegment{{ID: "prompt", Text: text, Cacheable: true, Description: "Workflow complete marker."}}
		base.ModelHint = modelHints[domain.StepComplete]
		return base, nil
	}
	ctxText := contextFor(s)
	built := prompts.BuildPrompt(prompts.Input{State: s, Context: ctxText})
	base.Instruction = built.Prompt
	base.ExpectedFormat = built.ExpectedFormat
	base.Context = ctxText
	base.Segments = built.Segments
	if ctxText != "" {
		hasCtx := false
		for _, seg := range base.Segments {
			if seg.ID == "context" {
				hasCtx = true
			}
		}
		if !hasCtx {
			base.Segments = append(base.Segments, PromptSegment{
				ID:          "context",
				Text:        "## Generation Context\n" + ctxText,
				Cacheable:   false,
				Description: "Per-call context (bible / threads / characters / retrieval).",
			})
		}
	}
	if len(base.Segments) == 0 {
		base.Segments = []PromptSegment{{ID: "prompt", Text: built.Prompt, Cacheable: false, Description: "Full instruction text (cache-aware builders may split this)."}}
	}
	base.ModelHint = modelHints[s.CurrentStep]
	return base, nil
}

// GetNextStep returns the instruction for the project's current step.
func GetNextStep(projectPath string) (Instruction, error) {
	s, err := store.LoadState(projectPath)
	if err != nil {
		return Instruction{}, err
	}
	return InstructionFor(s)
}

// ---- side-track plumbing ---------------------------------------------------

type sideTrackEntry struct {
	Step          domain.WorkflowStep  `json:"step"`
	ResumeStep    domain.WorkflowStep  `json:"resumeStep"`
	ResumeChapter int                  `json:"resumeChapter"`
	PendingAction domain.PendingAction `json:"pendingAction"`
}

const sideTrackFile = ".agent-recovery/side-track.json"

func saveSideTrack(s domain.AgentState, e sideTrackEntry) error {
	if err := store.SaveState(s); err != nil {
		return err
	}
	return store.WriteJSON(filepath.Join(s.ProjectPath, sideTrackFile), e)
}

func loadSideTrack(projectPath string) *sideTrackEntry {
	raw, err := os.ReadFile(filepath.Join(projectPath, sideTrackFile))
	if err != nil {
		return nil
	}
	var e sideTrackEntry
	if json.Unmarshal(raw, &e) != nil {
		return nil
	}
	return &e
}

func clearSideTrack(projectPath string) {
	_ = os.Remove(filepath.Join(projectPath, sideTrackFile))
}

func maxExistingChapter(s domain.AgentState) int {
	max := 0
	for key := range s.Files {
		var n int
		if _, err := fmt.Sscanf(key, "chapter-%d", &n); err == nil && n > max {
			max = n
		}
	}
	return max
}

// RequestSideTrackInput mirrors the TypeScript RequestSideTrackInput.
type RequestSideTrackInput struct {
	ProjectPath string
	Step        domain.WorkflowStep
	Chapter     int
	Range       *domain.Range
	Feedback    string
}

func buildPendingAction(s domain.AgentState, in RequestSideTrackInput) (domain.PendingAction, error) {
	switch in.Step {
	case domain.StepChapterReview:
		if in.Chapter == 0 {
			return domain.PendingAction{}, errors.New("chapter_review requires chapterNumber")
		}
		return domain.PendingAction{Step: domain.StepChapterReview, Mode: domain.ModeSideTrack, ChapterNumber: in.Chapter}, nil
	case domain.StepChapterRevision:
		if in.Chapter == 0 {
			return domain.PendingAction{}, errors.New("chapter_revision requires chapterNumber")
		}
		return domain.PendingAction{Step: domain.StepChapterRevision, Mode: domain.ModeSideTrack, ChapterNumber: in.Chapter, Feedback: in.Feedback}, nil
	case domain.StepCrossChapterReview:
		r := in.Range
		if r == nil {
			end := maxExistingChapter(s)
			if end == 0 {
				end = s.CurrentChapter
			}
			r = &domain.Range{Start: 1, End: end}
		}
		if r.Start < 1 || r.End < r.Start {
			return domain.PendingAction{}, errors.New("invalid range")
		}
		return domain.PendingAction{Step: domain.StepCrossChapterReview, Mode: domain.ModeSideTrack, Range: r}, nil
	}
	return domain.PendingAction{}, fmt.Errorf("unknown side-track step: %s", in.Step)
}

// RequestSideTrack switches the workflow into a side-track (review, revision,
// cross-chapter review) and returns its instruction.
func RequestSideTrack(in RequestSideTrackInput) (Instruction, error) {
	s, err := store.LoadState(in.ProjectPath)
	if err != nil {
		return Instruction{}, err
	}
	// A side-track to the step the workflow already sits on (for example
	// review_chapter while the chapter_review gate is open) would overwrite the
	// gate and resume back into the same step, so the gate never advances.
	// Re-issue the active gate instead.
	if s.CurrentStep == in.Step && (in.Step == domain.StepChapterReview || in.Step == domain.StepChapterRevision) {
		gateChapter := chapterFor(s)
		target := in.Chapter
		if target == 0 {
			target = gateChapter
		}
		if target != gateChapter {
			return Instruction{}, fmt.Errorf("%s is already pending for chapter %d; submit it before requesting chapter %d", in.Step, gateChapter, target)
		}
		return InstructionFor(s)
	}
	pending, err := buildPendingAction(s, in)
	if err != nil {
		return Instruction{}, err
	}
	next := s
	next.CurrentStep = in.Step
	next.PendingAction = &pending
	if err := saveSideTrack(next, sideTrackEntry{
		Step:          in.Step,
		ResumeStep:    s.CurrentStep,
		ResumeChapter: s.CurrentChapter,
		PendingAction: pending,
	}); err != nil {
		return Instruction{}, err
	}
	return InstructionFor(next)
}

// ---- submit ----------------------------------------------------------------

// SubmitStepResult validates and applies one step's output through its handler.
func SubmitStepResult(projectPath string, step domain.WorkflowStep, content string) (SubmitResult, error) {
	s, err := store.LoadState(projectPath)
	if err != nil {
		return SubmitResult{}, err
	}
	reject := func(msg string, recovery string) (SubmitResult, error) {
		next, err := InstructionFor(s)
		if err != nil {
			return SubmitResult{}, err
		}
		return SubmitResult{Validation: Validation{OK: false, Message: msg}, State: s, RecoveryPath: recovery, Next: &next}, nil
	}

	if s.CurrentStep != step {
		recovery, _ := store.SaveRecoveryFile(s.ProjectPath, string(step), content)
		logEvent(s.ProjectPath, map[string]any{
			"type": "submission_rejected", "level": "warn",
			"message":      fmt.Sprintf("Expected step %s, got %s", s.CurrentStep, step),
			"recoveryPath": recovery,
		})
		return reject(fmt.Sprintf("Expected step %s, got %s", s.CurrentStep, step), recovery)
	}

	handler, ok := handlers[step]
	if !ok {
		logEvent(s.ProjectPath, map[string]any{"type": "submission_rejected", "level": "warn", "message": fmt.Sprintf("Step %s accepts no submission", step)})
		return reject(fmt.Sprintf("Step %s accepts no submission", step), "")
	}

	res, herr := handler(&s, content)
	if herr != nil {
		recovery, _ := store.SaveRecoveryFile(s.ProjectPath, string(step), content)
		logEvent(s.ProjectPath, map[string]any{
			"type": "submission_error", "level": "error", "recoveryPath": recovery,
			"error": map[string]string{"message": herr.Error()},
		})
		return reject(herr.Error(), recovery)
	}

	before := s
	var next domain.AgentState
	if res.Next.Kind == nextLinear {
		next = advanceLinear(s, res.Next.NextStep, res.FileEntries, res.Next.Patch)
	} else {
		next = resumeFromSideTrack(s, res.FileEntries)
	}
	if err := store.SaveState(next); err != nil {
		return SubmitResult{}, err
	}
	logEvent(next.ProjectPath, map[string]any{
		"type": "state_transition",
		"stateTransition": map[string]any{
			"from": map[string]any{"currentStep": before.CurrentStep, "currentChapter": before.CurrentChapter},
			"to":   map[string]any{"currentStep": next.CurrentStep, "currentChapter": next.CurrentChapter},
		},
		"savedPaths": res.SavedPaths,
	})
	inst, err := InstructionFor(next)
	if err != nil {
		return SubmitResult{}, err
	}
	return SubmitResult{Validation: Validation{OK: true, Message: "Saved"}, State: next, SavedPaths: res.SavedPaths, Next: &inst}, nil
}

func advanceLinear(s domain.AgentState, nextStep domain.WorkflowStep, files map[string]string, patch func(*domain.AgentState)) domain.AgentState {
	completed := append(append([]domain.WorkflowStep{}, s.CompletedSteps...), s.CurrentStep)
	out := s
	out.PendingAction = nil
	out.CurrentStep = nextStep
	out.CompletedSteps = completed
	out.Files = mergeFiles(s.Files, files)
	if patch != nil {
		patch(&out)
	}
	return out
}

func resumeFromSideTrack(s domain.AgentState, files map[string]string) domain.AgentState {
	st := loadSideTrack(s.ProjectPath)
	clearSideTrack(s.ProjectPath)
	out := s
	if st != nil {
		out.CurrentStep = st.ResumeStep
		out.CurrentChapter = st.ResumeChapter
	}
	out.CompletedSteps = append(append([]domain.WorkflowStep{}, s.CompletedSteps...), s.CurrentStep)
	out.Files = mergeFiles(s.Files, files)
	out.PendingAction = nil
	return out
}

func mergeFiles(a, b map[string]string) map[string]string {
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// logEvent appends to .agent-logs/events.jsonl. Logging never fails the workflow.
func logEvent(projectPath string, ev map[string]any) {
	if projectPath == "" {
		return
	}
	ev["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
	if _, ok := ev["id"]; !ok {
		ev["id"] = store.NewID()
	}
	appendLine(filepath.Join(projectPath, ".agent-logs", "events.jsonl"), ev)
}
