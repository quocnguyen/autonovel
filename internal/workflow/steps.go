package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/retrieval"
	"github.com/quocnguyen/autonovel/internal/store"
)

const (
	nextLinear          = 0
	nextSideTrackReturn = 1
)

// Next says where the workflow goes after a handler succeeds.
type Next struct {
	Kind     int
	NextStep domain.WorkflowStep
	Patch    func(*domain.AgentState)
}

// StepResult is what a handler returns.
type StepResult struct {
	SavedPaths  []string
	FileEntries map[string]string
	Next        Next
}

type handlerFunc func(s *domain.AgentState, content string) (StepResult, error)

var handlers map[domain.WorkflowStep]handlerFunc

func init() {
	handlers = map[domain.WorkflowStep]handlerFunc{
		domain.StepNovelMetadata:         novelMetadataHandler,
		domain.StepStoryBible:            storyBibleHandler,
		domain.StepStyleGuide:            styleGuideHandler,
		domain.StepArchitecture:          architectureHandler,
		domain.StepArchitectureExtension: architectureExtensionHandler,
		domain.StepChapter:               chapterHandler,
		domain.StepMemoryCard:            memoryCardHandler,
		domain.StepContinuityReview:      continuityReviewHandler,
		domain.StepChapterReview:         chapterReviewHandler,
		domain.StepChapterRevision:       chapterRevisionHandler,
		domain.StepCrossChapterReview:    crossChapterReviewHandler,
	}
}

func requireNonEmpty(content, label string) error {
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("%s is empty", label)
	}
	return nil
}

func linear(next domain.WorkflowStep) Next { return Next{Kind: nextLinear, NextStep: next} }

func setPending(pa domain.PendingAction) func(*domain.AgentState) {
	return func(s *domain.AgentState) { s.PendingAction = &pa }
}

// ---- novel_metadata --------------------------------------------------------

func novelMetadataHandler(s *domain.AgentState, content string) (StepResult, error) {
	meta, err := domain.ParseNovelMetadata(content)
	if err != nil {
		return StepResult{}, err
	}
	path, err := store.SaveJSONFile(s.ProjectPath, "novel.json", meta)
	if err != nil {
		return StepResult{}, err
	}
	if err := store.InitializeCharacterStates(s.ProjectPath, meta.CoreCast); err != nil {
		return StepResult{}, err
	}
	saved := []string{path, filepath.Join(s.ProjectPath, "characters.json")}
	newPath, err := store.RenameProjectForTitle(s.ProjectPath, meta.Title)
	if err != nil {
		return StepResult{}, err
	}
	if newPath != s.ProjectPath {
		saved = []string{filepath.Join(newPath, "novel.json"), filepath.Join(newPath, "characters.json")}
	}
	return StepResult{
		SavedPaths:  saved,
		FileEntries: map[string]string{"novel": "novel.json", "characters": "characters.json"},
		Next: Next{Kind: nextLinear, NextStep: domain.StepStoryBible, Patch: func(st *domain.AgentState) {
			st.ProjectPath = newPath
		}},
	}, nil
}

// ---- story_bible -----------------------------------------------------------

func storyBibleHandler(s *domain.AgentState, content string) (StepResult, error) {
	if err := requireNonEmpty(content, "Story bible Markdown"); err != nil {
		return StepResult{}, err
	}
	path, err := store.SaveMarkdownFile(s.ProjectPath, "story-bible.md", content)
	if err != nil {
		return StepResult{}, err
	}
	if err := retrieval.IndexStoryBible(s.ProjectPath, content); err != nil {
		return StepResult{}, err
	}
	return StepResult{
		SavedPaths:  []string{path},
		FileEntries: map[string]string{"storyBible": "story-bible.md"},
		Next:        linear(domain.StepStyleGuide),
	}, nil
}

// ---- style_guide -----------------------------------------------------------

