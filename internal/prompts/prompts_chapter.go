package prompts

import (
	"fmt"

	"github.com/quocnguyen/autonovel/internal/domain"
)

func architecturePrompt(in Input) Built {
	s := in.State
	isOpenEnded := s.LengthPreset == domain.LengthLong
	wholeBook := fmt.Sprintf("about %d chapters", plannedTotal(s))
	if isOpenEnded {
		wholeBook = "open-ended long-form serial with no fixed final chapter; define long-range direction and the first planning batch only"
	}
	fullField := "Complete full-book main line, phase progression, central conflict, theme, and ending direction"
	if isOpenEnded {
		fullField = "Open-ended serial macro direction, current saga/volume objective, central conflict, and long-range mysteries; do not define a fixed finale or every future volume"
	}
	volumeRule := "- volumePacing must provide one pacing board for every volume."
	if isOpenEnded {
		volumeRule = "- volumes should include only the current saga/current volume and any necessary near-term opening volume; do not plan every future volume."
	}
	macro := "The full-book architecture should define the long-term main line and ending direction."
	if isOpenEnded {
		macro = "Macro architecture should define long-range direction, genre promise, the current phase objective, and sustainable conflict, not a fixed final ending."
	}
	return Built{
		Purpose:        "architecture",
		ExpectedFormat: "JSON matching ArchitecturePayloadSchema",
		Prompt: `You are the chief architect for a long-form novel. Generate full-book, volume, and chapter architecture.

## User Prompt
` + s.InitialPrompt + `

## Goals
- Whole-book target: ` + wholeBook + `; generate only the first ` + fmt.Sprint(s.TargetChapters) + ` chapter architectures in this first batch.
- ` + macro + `
- Volume architecture should define current/near-term phase conflict, climax, and volume-end hooks.
- Chapter architecture must cover only what should happen in that chapter and must not reveal later concrete events early.
- Do not plan every chapter or every volume up front; when writing reaches the boundary, the workflow will request architecture_extension.

` + section("Existing Context", in.Context) + `## Output Requirements
Output valid JSON only, in this shape:
{
  "full": "` + fullField + `",
  "volumes": [
    {
      "id": "v1",
      "title": "Volume title",
      "summary": "Volume goal, conflict, climax, and end hook",
      "order": 1
    }
  ],
  "volumePacing": [
    {
      "volumeId": "v1",
      "start": "Volume starting state: protagonist/world/conflict",
      "promise": "Core reader promise or question for this volume",
      "keyTurns": ["Key turn 1", "Key turn 2"],
      "midpoint": "Midpoint turn or changed understanding",
      "climax": "Volume climax",
      "payoffs": ["Threads or promises this volume plans to pay off"],
      "lingeringMysteries": ["Mysteries intentionally left open at volume end"]
    }
  ],
  "chapters": [
    {
      "chapterNumber": 1,
      "title": "Chapter title",
      "volumeId": "v1",
      "summary": "Chapter plot summary",
      "requiredBeats": ["Required beat 1", "Required beat 2"]
    }
  ]
}

Rules:
- chapters.length must be at least ` + fmt.Sprint(s.TargetChapters) + `.
- chapters do not need to cover the whole book; when writing reaches the boundary, the workflow will request architecture_extension.
- chapterNumber must start at 1 and increase contiguously.
- volumeId must reference an id from volumes.
` + volumeRule + `
- requiredBeats must include at least one concrete, actionable beat.
` + strictJSONOutputRules(),
	}
}

func architectureExtensionPrompt(in Input) Built {
	s := in.State
	start := s.CurrentChapter
	total := plannedTotal(s)
	end := min(total, start+s.TargetChapters-1)
	isOpenEnded := s.LengthPreset == domain.LengthLong
	totalLabel := fmt.Sprintf("ends at chapter %d", total)
	maxRule := fmt.Sprintf("- chapterNumber must increase contiguously and must not exceed %d.", total)
	if isOpenEnded {
		totalLabel = "is an open-ended long-form serial with no fixed final chapter"
		maxRule = "- chapterNumber must increase contiguously."
	}
	lengthRule := fmt.Sprintf("- chapters.length should be %d unless the book has reached its ending.", end-start+1)
	if isOpenEnded {
		lengthRule = fmt.Sprintf("- chapters.length should be %d; this is the next planning batch, not the whole book plan.", end-start+1)
	}
	return Built{
		Purpose:        "architecture_extension",
		ExpectedFormat: "JSON matching ArchitectureExtensionPayloadSchema",
		Prompt: fmt.Sprintf(`You are the chief architect for a long-form novel. The manuscript has reached the edge of the existing chapter plan; extend the architecture from current continuity.

## Extension Range
- Start at chapter %d.
- This batch should plan through chapter %d at most.
- The whole-book target %s.

## Extension Principles
- Do not rewrite existing chapter architecture; append only new chapter architecture.
- New chapters must follow recent memory, the character state table, active foreshadow threads, and volume pacing boards.
- If the next chapters enter a new volume, add volumes and volumePacing. If they remain in an existing volume, you may provide an updated pacing board for that volume.
- If the full-book direction needs adjustment because of written material, include fullUpdate. fullUpdate must be a complete replacement for architecture/full.md, not a change note.
- Chapter architecture must cover only what should happen in that chapter and must not reveal later concrete events early.
- Do not append every future chapter or every future volume; plan only this batch and the necessary near-term volume/pacing context.
- Long-form pacing guardrail: for non-final chapters, do not pack major truth reveals, core foreshadow payoffs, large power jumps, major antagonist confrontations, and new-region launches into the same chapter. Unless it is a volume climax, each chapter should carry at most 1-2 irreversible major turns.
- If a chapter feels like a season finale, split it across chapters: crisis/discovery, then cost/choice, then payoff/transition.

`, start, end, totalLabel) + section("Existing Context", in.Context) + fmt.Sprintf(`## Output Requirements
Output valid JSON only, in this shape:
{
  "fullUpdate": "optional complete updated full-book architecture",
  "volumes": [
    {
      "id": "v2",
      "title": "New or updated volume title",
      "summary": "Volume goal, conflict, climax, and end hook",
      "order": 2
    }
  ],
  "volumePacing": [
    {
      "volumeId": "v2",
      "start": "Volume starting state",
      "promise": "Volume promise",
      "keyTurns": ["Key turn 1", "Key turn 2"],
      "midpoint": "Midpoint turn",
      "climax": "Volume climax",
      "payoffs": ["Planned payoffs"],
      "lingeringMysteries": ["Lingering mysteries"]
    }
  ],
  "chapters": [
    {
      "chapterNumber": %d,
      "title": "Chapter title",
      "volumeId": "v1",
      "summary": "Chapter plot summary",
      "requiredBeats": ["Required beat 1"]
    }
  ]
}

Rules:
- chapters[0].chapterNumber must equal %d.
%s
%s
- requiredBeats must include at least one concrete, actionable beat.
- volumeId must reference an existing volume id or a volume id supplied in this response.
- A non-final chapter that combines major truth, core payoff, consecutive power jumps, major battle, new region, or final-antagonist escalation may be rejected; split that pacing proactively.
`, start, start, maxRule, lengthRule) + strictJSONOutputRules(),
	}
}

