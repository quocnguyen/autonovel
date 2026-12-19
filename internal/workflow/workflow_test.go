package workflow

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/store"
)

const metaJSON = `{"title":"Gate Novel","genre":"mystery","premise":"A premise that is long enough.","language":"en-US","style":"plain","coreCast":[{"name":"Ada","role":"protagonist","description":"detective"}]}`

const styleJSON = `{"narrativeVoice":"third person","pacing":"steady","diction":"plain","dialogueRules":["natural"],"prohibitedPatterns":["none"],"proseRhythm":{"sentenceRhythm":"s","paragraphing":"p","interiorityMode":"i","emphasisBudget":"e","antiPatterns":["a"]},"sampleParagraph":"The lamp flickered.","consistencyChecks":["voice"]}`

const archJSON = `{"full":"full plan","volumes":[{"id":"v1","title":"V1","summary":"s","order":1}],"chapters":[{"chapterNumber":1,"title":"C1","volumeId":"v1","summary":"s","requiredBeats":["beat"]}]}`

func cleanReview(n int) string {
	pass := `{"status":"pass","evidence":"ok"}`
	return `{"chapterNumber":` + itoa(n) + `,"status":"clean","acceptance":{` +
		`"requiredBeats":{"status":"pass","evidence":"beats","missingBeats":[]},` +
		`"narrativeProgress":` + pass + `,"characterProgress":` + pass + `,"foreshadowProgress":` + pass + `,` +
		`"storyBibleConsistency":` + pass + `,"proseRhythm":` + pass + `,"endingHook":` + pass + `,"repetition":` + pass + `},` +
		`"issues":[]}`
}

func itoa(n int) string { return strconv.Itoa(n) }

// seedToChapterGate runs a fresh one-chapter project to the chapter_review gate.
func seedToChapterGate(t *testing.T) string {
	t.Helper()
	return seedProject(t, 1, 1)
}

// seedProject runs a project with the given whole-book size and per-run budget
// to the chapter_review gate for chapter 1.
func seedProject(t *testing.T, planned, perRun int) string {
	t.Helper()
	root := t.TempDir()
	s, err := store.CreateProject(store.CreateProjectInput{WorkspaceRoot: root, Prompt: "a mystery", TargetChapters: 1, LengthPreset: domain.LengthShort, PlannedTotalChapters: planned, ChaptersPerRun: perRun})
	if err != nil {
		t.Fatal(err)
	}
	p := s.ProjectPath
	steps := []struct {
		step    domain.WorkflowStep
		content string
	}{
		{domain.StepNovelMetadata, metaJSON},
		{domain.StepStoryBible, "# bible\n\n## Core\nA detective named Ada investigates fog."},
		{domain.StepStyleGuide, styleJSON},
		{domain.StepArchitecture, archJSON},
		{domain.StepChapter, "# C1\n\nAda walked into the fog and found the letter."},
	}
	for _, st := range steps {
		r, err := SubmitStepResult(p, st.step, st.content)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Validation.OK {
			t.Fatalf("%s rejected: %s", st.step, r.Validation.Message)
		}
		p = r.State.ProjectPath
	}
	state, _ := store.LoadState(p)
	if state.CurrentStep != domain.StepChapterReview {
		t.Fatalf("expected chapter_review gate, got %s", state.CurrentStep)
	}
	return p
}

func TestFullLinearFlowReachesMemoryCard(t *testing.T) {
	p := seedToChapterGate(t)
	r, err := SubmitStepResult(p, domain.StepChapterReview, cleanReview(1))
	if err != nil {
		t.Fatal(err)
	}
	if !r.Validation.OK || r.State.CurrentStep != domain.StepMemoryCard {
		t.Fatalf("clean review should advance to memory_card, got ok=%v step=%s msg=%s", r.Validation.OK, r.State.CurrentStep, r.Validation.Message)
	}
}

