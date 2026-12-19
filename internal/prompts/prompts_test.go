package prompts

import (
	"strings"
	"testing"

	"github.com/quocnguyen/autonovel/internal/domain"
)

func state(step domain.WorkflowStep, preset domain.NovelLengthPreset) domain.AgentState {
	return domain.AgentState{
		InitialPrompt:        "a sea story",
		CurrentStep:          step,
		CurrentChapter:       3,
		TargetChapters:       5,
		PlannedTotalChapters: 12,
		LengthPreset:         preset,
	}
}

func TestChapterPromptIsSegmentedAndCacheable(t *testing.T) {
	b := BuildPrompt(Input{State: state(domain.StepChapter, domain.LengthShort), Context: "ctx"})
	if len(b.Segments) != 2 || !b.Segments[0].Cacheable || b.Segments[1].Cacheable {
		t.Fatalf("segments = %+v", b.Segments)
	}
	if !strings.Contains(b.Prompt, "Forbidden AI Tics") {
		t.Fatal("chapter prompt lost the AI-tic rules")
	}
	if !strings.Contains(b.Prompt, "Generation Context\nctx") {
		t.Fatal("context not appended")
	}
}

func TestBacktickPlaceholdersAreExpanded(t *testing.T) {
	b := BuildPrompt(Input{State: state(domain.StepChapterRevision, domain.LengthShort)})
	if strings.Contains(b.Prompt, "§") {
		t.Fatal("unexpanded § placeholder in prompt")
	}
	if !strings.Contains(b.Prompt, "# Chapter Title`") {
		t.Fatal("revision prompt missing backticked H1 example")
	}
}

func TestLongPresetArchitectureIsOpenEnded(t *testing.T) {
	b := BuildPrompt(Input{State: state(domain.StepArchitecture, domain.LengthLong)})
	if !strings.Contains(b.Prompt, "open-ended") {
		t.Fatal("long preset should describe an open-ended serial")
	}
}

func TestExtensionStartsAtCurrentChapter(t *testing.T) {
	b := BuildPrompt(Input{State: state(domain.StepArchitectureExtension, domain.LengthShort)})
	if !strings.Contains(b.Prompt, "Start at chapter 3.") {
		t.Fatalf("extension prompt does not start at chapter 3:\n%s", b.Prompt[:200])
	}
}
