package workflow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/retrieval"
	"github.com/quocnguyen/autonovel/internal/store"
)

// ---- redo_step -------------------------------------------------------------

// RedoStepResult reports what was removed and where the workflow now stands.
type RedoStepResult struct {
	Removed        []string            `json:"removed"`
	CurrentStep    domain.WorkflowStep `json:"currentStep"`
	CurrentChapter int                 `json:"currentChapter"`
}

var stepFileKeys = map[domain.WorkflowStep][]string{
	domain.StepNovelMetadata:    {"novel"},
	domain.StepStoryBible:       {"storyBible"},
	domain.StepStyleGuide:       {"styleGuide"},
	domain.StepArchitecture:     {"architecture"},
	domain.StepContinuityReview: {"continuityReview"},
}

var stepFilePaths = map[domain.WorkflowStep][]string{
	domain.StepNovelMetadata: {"novel.json"},
	domain.StepStoryBible:    {"story-bible.md"},
	domain.StepStyleGuide:    {"style-guide.json"},
	domain.StepArchitecture:  {"architecture/full.md", "architecture/volumes.json", "architecture/chapters.json"},
}

func tryRemove(path string) bool { return os.Remove(path) == nil }

// RedoStep rolls the workflow back so a step can be regenerated.
func RedoStep(projectPath string, step domain.WorkflowStep, chapter int) (RedoStepResult, error) {
	s, err := store.LoadState(projectPath)
	if err != nil {
		return RedoStepResult{}, err
	}
	var removed []string
	switch step {
	case domain.StepChapter, domain.StepMemoryCard:
		if chapter == 0 {
			chapter = s.CurrentChapter
		}
		if step == domain.StepMemoryCard {
			rel := store.MemoryPath(chapter)
			if tryRemove(filepath.Join(s.ProjectPath, rel)) {
				removed = append(removed, rel)
			}
			delete(s.Files, fmt.Sprintf("memory-%d", chapter))
		} else {
			cRel := store.ChapterPath(chapter)
			if tryRemove(filepath.Join(s.ProjectPath, cRel)) {
				removed = append(removed, cRel)
			}
			mRel := store.MemoryPath(chapter)
			if tryRemove(filepath.Join(s.ProjectPath, mRel)) {
				removed = append(removed, mRel)
			}
			delete(s.Files, fmt.Sprintf("chapter-%d", chapter))
			delete(s.Files, fmt.Sprintf("memory-%d", chapter))
			if err := retrieval.RemoveChapter(s.ProjectPath, chapter); err != nil {
				return RedoStepResult{}, err
			}
			if err := retrieval.RemoveMemoryCard(s.ProjectPath, chapter); err != nil {
				return RedoStepResult{}, err
			}
		}
		s.CurrentChapter = chapter
		s.CurrentStep = step
		s.PendingAction = nil
	case domain.StepNovelMetadata, domain.StepStoryBible, domain.StepStyleGuide, domain.StepArchitecture, domain.StepContinuityReview:
		for _, p := range stepFilePaths[step] {
			if tryRemove(filepath.Join(s.ProjectPath, p)) {
				removed = append(removed, p)
			}
		}
		for _, k := range stepFileKeys[step] {
			delete(s.Files, k)
		}
		s.CurrentStep = step
		s.PendingAction = nil
		if step == domain.StepNovelMetadata {
			s.CurrentChapter = 1
		}
	default:
		return RedoStepResult{}, fmt.Errorf("redo_step does not support step: %s", step)
	}

	if idx := lastIndexOfStep(s.CompletedSteps, step); idx >= 0 {
		s.CompletedSteps = s.CompletedSteps[:idx]
	}
	if err := store.SaveState(s); err != nil {
		return RedoStepResult{}, err
	}
	return RedoStepResult{Removed: removed, CurrentStep: s.CurrentStep, CurrentChapter: s.CurrentChapter}, nil
}

func lastIndexOfStep(steps []domain.WorkflowStep, step domain.WorkflowStep) int {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i] == step {
			return i
		}
	}
	return -1
}

