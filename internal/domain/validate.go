package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ValidationError lists every rule a payload broke, one per line.
type ValidationError struct {
	Problems []string
}

func (e *ValidationError) Error() string {
	return strings.Join(e.Problems, "; ")
}

type checker struct {
	problems []string
}

func (c *checker) add(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

func (c *checker) err() error {
	if len(c.problems) == 0 {
		return nil
	}
	return &ValidationError{Problems: c.problems}
}

func (c *checker) nonEmpty(path, value string) {
	if strings.TrimSpace(value) == "" {
		c.add("%s: must be a non-empty string", path)
	}
}

func (c *checker) nonEmptyList(path string, values []string) {
	if len(values) == 0 {
		c.add("%s: must contain at least one item", path)
		return
	}
	for i, v := range values {
		c.nonEmpty(fmt.Sprintf("%s[%d]", path, i), v)
	}
}

func (c *checker) positive(path string, n int) {
	if n < 1 {
		c.add("%s: must be a positive integer", path)
	}
}

func (c *checker) status(path string, s ReviewStatus) {
	if s != ReviewClean && s != ReviewIssuesFound {
		c.add("%s: must be \"clean\" or \"issues_found\"", path)
	}
}

func (c *checker) check(path string, a AcceptanceCheck) {
	if a.Status != CheckPass && a.Status != CheckFail {
		c.add("%s.status: must be \"pass\" or \"fail\"", path)
	}
	c.nonEmpty(path+".evidence", a.Evidence)
}

func (c *checker) severity(path string, s Severity) {
	if s != SeverityLow && s != SeverityMedium && s != SeverityHigh {
		c.add("%s: must be low, medium or high", path)
	}
}

func (c *checker) rangeOK(path string, r Range) {
	c.positive(path+".start", r.Start)
	c.positive(path+".end", r.End)
}

// decode unmarshals JSON strictly enough to report a clear error.
func decode(content string, v any) error {
	if err := json.Unmarshal([]byte(content), v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

// ParseNovelMetadata decodes and validates novel metadata. Missing language and
// style fall back to the same defaults the TypeScript schema used.
func ParseNovelMetadata(content string) (NovelMetadata, error) {
	var m NovelMetadata
	if err := decode(content, &m); err != nil {
		return m, err
	}
	if m.Language == "" {
		m.Language = "en-US"
	}
	if m.Style == "" {
		m.Style = "Clear, coherent, suited to long-form serialization"
	}
	c := &checker{}
	c.nonEmpty("title", m.Title)
	c.nonEmpty("genre", m.Genre)
	c.nonEmpty("premise", m.Premise)
	c.nonEmpty("language", m.Language)
	c.nonEmpty("style", m.Style)
	if len(m.CoreCast) == 0 {
		c.add("coreCast: must contain at least one member")
	}
	for i, cast := range m.CoreCast {
		p := fmt.Sprintf("coreCast[%d]", i)
		c.nonEmpty(p+".name", cast.Name)
		c.nonEmpty(p+".role", cast.Role)
		c.nonEmpty(p+".description", cast.Description)
	}
	return m, c.err()
}

// ParseStyleGuide decodes and validates a style guide.
func ParseStyleGuide(content string) (StyleGuide, error) {
	var s StyleGuide
	if err := decode(content, &s); err != nil {
		return s, err
	}
	c := &checker{}
	c.nonEmpty("narrativeVoice", s.NarrativeVoice)
	c.nonEmpty("pacing", s.Pacing)
	c.nonEmpty("diction", s.Diction)
	c.nonEmptyList("dialogueRules", s.DialogueRules)
	c.nonEmptyList("prohibitedPatterns", s.ProhibitedPatterns)
	c.nonEmpty("proseRhythm.sentenceRhythm", s.ProseRhythm.SentenceRhythm)
	c.nonEmpty("proseRhythm.paragraphing", s.ProseRhythm.Paragraphing)
	c.nonEmpty("proseRhythm.interiorityMode", s.ProseRhythm.InteriorityMode)
	c.nonEmpty("proseRhythm.emphasisBudget", s.ProseRhythm.EmphasisBudget)
	c.nonEmptyList("proseRhythm.antiPatterns", s.ProseRhythm.AntiPatterns)
	c.nonEmpty("sampleParagraph", s.SampleParagraph)
	c.nonEmptyList("consistencyChecks", s.ConsistencyChecks)
	return s, c.err()
}

// ParseMemoryCard decodes and validates a memory card.
func ParseMemoryCard(content string) (MemoryCard, error) {
	var m MemoryCard
	if err := decode(content, &m); err != nil {
		return m, err
	}
	c := &checker{}
	c.nonEmpty("summary", m.Summary)
	for i, e := range m.Entities {
		c.nonEmpty(fmt.Sprintf("entities[%d].name", i), e.Name)
		c.nonEmpty(fmt.Sprintf("entities[%d].type", i), e.Type)
		c.nonEmpty(fmt.Sprintf("entities[%d].state", i), e.State)
	}
	for i, f := range m.Facts {
		c.nonEmpty(fmt.Sprintf("facts[%d].subject", i), f.Subject)
		c.nonEmpty(fmt.Sprintf("facts[%d].predicate", i), f.Predicate)
		c.nonEmpty(fmt.Sprintf("facts[%d].object", i), f.Object)
	}
	for i, s := range m.StateChanges {
		c.nonEmpty(fmt.Sprintf("stateChanges[%d].entity", i), s.Entity)
		c.nonEmpty(fmt.Sprintf("stateChanges[%d].before", i), s.Before)
		c.nonEmpty(fmt.Sprintf("stateChanges[%d].after", i), s.After)
	}
	for i, t := range m.KeyEvents {
		c.nonEmpty(fmt.Sprintf("keyEvents[%d]", i), t)
	}
	for i, t := range m.OpenThreads {
		c.nonEmpty(fmt.Sprintf("openThreads[%d]", i), t)
	}
	if m.WordCount != nil && *m.WordCount < 0 {
		c.add("wordCount: must be non-negative")
	}
	return m, c.err()
}

// ParseChapterReview decodes and validates a chapter review, including the
// gate rules that decide whether the workflow may advance. These rules are the
// same as the TypeScript chapterReview handler.
func ParseChapterReview(content string) (ChapterReview, error) {
	var r ChapterReview
	if err := decode(content, &r); err != nil {
		return r, err
	}
	c := &checker{}
	c.positive("chapterNumber", r.ChapterNumber)
	c.status("status", r.Status)
	a := r.Acceptance
	c.check("acceptance.narrativeProgress", a.NarrativeProgress)
	c.check("acceptance.characterProgress", a.CharacterProgress)
	c.check("acceptance.foreshadowProgress", a.ForeshadowProgress)
	c.check("acceptance.storyBibleConsistency", a.StoryBibleConsistency)
	c.check("acceptance.proseRhythm", a.ProseRhythm)
	c.check("acceptance.endingHook", a.EndingHook)
	c.check("acceptance.repetition", a.Repetition)
	if a.RequiredBeats.Status != CheckPass && a.RequiredBeats.Status != CheckFail {
		c.add("acceptance.requiredBeats.status: must be \"pass\" or \"fail\"")
	}
	c.nonEmpty("acceptance.requiredBeats.evidence", a.RequiredBeats.Evidence)
	for i, e := range r.Issues {
		p := fmt.Sprintf("issues[%d]", i)
		c.severity(p+".severity", e.Severity)
		c.nonEmpty(p+".description", e.Description)
		c.nonEmpty(p+".evidence", e.Evidence)
		c.nonEmpty(p+".suggestion", e.Suggestion)
	}
	if err := c.err(); err != nil {
		return r, err
	}
	return r, ChapterReviewGateRules(r)
}

// ChapterReviewGateRules returns the consistency errors that make a review
// self-contradictory (for example "clean" with failed checks). It is also run
// by the workflow before a review is allowed to advance the chapter.
func ChapterReviewGateRules(r ChapterReview) error {
	failed := FailedAcceptance(r.Acceptance)
	hasFailed := len(failed) > 0
	hasIssues := len(r.Issues) > 0
	missing := r.Acceptance.RequiredBeats.MissingBeats
	if len(missing) > 0 && r.Acceptance.RequiredBeats.Status != CheckFail {
		return fmt.Errorf("chapter_review requiredBeats must be fail when missingBeats is not empty")
	}
	if r.Status == ReviewClean && (hasFailed || hasIssues) {
		return fmt.Errorf("chapter_review status clean requires all acceptance checks to pass and issues to be empty")
	}
	if r.Status == ReviewIssuesFound && !hasIssues {
		return fmt.Errorf("chapter_review status issues_found requires at least one issue")
	}
	if hasFailed && !hasIssues {
		return fmt.Errorf("chapter_review failed acceptance requires matching issues: %s", strings.Join(failed, ", "))
	}
	return nil
}

// FailedAcceptance lists the acceptance keys whose status is fail, in the
// order the TypeScript Object.entries() produced.
func FailedAcceptance(a ChapterAcceptanceGate) []string {
	checks := []struct {
		name   string
		status CheckStatus
	}{
		{"requiredBeats", a.RequiredBeats.Status},
		{"narrativeProgress", a.NarrativeProgress.Status},
		{"characterProgress", a.CharacterProgress.Status},
		{"foreshadowProgress", a.ForeshadowProgress.Status},
		{"storyBibleConsistency", a.StoryBibleConsistency.Status},
		{"proseRhythm", a.ProseRhythm.Status},
		{"endingHook", a.EndingHook.Status},
		{"repetition", a.Repetition.Status},
	}
	var out []string
	for _, ch := range checks {
		if ch.status == CheckFail {
			out = append(out, ch.name)
		}
	}
	return out
}

// ParseCrossChapterReview decodes and validates a cross-chapter review.
func ParseCrossChapterReview(content string) (CrossChapterReview, error) {
	var r CrossChapterReview
	if err := decode(content, &r); err != nil {
		return r, err
	}
	c := &checker{}
	c.rangeOK("range", r.Range)
	c.status("status", r.Status)
	for i, is := range r.Issues {
		p := fmt.Sprintf("issues[%d]", i)
		c.severity(p+".severity", is.Severity)
		if len(is.Chapters) == 0 {
			c.add("%s.chapters: must contain at least one chapter", p)
		}
		for j, ch := range is.Chapters {
			c.positive(fmt.Sprintf("%s.chapters[%d]", p, j), ch)
		}
		c.nonEmpty(p+".description", is.Description)
		c.nonEmpty(p+".evidence", is.Evidence)
		c.nonEmpty(p+".suggestion", is.Suggestion)
	}
	return r, c.err()
}

// ParseContinuityReview decodes and validates a continuity review.
func ParseContinuityReview(content string) (ContinuityReview, error) {
	var r ContinuityReview
	if err := decode(content, &r); err != nil {
		return r, err
	}
	c := &checker{}
	c.rangeOK("range", r.Range)
	c.status("status", r.Status)
	for i, is := range r.Issues {
		p := fmt.Sprintf("issues[%d]", i)
		c.severity(p+".severity", is.Severity)
		c.nonEmpty(p+".description", is.Description)
		c.nonEmpty(p+".evidence", is.Evidence)
		c.nonEmpty(p+".suggestion", is.Suggestion)
	}
	return r, c.err()
}