func styleGuideHandler(s *domain.AgentState, content string) (StepResult, error) {
	sg, err := domain.ParseStyleGuide(content)
	if err != nil {
		return StepResult{}, err
	}
	path, err := store.SaveJSONFile(s.ProjectPath, "style-guide.json", sg)
	if err != nil {
		return StepResult{}, err
	}
	return StepResult{
		SavedPaths:  []string{path},
		FileEntries: map[string]string{"styleGuide": "style-guide.json"},
		Next:        linear(domain.StepArchitecture),
	}, nil
}

// ---- architecture ----------------------------------------------------------

func architectureHandler(s *domain.AgentState, content string) (StepResult, error) {
	var p domain.ArchitecturePayload
	if err := decodeStrict(content, &p); err != nil {
		return StepResult{}, err
	}
	if err := validateArchitecture(p); err != nil {
		return StepResult{}, err
	}
	saved := []string{}
	for _, f := range []struct {
		rel string
		v   any
	}{
		{"architecture/volumes.json", p.Volumes},
		{"architecture/chapters.json", p.Chapters},
	} {
		path, err := store.SaveJSONFile(s.ProjectPath, f.rel, f.v)
		if err != nil {
			return StepResult{}, err
		}
		saved = append(saved, path)
	}
	path, err := store.SaveMarkdownFile(s.ProjectPath, "architecture/full.md", p.Full)
	if err != nil {
		return StepResult{}, err
	}
	saved = append([]string{path}, saved...)
	entries := map[string]string{"architecture": "architecture/chapters.json"}
	if p.VolumePacing != nil {
		path, err := store.SaveJSONFile(s.ProjectPath, "architecture/volume-pacing.json", p.VolumePacing)
		if err != nil {
			return StepResult{}, err
		}
		saved = append(saved, path)
		entries["volumePacing"] = "architecture/volume-pacing.json"
	}
	return StepResult{SavedPaths: saved, FileEntries: entries, Next: linear(domain.StepChapter)}, nil
}

func validateArchitecture(p domain.ArchitecturePayload) error {
	var problems []string
	if strings.TrimSpace(p.Full) == "" {
		problems = append(problems, "full: must be a non-empty string")
	}
	if len(p.Volumes) == 0 {
		problems = append(problems, "volumes: must contain at least one volume")
	}
	for i, v := range p.Volumes {
		if v.ID == "" || v.Title == "" || v.Summary == "" || v.Order < 1 {
			problems = append(problems, fmt.Sprintf("volumes[%d]: id, title, summary required and order must be a positive integer", i))
		}
	}
	if len(p.Chapters) == 0 {
		problems = append(problems, "chapters: must contain at least one chapter")
	}
	for i, c := range p.Chapters {
		if err := validateChapterArch(c); err != nil {
			problems = append(problems, fmt.Sprintf("chapters[%d]: %s", i, err))
		}
	}
	if len(problems) > 0 {
		return &domain.ValidationError{Problems: problems}
	}
	return nil
}

func validateChapterArch(c domain.ChapterArchitecture) error {
	if c.ChapterNumber < 1 {
		return errors.New("chapterNumber must be a positive integer")
	}
	if c.Title == "" || c.Summary == "" || c.VolumeID == "" {
		return errors.New("title, summary and volumeId are required")
	}
	if len(c.RequiredBeats) == 0 {
		return errors.New("requiredBeats must contain at least one beat")
	}
	for _, b := range c.RequiredBeats {
		if strings.TrimSpace(b) == "" {
			return errors.New("requiredBeats must not contain empty strings")
		}
	}
	return nil
}