// ---- force_advance ---------------------------------------------------------

// ForceAdvanceResult reports the state after a forced exit from a review gate.
type ForceAdvanceResult struct {
	CurrentStep    domain.WorkflowStep `json:"currentStep"`
	CurrentChapter int                 `json:"currentChapter"`
	ForceAdvanced  []int               `json:"forceAdvanced"`
}

// ForceAdvance leaves a stuck chapter_review/chapter_revision gate for memory_card.
func ForceAdvance(projectPath string, chapter int) (ForceAdvanceResult, error) {
	s, err := store.LoadState(projectPath)
	if err != nil {
		return ForceAdvanceResult{}, err
	}
	target := chapter
	if target == 0 && s.PendingAction != nil {
		target = s.PendingAction.ChapterNumber
	}
	if target == 0 {
		target = s.CurrentChapter
	}
	delete(s.RevisionCounts, target)
	s.CurrentStep = domain.StepMemoryCard
	s.CurrentChapter = target
	s.PendingAction = nil
	s.ForceAdvanced = appendUniqueInt(s.ForceAdvanced, target)
	if err := store.SaveState(s); err != nil {
		return ForceAdvanceResult{}, err
	}
	return ForceAdvanceResult{CurrentStep: s.CurrentStep, CurrentChapter: s.CurrentChapter, ForceAdvanced: s.ForceAdvanced}, nil
}

// ---- delete_chapter --------------------------------------------------------

// DeleteChapterResult lists removed files and the adjusted position.
type DeleteChapterResult struct {
	Removed           []string            `json:"removed"`
	NewCurrentChapter int                 `json:"newCurrentChapter"`
	NewCurrentStep    domain.WorkflowStep `json:"newCurrentStep"`
}

// DeleteChapter removes a chapter, its memory card, versions and review.
func DeleteChapter(projectPath string, n int) (DeleteChapterResult, error) {
	if n < 1 {
		return DeleteChapterResult{}, errors.New("chapterNumber must be >= 1")
	}
	s, err := store.LoadState(projectPath)
	if err != nil {
		return DeleteChapterResult{}, err
	}
	var removed []string
	cRel := store.ChapterPath(n)
	if tryRemove(filepath.Join(s.ProjectPath, cRel)) {
		removed = append(removed, cRel)
	}
	mRel := store.MemoryPath(n)
	if tryRemove(filepath.Join(s.ProjectPath, mRel)) {
		removed = append(removed, mRel)
	}
	versionsDir := filepath.Join(s.ProjectPath, "chapters/.versions")
	prefix := strings.TrimSuffix(store.ChapterFileName(n), ".md") + "."
	if entries, err := os.ReadDir(versionsDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), prefix) {
				full := filepath.Join(versionsDir, e.Name())
				if os.Remove(full) == nil {
					removed = append(removed, full)
				}
			}
		}
	}
	reviewRel := filepath.Join("reviews/chapter", store.ChapterReviewFileName(n))
	if tryRemove(filepath.Join(s.ProjectPath, reviewRel)) {
		removed = append(removed, reviewRel)
	}

	delete(s.Files, fmt.Sprintf("chapter-%d", n))
	delete(s.Files, fmt.Sprintf("memory-%d", n))
	delete(s.Files, fmt.Sprintf("review-chapter-%d", n))
	if err := retrieval.RemoveChapter(s.ProjectPath, n); err != nil {
		return DeleteChapterResult{}, err
	}
	if err := retrieval.RemoveMemoryCard(s.ProjectPath, n); err != nil {
		return DeleteChapterResult{}, err
	}

	newChapter, newStep := s.CurrentChapter, s.CurrentStep
	switch {
	case s.CurrentChapter > n:
		newChapter, newStep = n, domain.StepChapter
	case s.CurrentChapter == n+1 && (s.CurrentStep == domain.StepChapter || s.CurrentStep == domain.StepMemoryCard):
		newChapter, newStep = n, domain.StepChapter
	}
	s.CurrentChapter, s.CurrentStep, s.PendingAction = newChapter, newStep, nil
	if err := store.SaveState(s); err != nil {
		return DeleteChapterResult{}, err
	}
	return DeleteChapterResult{Removed: removed, NewCurrentChapter: newChapter, NewCurrentStep: newStep}, nil
}

