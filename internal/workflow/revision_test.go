package workflow

import (
	"testing"

	"github.com/quocnguyen/autonovel/internal/domain"
)

// failingReview is a review with one failed check and a matching issue.
func failingReview(n int) string {
	pass := `{"status":"pass","evidence":"ok"}`
	fail := `{"status":"fail","evidence":"hook is weak"}`
	return `{"chapterNumber":` + itoa(n) + `,"status":"issues_found","acceptance":{` +
		`"requiredBeats":{"status":"pass","evidence":"beats","missingBeats":[]},` +
		`"narrativeProgress":` + pass + `,"characterProgress":` + pass + `,"foreshadowProgress":` + pass + `,` +
		`"storyBibleConsistency":` + pass + `,"proseRhythm":` + pass + `,"endingHook":` + fail + `,"repetition":` + pass + `},` +
		`"issues":[{"severity":"medium","category":"hook","description":"weak hook","evidence":"last line","suggestion":"sharpen it"}]}`
}

// The chapter_review -> chapter_revision loop is capped at MAX_REVISION_ROUNDS
// (3). The fourth failing review force-advances to memory_card and records the
// chapter in forceAdvanced.
func TestRevisionLoopCapsAndForceAdvances(t *testing.T) {
	p := seedToChapterGate(t)
	for round := 1; round <= maxRevisionRounds; round++ {
		r, err := SubmitStepResult(p, domain.StepChapterReview, failingReview(1))
		if err != nil || !r.Validation.OK {
			t.Fatalf("round %d review: %v %+v", round, err, r.Validation)
		}
		if r.State.CurrentStep != domain.StepChapterRevision {
			t.Fatalf("round %d: step = %s, want chapter_revision", round, r.State.CurrentStep)
		}
		if got := r.State.RevisionCounts[1]; got != round {
			t.Fatalf("round %d: revision count = %d", round, got)
		}
		rev, err := SubmitStepResult(p, domain.StepChapterRevision, "# C1\n\nRevised text "+itoa(round)+".")
		if err != nil || !rev.Validation.OK {
			t.Fatalf("round %d revision: %v %+v", round, err, rev.Validation)
		}
		if rev.State.CurrentStep != domain.StepChapterReview {
			t.Fatalf("round %d: after revision step = %s", round, rev.State.CurrentStep)
		}
		p = rev.State.ProjectPath
	}

	final, err := SubmitStepResult(p, domain.StepChapterReview, failingReview(1))
	if err != nil || !final.Validation.OK {
		t.Fatalf("final review: %v %+v", err, final.Validation)
	}
	if final.State.CurrentStep != domain.StepMemoryCard {
		t.Fatalf("after cap: step = %s, want memory_card", final.State.CurrentStep)
	}
	if len(final.State.ForceAdvanced) != 1 || final.State.ForceAdvanced[0] != 1 {
		t.Fatalf("forceAdvanced = %v, want [1]", final.State.ForceAdvanced)
	}
	if _, ok := final.State.RevisionCounts[1]; ok {
		t.Fatal("revision counter should be cleared after force-advance")
	}
}

// A 2-chapter book with a budget of 1 chapter pauses at complete after
// chapter 1. continue_novel_project resumes with a fresh budget; chapter 2 is
// not yet planned, so the resume goes to architecture_extension.
func TestRunBudgetPausesAndContinueResumes(t *testing.T) {
	p := seedProject(t, 2, 1)
	r, err := SubmitStepResult(p, domain.StepChapterReview, cleanReview(1))
	if err != nil || !r.Validation.OK {
		t.Fatalf("review: %v %+v", err, r.Validation)
	}
	m, err := SubmitStepResult(r.State.ProjectPath, domain.StepMemoryCard,
		`{"summary":"s","keyEvents":[],"entities":[],"facts":[],"stateChanges":[],"openThreads":[]}`)
	if err != nil || !m.Validation.OK {
		t.Fatalf("memory card: %v %+v", err, m.Validation)
	}
	if m.State.CurrentStep != domain.StepComplete {
		t.Fatalf("after chapter 1 with budget 1: step = %s, want complete", m.State.CurrentStep)
	}

	cont, err := ContinueProject(m.State.ProjectPath, 2)
	if err != nil {
		t.Fatal(err)
	}
	if cont.AlreadyAtEnd || cont.ChaptersPerRun != 2 || cont.RunStartChapter != 2 {
		t.Fatalf("continue result = %+v", cont)
	}
	if cont.CurrentStep != domain.StepArchitectureExtension {
		t.Fatalf("continue step = %s, want architecture_extension", cont.CurrentStep)
	}
}