func memoryPrompt(in Input) Built {
	s := in.State
	return Built{
		Purpose:        "memory_card",
		ExpectedFormat: "JSON matching MemoryCardSchema",
		Prompt: fmt.Sprintf(`You are a continuity editor for a long-form novel. Extract a memory card from chapter %d.

`, s.CurrentChapter) + section("Current Chapter Context", in.Context) + `## Output Requirements
Output valid JSON only, in this shape:
{
  "summary": "Chapter summary",
  "keyEvents": ["Key event 1"],
  "entities": [
    {
      "name": "Character/place/item/faction name",
      "type": "person | location | item | faction | concept",
      "state": "State at the end of this chapter"
    }
  ],
  "facts": [
    {
      "subject": "Subject",
      "predicate": "Relation or action",
      "object": "Object"
    }
  ],
  "stateChanges": [
    {
      "entity": "Entity",
      "before": "Before",
      "after": "After"
    }
  ],
  "openThreads": ["Unresolved promise, danger, question, or plot thread"],
  "wordCount": <approximate word count of this chapter as an integer>,
  "threadActions": [
    {
      "kind": "plant | build | pay | drop",
      "threadId": "id of an existing active thread (required for build/pay/drop; leave empty for plant — the system will assign one)",
      "description": "for plant: what the new thread is; for others: one sentence on how this chapter advanced/paid/dropped that thread"
    }
  ],
  "characterUpdates": [
    {
      "name": "Character name",
      "role": "Role if confirmed or changed this chapter",
      "goal": "Current goal at chapter end",
      "belief": "Core belief or understanding driving them at chapter end",
      "relationships": [
        { "name": "Related character", "dynamic": "Relationship state at chapter end" }
      ],
      "abilities": ["Abilities, resources, or limits confirmed at chapter end"],
      "secrets": ["Secrets still hidden or only partially known at chapter end"],
      "emotionalState": "Emotional state at chapter end"
    }
  ]
}

Rules:
- Record only information that happened or was confirmed in this chapter.
- Do not speculate about future plot.
- Make facts and stateChanges concrete enough for later chapter reference.
- wordCount: approximate word count (English) or character count (CJK). An integer estimate is fine.
- threadActions is critical:
  · For any active foreshadow thread in the context's "Active Foreshadow Threads" section, if this chapter advanced it emit kind="build"; if this chapter paid it off emit kind="pay"; if this chapter abandoned it emit kind="drop". threadId is required.
  · For any new thread this chapter plants, emit kind="plant" with a clear description.
  · If an active thread was not touched, no action needed — but never silently delete it. Without a drop action, the thread stays active.
- characterUpdates maintains a separate character state table. Emit only important characters whose state changed or was reconfirmed in this chapter; goal, belief, relationships, abilities, secrets, and emotionalState must reflect the chapter ending.
` + strictJSONOutputRules(),
	}
}

func continuityReviewPrompt(in Input) Built {
	s := in.State
	end := max(plannedTotal(s), s.CurrentChapter-1)
	return Built{
		Purpose:        "continuity_review",
		ExpectedFormat: "JSON matching ContinuityReviewSchema",
		Prompt: fmt.Sprintf(`You are a continuity reviewer for a long-form novel. Review chapters 1-%d for continuity issues.

`, end) + section("Review Context", in.Context) + fmt.Sprintf(`## Review Focus
- Character state, location, injuries, and relationships.
- Item ownership, ability limits, and world rules.
- Misread, forgotten, or prematurely revealed plot threads.
- Violations of chapter architecture requirements.

## Output Requirements
Output valid JSON only, in this shape:
{
  "range": {
    "start": 1,
    "end": %d
  },
  "status": "clean",
  "issues": [
    {
      "severity": "low | medium | high",
      "description": "Issue description",
      "evidence": "Specific evidence from the context",
      "suggestion": "Suggested fix"
    }
  ]
}

Rules:
- If there are no issues, use status "clean" and an empty issues array.
- If there are issues, use status "issues_found".
- evidence must be specific. Do not write vague claims like "possibly inconsistent".
`, end) + strictJSONOutputRules(),
	}
}