// Regression for the bug fixed in the TypeScript version: review_chapter while
// the gate is open must not swallow the gate.
func TestSideTrackAtOpenGateDoesNotSwallowGate(t *testing.T) {
	p := seedToChapterGate(t)
	for round := 0; round < 3; round++ {
		inst, err := RequestSideTrack(RequestSideTrackInput{ProjectPath: p, Step: domain.StepChapterReview, Chapter: 1})
		if err != nil {
			t.Fatal(err)
		}
		if inst.CurrentStep != domain.StepChapterReview {
			t.Fatalf("instruction step = %s", inst.CurrentStep)
		}
		r, err := SubmitStepResult(p, domain.StepChapterReview, cleanReview(1))
		if err != nil {
			t.Fatal(err)
		}
		if !r.Validation.OK {
			t.Fatal(r.Validation.Message)
		}
	}
	state, _ := store.LoadState(p)
	if state.CurrentStep != domain.StepMemoryCard {
		t.Fatalf("state after repeated review_chapter = %s, want memory_card", state.CurrentStep)
	}
	if _, err := os.Stat(filepath.Join(p, sideTrackFile)); err == nil {
		t.Fatal("side-track file should not exist")
	}
}

func TestSideTrackForDifferentChapterIsRejected(t *testing.T) {
	p := seedToChapterGate(t)
	_, err := RequestSideTrack(RequestSideTrackInput{ProjectPath: p, Step: domain.StepChapterReview, Chapter: 2})
	if err == nil || !strings.Contains(err.Error(), "already pending for chapter 1") {
		t.Fatalf("err = %v", err)
	}
	state, _ := store.LoadState(p)
	if state.PendingAction == nil || state.PendingAction.Mode != domain.ModeGate {
		t.Fatalf("gate lost: %+v", state.PendingAction)
	}
}

func TestWrongStepIsRejectedWithRecovery(t *testing.T) {
	p := seedToChapterGate(t)
	r, err := SubmitStepResult(p, domain.StepStoryBible, "# x")
	if err != nil {
		t.Fatal(err)
	}
	if r.Validation.OK || r.RecoveryPath == "" {
		t.Fatalf("expected rejection with recovery file, got %+v", r.Validation)
	}
	if _, err := os.Stat(r.RecoveryPath); err != nil {
		t.Fatalf("recovery file missing: %v", err)
	}
}

func TestRedoChapterRemovesFilesAndRegenerates(t *testing.T) {
	p := seedToChapterGate(t)
	if _, err := RedoStep(p, domain.StepChapter, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p, "chapters", "001.md")); !os.IsNotExist(err) {
		t.Fatal("chapter file should be removed by redo")
	}
	state, _ := store.LoadState(p)
	if state.CurrentStep != domain.StepChapter {
		t.Fatalf("step after redo = %s", state.CurrentStep)
	}
	r, err := SubmitStepResult(p, domain.StepChapter, "# C1\n\nNew text.")
	if err != nil || !r.Validation.OK {
		t.Fatalf("resubmit failed: %v %+v", err, r.Validation)
	}
}

func TestForceAdvanceLeavesGate(t *testing.T) {
	p := seedToChapterGate(t)
	r, err := ForceAdvance(p, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.CurrentStep != domain.StepMemoryCard || len(r.ForceAdvanced) != 1 || r.ForceAdvanced[0] != 1 {
		t.Fatalf("force advance result = %+v", r)
	}
}

func TestAgentEventsAreRecorded(t *testing.T) {
	p := seedToChapterGate(t)
	events, err := ReadAgentEvents(p, 50, "state_transition")
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("expected state_transition events")
	}
}

func TestPathSafety(t *testing.T) {
	if err := CheckPathSafety("/etc/novels", PathPolicy{Home: "/Users/x"}); err == nil {
		t.Fatal("system path must be refused")
	}
	if err := CheckPathSafety("/Users/x/novels", PathPolicy{Home: "/Users/x"}); err != nil {
		t.Fatalf("home path refused: %v", err)
	}
	if err := CheckPathSafety("/Users/x/other", PathPolicy{Home: "/Users/x", Strict: true, Workspace: "/Users/x/novels"}); err == nil {
		t.Fatal("strict mode must refuse paths outside workspace")
	}
}