func decodeStrict(content string, v any) error {
	if err := json.Unmarshal([]byte(content), v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

// ---- architecture_extension -----------------------------------------------

func readArray[T any](projectPath, rel string) []T { return store.ReadJSONArray[T](projectPath, rel) }

func assertContiguousExtension(s *domain.AgentState, existing, next []domain.ChapterArchitecture) error {
	total := s.PlannedTotalChapters
	if total == 0 {
		total = s.TargetChapters
	}
	existingNums := map[int]bool{}
	for _, c := range existing {
		existingNums[c.ChapterNumber] = true
	}
	for i, c := range next {
		expected := s.CurrentChapter + i
		if c.ChapterNumber != expected {
			return fmt.Errorf("architecture_extension chapters must start at chapter %d and be contiguous; expected %d, got %d", s.CurrentChapter, expected, c.ChapterNumber)
		}
		if c.ChapterNumber > total {
			return fmt.Errorf("architecture_extension chapter %d exceeds plannedTotalChapters %d", c.ChapterNumber, total)
		}
		if existingNums[c.ChapterNumber] {
			return fmt.Errorf("architecture_extension cannot overwrite existing chapter architecture %d", c.ChapterNumber)
		}
	}
	return nil
}

type pacingPattern struct {
	label   string
	pattern string
}

// Patterns are case-insensitive regexes, matching the TypeScript source.
var pacingOverloadPatterns = []pacingPattern{
	{"major truth reveal", `(?i)真相|揭示|揭露|reveals?|truth|core secret`},
	{"major power jump", `(?i)连破|连续突破|突破[^。.!?]{0,24}(层|境|级)|breakthrough|power jump`},
	{"major battle", `(?i)大战|决战|激战|围攻|boss|showdown|all-out fight`},
	{"core payoff", `(?i)回收|解开|解封|payoff|resolved|unlock`},
	{"new arc launch", `(?i)新地图|北极|冰原|new region|new arc|next arc`},
	{"top antagonist escalation", `(?i)殿主亲至|最终反派|堂主|宗主|final villain|chief antagonist`},
}

func assertPacingGuardrails(s *domain.AgentState, next []domain.ChapterArchitecture) error {
	total := s.PlannedTotalChapters
	if total == 0 {
		total = s.TargetChapters
	}
	for _, c := range next {
		if c.ChapterNumber >= total {
			continue
		}
		text := c.Title + "\n" + c.Summary + "\n" + strings.Join(c.RequiredBeats, "\n")
		var hits []string
		for _, p := range pacingOverloadPatterns {
			if reMatch(p.pattern, text) {
				hits = append(hits, p.label)
			}
		}
		if len(hits) >= 4 {
			return fmt.Errorf("architecture_extension chapter %d is overloaded for a non-final chapter: %s. Split major reveals, payoffs, power jumps, battles, and new-arc launches across multiple chapters.", c.ChapterNumber, strings.Join(hits, ", "))
		}
	}
	return nil
}

func architectureExtensionHandler(s *domain.AgentState, content string) (StepResult, error) {
	var p domain.ArchitectureExtensionPayload
	if err := decodeStrict(content, &p); err != nil {
		return StepResult{}, err
	}
	if len(p.Chapters) == 0 {
		return StepResult{}, errors.New("chapters: must contain at least one chapter")
	}
	for i, c := range p.Chapters {
		if err := validateChapterArch(c); err != nil {
			return StepResult{}, fmt.Errorf("chapters[%d]: %s", i, err)
		}
	}
	existingChapters := readArray[domain.ChapterArchitecture](s.ProjectPath, "architecture/chapters.json")
	if err := assertContiguousExtension(s, existingChapters, p.Chapters); err != nil {
		return StepResult{}, err
	}
	if err := assertPacingGuardrails(s, p.Chapters); err != nil {
		return StepResult{}, err
	}

	chapters := append(append([]domain.ChapterArchitecture{}, existingChapters...), p.Chapters...)
	sortBy(chapters, func(a, b domain.ChapterArchitecture) bool { return a.ChapterNumber < b.ChapterNumber })

	existingVolumes := readArray[domain.VolumeArchitecture](s.ProjectPath, "architecture/volumes.json")
	volumes := mergeByKey(existingVolumes, p.Volumes, func(v domain.VolumeArchitecture) string { return v.ID })
	sortBy(volumes, func(a, b domain.VolumeArchitecture) bool { return a.Order < b.Order })

	existingPacing := readArray[domain.VolumePacingBoard](s.ProjectPath, "architecture/volume-pacing.json")
	pacing := mergeByKey(existingPacing, p.VolumePacing, func(b domain.VolumePacingBoard) string { return b.VolumeID })

	var saved []string
	for _, f := range []struct {
		rel string
		v   any
	}{{"architecture/chapters.json", chapters}, {"architecture/volumes.json", volumes}} {
		path, err := store.SaveJSONFile(s.ProjectPath, f.rel, f.v)
		if err != nil {
			return StepResult{}, err
		}
		saved = append(saved, path)
	}
	hasPacing := p.VolumePacing != nil || len(existingPacing) > 0
	entries := map[string]string{"architecture": "architecture/chapters.json"}
	if hasPacing {
		path, err := store.SaveJSONFile(s.ProjectPath, "architecture/volume-pacing.json", pacing)
		if err != nil {
			return StepResult{}, err
		}
		saved = append(saved, path)
		entries["volumePacing"] = "architecture/volume-pacing.json"
	}
	if p.FullUpdate != "" {
		path, err := store.SaveMarkdownFile(s.ProjectPath, "architecture/full.md", p.FullUpdate)
		if err != nil {
			return StepResult{}, err
		}
		saved = append(saved, path)
	}
	return StepResult{SavedPaths: saved, FileEntries: entries, Next: linear(domain.StepChapter)}, nil
}

// ---- chapter ---------------------------------------------------------------

func chapterHandler(s *domain.AgentState, content string) (StepResult, error) {
	if err := requireNonEmpty(content, "Chapter Markdown"); err != nil {
		return StepResult{}, err
	}
	rel := store.ChapterPath(s.CurrentChapter)
	path, err := store.SaveMarkdownFile(s.ProjectPath, rel, content)
	if err != nil {
		return StepResult{}, err
	}
	if err := retrieval.IndexChapter(s.ProjectPath, s.CurrentChapter, content); err != nil {
		return StepResult{}, err
	}
	return StepResult{
		SavedPaths:  []string{path},
		FileEntries: map[string]string{fmt.Sprintf("chapter-%d", s.CurrentChapter): rel},
		Next: Next{Kind: nextLinear, NextStep: domain.StepChapterReview,
			Patch: setPending(domain.PendingAction{Step: domain.StepChapterReview, Mode: domain.ModeGate, ChapterNumber: s.CurrentChapter})},
	}, nil
}

// ---- memory_card -----------------------------------------------------------

func maxPlannedChapter(projectPath string) int {
	chapters := readArray[domain.ChapterArchitecture](projectPath, "architecture/chapters.json")
	max := 0
	for _, c := range chapters {
		if c.ChapterNumber > max {
			max = c.ChapterNumber
		}
	}
	return max
}

func memoryCardHandler(s *domain.AgentState, content string) (StepResult, error) {
	card, err := domain.ParseMemoryCard(content)
	if err != nil {
		return StepResult{}, err
	}
	rel := store.MemoryPath(s.CurrentChapter)
	path, err := store.SaveJSONFile(s.ProjectPath, rel, card)
	if err != nil {
		return StepResult{}, err
	}
	if err := retrieval.IndexMemoryCard(s.ProjectPath, s.CurrentChapter, card); err != nil {
		return StepResult{}, err
	}
	if _, err := store.IngestMemoryCardThreads(s.ProjectPath, int64(s.CurrentChapter), card.ThreadActions); err != nil {
		return StepResult{}, err
	}
	if _, err := store.ApplyCharacterUpdates(s.ProjectPath, s.CurrentChapter, card.CharacterUpdates); err != nil {
		return StepResult{}, err
	}

	nextChapter := s.CurrentChapter + 1
	total := s.PlannedTotalChapters
	if total == 0 {
		total = s.TargetChapters
	}
	plannedMax := maxPlannedChapter(s.ProjectPath)
	runStart := 1
	if s.RunStartChapter != nil {
		runStart = *s.RunStartChapter
	}
	written := nextChapter - runStart
	budgetExhausted := s.ChaptersPerRun != nil && *s.ChaptersPerRun > 0 && written >= *s.ChaptersPerRun

	var next domain.WorkflowStep
	switch {
	case budgetExhausted && nextChapter <= total:
		next = domain.StepComplete
	case nextChapter > total:
		next = domain.StepContinuityReview
	case nextChapter > plannedMax:
		next = domain.StepArchitectureExtension
	default:
		next = domain.StepChapter
	}
	return StepResult{
		SavedPaths:  []string{path},
		FileEntries: map[string]string{fmt.Sprintf("memory-%d", s.CurrentChapter): rel},
		Next: Next{Kind: nextLinear, NextStep: next, Patch: func(st *domain.AgentState) {
			st.CurrentChapter = nextChapter
		}},
	}, nil
}

// ---- continuity_review -----------------------------------------------------

func continuityReviewHandler(s *domain.AgentState, content string) (StepResult, error) {
	r, err := domain.ParseContinuityReview(content)
	if err != nil {
		return StepResult{}, err
	}
	rel := fmt.Sprintf("reviews/continuity-%d-%d.json", r.Range.Start, r.Range.End)
	path, err := store.SaveJSONFile(s.ProjectPath, rel, r)
	if err != nil {
		return StepResult{}, err
	}
	return StepResult{SavedPaths: []string{path}, FileEntries: map[string]string{"continuityReview": rel}, Next: linear(domain.StepComplete)}, nil
}

// ---- chapter_review --------------------------------------------------------

const maxRevisionRounds = 3

func chapterReviewHandler(s *domain.AgentState, content string) (StepResult, error) {
	r, err := domain.ParseChapterReview(content)
	if err != nil {
		return StepResult{}, err
	}
	target := r.ChapterNumber
	if s.PendingAction != nil && s.PendingAction.ChapterNumber > 0 {
		target = s.PendingAction.ChapterNumber
	}
	rel := filepath.Join("reviews/chapter", store.ChapterReviewFileName(target))
	path, err := store.SaveJSONFile(s.ProjectPath, rel, r)
	if err != nil {
		return StepResult{}, err
	}
	entries := map[string]string{fmt.Sprintf("review-chapter-%d", target): rel}

	if s.PendingAction != nil && s.PendingAction.Mode == domain.ModeSideTrack {
		return StepResult{SavedPaths: []string{path}, FileEntries: entries, Next: Next{Kind: nextSideTrackReturn}}, nil
	}

	if r.Status == domain.ReviewClean && !hasFailedAcceptance(r) {
		return StepResult{SavedPaths: []string{path}, FileEntries: entries, Next: Next{Kind: nextLinear, NextStep: domain.StepMemoryCard,
			Patch: func(st *domain.AgentState) { delete(st.RevisionCounts, target) }}}, nil
	}

	current := s.RevisionCounts[target]
	if current >= maxRevisionRounds {
		return StepResult{SavedPaths: []string{path}, FileEntries: entries, Next: Next{Kind: nextLinear, NextStep: domain.StepMemoryCard,
			Patch: func(st *domain.AgentState) {
				delete(st.RevisionCounts, target)
				st.ForceAdvanced = appendUniqueInt(st.ForceAdvanced, target)
			}}}, nil
	}
	return StepResult{SavedPaths: []string{path}, FileEntries: entries, Next: Next{Kind: nextLinear, NextStep: domain.StepChapterRevision,
		Patch: func(st *domain.AgentState) {
			if st.RevisionCounts == nil {
				st.RevisionCounts = map[int]int{}
			}
			st.RevisionCounts[target] = current + 1
			st.PendingAction = &domain.PendingAction{Step: domain.StepChapterRevision, Mode: domain.ModeGate, ChapterNumber: target}
		}}}, nil
}

func hasFailedAcceptance(r domain.ChapterReview) bool {
	return len(domain.FailedAcceptance(r.Acceptance)) > 0
}

// ---- chapter_revision ------------------------------------------------------

func chapterRevisionHandler(s *domain.AgentState, content string) (StepResult, error) {
	if err := requireNonEmpty(content, "Chapter revision Markdown"); err != nil {
		return StepResult{}, err
	}
	target := s.CurrentChapter
	if s.PendingAction != nil && s.PendingAction.ChapterNumber > 0 {
		target = s.PendingAction.ChapterNumber
	}
	chapterRel := store.ChapterPath(target)
	versionRel := filepath.Join("chapters/.versions", store.ChapterVersionFileName(target, time.Now().UTC().Format(time.RFC3339Nano)))
	var saved []string
	if archived, err := store.ArchiveFile(s.ProjectPath, chapterRel, versionRel); err != nil {
		return StepResult{}, err
	} else if archived != "" {
		saved = append(saved, archived)
	}
	path, err := store.SaveMarkdownFile(s.ProjectPath, chapterRel, content)
	if err != nil {
		return StepResult{}, err
	}
	saved = append(saved, path)
	if err := retrieval.IndexChapter(s.ProjectPath, target, content); err != nil {
		return StepResult{}, err
	}
	entries := map[string]string{fmt.Sprintf("chapter-%d", target): chapterRel}
	if s.PendingAction != nil && s.PendingAction.Mode == domain.ModeGate {
		return StepResult{SavedPaths: saved, FileEntries: entries, Next: Next{Kind: nextLinear, NextStep: domain.StepChapterReview,
			Patch: setPending(domain.PendingAction{Step: domain.StepChapterReview, Mode: domain.ModeGate, ChapterNumber: target})}}, nil
	}
	return StepResult{SavedPaths: saved, FileEntries: entries, Next: Next{Kind: nextSideTrackReturn}}, nil
}

// ---- cross_chapter_review --------------------------------------------------

func crossChapterReviewHandler(s *domain.AgentState, content string) (StepResult, error) {
	r, err := domain.ParseCrossChapterReview(content)
	if err != nil {
		return StepResult{}, err
	}
	rel := filepath.Join("reviews/cross", store.CrossChapterReviewFileName(r.Range.Start, r.Range.End))
	path, err := store.SaveJSONFile(s.ProjectPath, rel, r)
	if err != nil {
		return StepResult{}, err
	}
	key := fmt.Sprintf("review-cross-%d-%d", r.Range.Start, r.Range.End)
	return StepResult{SavedPaths: []string{path}, FileEntries: map[string]string{key: rel}, Next: Next{Kind: nextSideTrackReturn}}, nil
}

// ---- small helpers ---------------------------------------------------------

func mergeByKey[T any](existing, incoming []T, key func(T) string) []T {
	idx := map[string]int{}
	var out []T
	for _, item := range existing {
		idx[key(item)] = len(out)
		out = append(out, item)
	}
	for _, item := range incoming {
		k := key(item)
		if i, ok := idx[k]; ok {
			out[i] = item
		} else {
			idx[k] = len(out)
			out = append(out, item)
		}
	}
	return out
}

func cloneCounts(m map[int]int) map[int]int {
	out := make(map[int]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func sortBy[T any](items []T, less func(a, b T) bool) {
	sort.SliceStable(items, func(i, j int) bool { return less(items[i], items[j]) })
}

var reCache = map[string]*regexp.Regexp{}

func reMatch(pattern, text string) bool {
	re, ok := reCache[pattern]
	if !ok {
		re = regexp.MustCompile(pattern)
		reCache[pattern] = re
	}
	return re.MatchString(text)
}

func appendUniqueInt(list []int, v int) []int {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}
