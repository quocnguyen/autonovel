// Package prompts builds the instruction text for each workflow step.
// The wording is ported verbatim from the TypeScript en-US prompt pack.
package prompts

import (
	"fmt"

	"github.com/quocnguyen/autonovel/internal/domain"
)

// Segment is one piece of an instruction; cacheable segments are stable text.
type Segment struct {
	ID          string `json:"id"`
	Text        string `json:"text"`
	Cacheable   bool   `json:"cacheable"`
	Description string `json:"description,omitempty"`
}

// Built is the prompt for one step.
type Built struct {
	Purpose        string
	Prompt         string
	ExpectedFormat string
	Segments       []Segment
}

// Input is what a builder needs from the project state.
type Input struct {
	State   domain.AgentState
	Context string
}

func strictJSONOutputRules() string {
	return "JSON output rules:\n" +
		"- Output valid JSON only. Do not include Markdown, code fences, explanations, prefixes, or suffixes.\n" +
		"- Strings must use double quotes.\n" +
		"- Do not use undefined, NaN, Infinity, comments, or trailing commas.\n" +
		"- Array fields must be real arrays, not stringified arrays."
}

// StrictJSONOutputRules exposes the shared JSON rule block.
func StrictJSONOutputRules() string { return strictJSONOutputRules() }

// section renders "## title\n<body>\n" when body is non-empty, otherwise "".
func section(title, body string) string {
	if body == "" {
		return ""
	}
	return fmt.Sprintf("## %s\n%s\n", title, body)
}

func plannedTotal(s domain.AgentState) int {
	if s.PlannedTotalChapters != 0 {
		return s.PlannedTotalChapters
	}
	return s.TargetChapters
}

// BuildPrompt dispatches on the current step.
func BuildPrompt(in Input) Built {
	switch in.State.CurrentStep {
	case domain.StepNovelMetadata, domain.StepNovelMetadataAmend:
		return metadataPrompt(in)
	case domain.StepStoryBible:
		return storyBiblePrompt(in)
	case domain.StepStyleGuide:
		return styleGuidePrompt(in)
	case domain.StepArchitecture:
		return architecturePrompt(in)
	case domain.StepArchitectureExtension:
		return architectureExtensionPrompt(in)
	case domain.StepChapter:
		return chapterPrompt(in)
	case domain.StepMemoryCard:
		return memoryPrompt(in)
	case domain.StepContinuityReview:
		return continuityReviewPrompt(in)
	case domain.StepChapterReview:
		return chapterReviewPrompt(in)
	case domain.StepChapterRevision:
		return chapterRevisionPrompt(in)
	case domain.StepCrossChapterReview:
		return crossChapterReviewPrompt(in)
	case domain.StepStoryBibleAmend:
		return storyBibleAmendPrompt(in)
	case domain.StepComplete:
		return Built{Purpose: "continuity_review", ExpectedFormat: "No output required", Prompt: "The workflow is complete."}
	}
	return Built{Purpose: string(in.State.CurrentStep), Prompt: ""}
}

func metadataPrompt(in Input) Built {
	return Built{
		Purpose:        "novel_metadata",
		ExpectedFormat: "JSON matching NovelMetadataSchema",
		Prompt: `You are the lead planner for a long-form serialized novel. Generate the foundational metadata for a new novel from the user's premise.

## User Prompt
` + in.State.InitialPrompt + `

## Output Requirements
Output valid JSON only, in this shape:
{
  "title": "Novel title",
  "genre": "Genre",
  "premise": "Story premise, 80-200 words",
  "language": "en-US",
  "style": "Style guidance",
  "coreCast": [
    {
      "name": "Character name",
      "role": "Character role",
      "description": "Character description"
    }
  ]
}

Rules:
- title, genre, premise, language, and style must be non-empty strings.
- coreCast must include at least one central character.
- The premise must support a long-form serial, not just a one-line concept.
` + strictJSONOutputRules(),
	}
}

func storyBiblePrompt(in Input) Built {
	return Built{
		Purpose:        "story_bible",
		ExpectedFormat: "Markdown",
		Prompt: `You are a story bible editor. Create a reusable Markdown story bible for this long-form novel.

## User Prompt
` + in.State.InitialPrompt + `

` + section("Existing Context", in.Context) + `## Output Structure
Use Markdown and include at least:

## Core Characters
- Goals, weaknesses, relationships, and long-term change direction for the main cast.

## Relationships
- Core bonds, conflicts, hidden relationships, and future development points.

## World Rules
- Hard genre rules, limits, costs, social structures, factions, or power systems.

## Main Plot And Subplots
- Main objective.
- At least three long-running threads or subplots.

## Style Constraints
- Narrative voice, pacing, forbidden patterns, and dialogue boundaries.

Rules:
- Make this useful for repeated reference during chapter generation.
- Do not write chapter prose.
- Do not output JSON.`,
	}
}

func styleGuidePrompt(in Input) Built {
	return Built{
		Purpose:        "style_guide",
		ExpectedFormat: "JSON matching StyleGuideSchema",
		Prompt: `You are the style editor for a long-form novel. From the user prompt, metadata, and story bible, create a style guide that chapter writing and review can enforce over the whole project.

## User Prompt
` + in.State.InitialPrompt + `

` + section("Existing Context", in.Context) + `## Output Requirements
Output valid JSON only, in this shape:
{
  "narrativeVoice": "Narration person, POV distance, narrator texture, emotional temperature",
  "pacing": "Rules for openings, transitions, conflict movement, and chapter-end hooks",
  "diction": "Word choice, sentence density, genre terminology boundaries",
  "dialogueRules": [
    "Rules for core character dialogue length, tone, subtext, and forms of address"
  ],
  "prohibitedPatterns": [
    "Patterns to avoid: modern memes, explanatory narration, lore dumping, voice drift, etc."
  ],
  "proseRhythm": {
    "sentenceRhythm": "How short, medium, and long sentences should be used; short sentences should serve turns, danger, or emotional landings, not default narration",
    "paragraphing": "Paragraphs should form complete narrative units; avoid consecutive one-sentence paragraphs and line breaks used as fake rhythm",
    "interiorityMode": "How interiority should be refracted through action, hesitation, and sensory response; avoid frequent direct explanation of thoughts",
    "emphasisBudget": "Budget for repetition, dashes, isolated short sentences, and other emphasis tools",
    "antiPatterns": [
      "3 or more consecutive one-sentence short paragraphs",
      "many short sentences used to simulate tension",
      "explaining psychology immediately after every action",
      "repeating the same sentence pattern to create fake rhythm"
    ]
  },
  "sampleParagraph": "A 120-250 word target-style sample. Do not turn it into plot outline.",
  "consistencyChecks": [
    "Concrete checks future chapter reviews should use to detect style drift"
  ]
}

Rules:
- Match genre, premise, character identities, and reader expectations.
- Do not rely on abstract adjectives only; every field must guide actual prose.
- proseRhythm must not be fixed word-count rules; describe reviewable rhythm principles and anti-patterns.
- sampleParagraph demonstrates prose texture only. Do not reveal future plot.
- prohibitedPatterns must contain at least 3 entries; consistencyChecks must contain at least 3 entries.
- proseRhythm.antiPatterns must contain at least 4 entries.
` + strictJSONOutputRules(),
	}
}