// ---- fork_project ----------------------------------------------------------

var labelCleaner = regexp.MustCompile(`[^a-z0-9-]+`)

// ForkProject copies a project directory under a new name with a new id.
func ForkProject(sourcePath, label string) (string, string, error) {
	src, err := filepath.Abs(sourcePath)
	if err != nil {
		return "", "", err
	}
	s, err := store.LoadState(src)
	if err != nil {
		return "", "", err
	}
	if label == "" {
		label = "fork"
	}
	clean := strings.Trim(labelCleaner.ReplaceAllString(strings.ToLower(label), "-"), "-")
	if clean == "" {
		clean = "fork"
	}
	target := filepath.Join(filepath.Dir(src), fmt.Sprintf("%s-%s-%s", filepath.Base(src), clean, randSuffix()))
	if err := copyTree(src, target); err != nil {
		return "", "", err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	s.ProjectID = store.NewID()
	s.ProjectPath = target
	s.CreatedAt, s.UpdatedAt = now, now
	if err := store.SaveState(s); err != nil {
		return "", "", err
	}
	return target, s.ProjectID, nil
}

// ---- continue_novel_project ------------------------------------------------

// ContinueResult describes the project after resuming a paused run.
type ContinueResult struct {
	CurrentStep     domain.WorkflowStep `json:"currentStep"`
	CurrentChapter  int                 `json:"currentChapter"`
	ChaptersPerRun  int                 `json:"chaptersPerRun"`
	RunStartChapter int                 `json:"runStartChapter"`
	AlreadyAtEnd    bool                `json:"alreadyAtEnd"`
}

// ContinueProject resumes a project paused at the per-run budget.
func ContinueProject(projectPath string, chaptersPerRun int) (ContinueResult, error) {
	s, err := store.LoadState(projectPath)
	if err != nil {
		return ContinueResult{}, err
	}
	total := s.PlannedTotalChapters
	if total == 0 {
		total = s.TargetChapters
	}
	if s.CurrentChapter > total {
		perRun := 1
		if s.ChaptersPerRun != nil {
			perRun = *s.ChaptersPerRun
		}
		runStart := s.CurrentChapter
		if s.RunStartChapter != nil {
			runStart = *s.RunStartChapter
		}
		return ContinueResult{CurrentStep: s.CurrentStep, CurrentChapter: s.CurrentChapter, ChaptersPerRun: perRun, RunStartChapter: runStart, AlreadyAtEnd: true}, nil
	}
	budget := max(1, chaptersPerRun)
	if chaptersPerRun == 0 {
		budget = 1
	}
	plannedMax := maxPlannedChapter(s.ProjectPath)
	next := domain.StepChapter
	if s.CurrentChapter > plannedMax {
		next = domain.StepArchitectureExtension
	}
	runStart := s.CurrentChapter
	s.CurrentStep = next
	s.ChaptersPerRun = &budget
	s.RunStartChapter = &runStart
	s.PendingAction = nil
	if err := store.SaveState(s); err != nil {
		return ContinueResult{}, err
	}
	return ContinueResult{CurrentStep: s.CurrentStep, CurrentChapter: s.CurrentChapter, ChaptersPerRun: budget, RunStartChapter: runStart}, nil
}

// ---- amend ----------------------------------------------------------------

// AmendMetadataInput carries an optional full replacement or field-level patch.
type AmendMetadataInput struct {
	ProjectPath string
	Content     string
	Title       *string
	Genre       *string
	Premise     *string
	Language    *string
	Style       *string
	CoreCast    *[]domain.CoreCastMember
}

// AmendMetadataResult reports the (possibly renamed) project location.
type AmendMetadataResult struct {
	OldProjectPath string `json:"oldProjectPath"`
	ProjectPath    string `json:"projectPath"`
	Renamed        bool   `json:"renamed"`
	SavedPath      string `json:"savedPath"`
}

// AmendNovelMetadata updates novel.json and renames the project to match the title.
func AmendNovelMetadata(in AmendMetadataInput) (AmendMetadataResult, error) {
	s, err := store.LoadState(in.ProjectPath)
	if err != nil {
		return AmendMetadataResult{}, err
	}
	var base domain.NovelMetadata
	if in.Content != "" {
		base, err = domain.ParseNovelMetadata(in.Content)
	} else {
		base, err = store.LoadNovelMetadata(s.ProjectPath)
	}
	if err != nil {
		return AmendMetadataResult{}, err
	}
	patched := in.Content == ""
	apply := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
			patched = true
		}
	}
	apply(&base.Title, in.Title)
	apply(&base.Genre, in.Genre)
	apply(&base.Premise, in.Premise)
	apply(&base.Language, in.Language)
	apply(&base.Style, in.Style)
	if in.CoreCast != nil {
		base.CoreCast = *in.CoreCast
		patched = true
	}
	if in.Content == "" && !patched {
		return AmendMetadataResult{}, errors.New("amend_novel_metadata requires content or at least one metadata field to update")
	}
	meta, err := domain.ParseNovelMetadata(mustJSON(base))
	if err != nil {
		return AmendMetadataResult{}, err
	}
	old := s.ProjectPath
	if _, err := store.SaveJSONFile(old, "novel.json", meta); err != nil {
		return AmendMetadataResult{}, err
	}
	newPath, err := store.RenameProjectForTitle(old, meta.Title)
	if err != nil {
		return AmendMetadataResult{}, err
	}
	s.ProjectPath = newPath
	s.CompletedSteps = append(append([]domain.WorkflowStep{}, s.CompletedSteps...), domain.StepNovelMetadataAmend)
	if s.Files == nil {
		s.Files = map[string]string{}
	}
	s.Files["novel"] = "novel.json"
	if err := store.SaveState(s); err != nil {
		return AmendMetadataResult{}, err
	}
	return AmendMetadataResult{OldProjectPath: old, ProjectPath: newPath, Renamed: newPath != old,
		SavedPath: filepath.Join(newPath, "novel.json")}, nil
}

// AmendStoryBibleResult reports the archive and new bible location.
type AmendStoryBibleResult struct {
	ArchivedPath string `json:"archivedPath,omitempty"`
	BibleVersion int    `json:"bibleVersion"`
	SavedPath    string `json:"savedPath"`
}

// AmendStoryBible archives the current bible, writes the new one and reindexes it.
func AmendStoryBible(projectPath, content string) (AmendStoryBibleResult, error) {
	if strings.TrimSpace(content) == "" {
		return AmendStoryBibleResult{}, errors.New("amended story bible content is empty")
	}
	s, err := store.LoadState(projectPath)
	if err != nil {
		return AmendStoryBibleResult{}, err
	}
	archived, err := store.ArchiveFile(s.ProjectPath, "story-bible.md",
		filepath.Join("story-bible-versions", store.StoryBibleVersionFileName(time.Now().UTC().Format(time.RFC3339Nano))))
	if err != nil {
		return AmendStoryBibleResult{}, err
	}
	saved, err := store.SaveMarkdownFile(s.ProjectPath, "story-bible.md", content)
	if err != nil {
		return AmendStoryBibleResult{}, err
	}
	if err := retrieval.IndexStoryBible(s.ProjectPath, content); err != nil {
		return AmendStoryBibleResult{}, err
	}
	version := 1
	for _, c := range s.CompletedSteps {
		if c == domain.StepStoryBibleAmend {
			version++
		}
	}
	s.CompletedSteps = append(append([]domain.WorkflowStep{}, s.CompletedSteps...), domain.StepStoryBibleAmend)
	s.Files["storyBible"] = "story-bible.md"
	if err := store.SaveState(s); err != nil {
		return AmendStoryBibleResult{}, err
	}
	return AmendStoryBibleResult{ArchivedPath: archived, BibleVersion: version, SavedPath: saved}, nil
}
