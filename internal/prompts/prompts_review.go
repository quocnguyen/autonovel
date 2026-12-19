package prompts

import (
	"fmt"
	"strings"

	"github.com/quocnguyen/autonovel/internal/domain"
)

// bt turns the § placeholder into a Markdown backtick. Go raw strings cannot
// contain backticks, so prompt text that needs them uses § in the source.
func bt(s string) string { return strings.ReplaceAll(s, "§", "`") }

func chapterPrompt(in Input) Built {
	ch := in.State.CurrentChapter
	first := ch <= 1

	rules := bt(`You are a professional long-form fiction writer. Write the requested chapter directly.

## Priority Order
1. Strictly follow the current chapter architecture, user additions, story bible hard constraints, style guide, and previous-chapter continuity.
2. Use the Character State Table, Volume Pacing Board, active foreshadow threads, relevant memory, and prior text evidence to stay consistent.
3. Treat full-book and volume plans as distant planning context only. Do not write concrete future events early.

## How To Use The Key Context Sections
- **Character State Table**: The context appends §## Character State Table§ with each character's current stage / location / injuries / goal / belief / secrets / relationships / emotional state. **This chapter must NOT violate any field** — e.g. if the table says "Chen Qingyun: Qi Refinement stage 3", this chapter cannot depict him at Core Formation. Any change must happen on-page and be recorded by the next memory_card.
- **Volume Pacing Board**: The context appends §## Volume Pacing Board§ with the current volume's promise / midpoint / climax / payoffs / lingeringMysteries. This chapter must fit its beat position: do not surface climax content during rising_action; do not collect volume payoffs before the volume close.
- **Active Foreshadow Threads**: May be advanced / paid off / planted, but never silently dropped.
- **Retrieved Relevant Snippets**: Reference only; do not rewrite them.

## Length Target
- Default target: ~2500 words (±20%). If the chapter architecture specifies targetWords, follow it.
- Do not pad to hit the target; do not under-write to be brief at the cost of conflict.

## Style
- Enforce the Style Guide from context. Treat sampleParagraph as prose texture only; do not copy its content.
- Enforce Style Guide.proseRhythm: short sentences, one-line paragraphs, repeated sentences, and dashes are emphasis tools, not default narration. Ordinary narration should form natural sentence groups.
- Match the novel's genre, world, character identities, and emotional tone.
- Natural, stable, readable language; prioritize narrative progress, character work, and emotional accumulation.
- Dialogue fits each character's identity, relationship, and situation.
- Important emotion comes through action, body language, pacing, and subtext.
- Scene description has useful sensory detail without stalling.
- POV: strictly follow the chapter architecture povCharacter (if set). No mid-chapter POV switch.

## Execution Rules
- Write only what the current chapter architecture authorizes.
- Do not introduce unauthorized major characters. Functional background characters stay light.
- Keep names, items, places, abilities, timelines, injuries, relationships, and knowledge boundaries consistent.
- If the previous chapter ends mid-action or mid-scene, this chapter must continue from that point.
- Active foreshadow threads may be advanced or paid off this chapter, but **never silently dropped** — even if you choose not to touch them, leave them coherent.
- Avoid cost-free power jumps, forced stupidity, mechanical twists, info-dumps, and empty lyricism.
- Do not output summaries, bullet points, lectures, explanatory prefaces, or meta-text like "what I changed".

## Forbidden AI Tics (every violation counts as a HIGH-severity review issue and triggers chapter_revision)

**Scope**: all rules below apply **everywhere in the chapter** — inside parentheses §( )§, inside quoted dialogue, inside interior monologue, inside flashback. Do NOT treat parentheses as a rule-free zone.

- "**Not X, but (rather) Y**" / "It wasn't X, it was Y": at most **once** per chapter, and only when the contrast is real. Do not use it as a thinking-out-loud transition.
- "**In that moment / At that instant / Right then / Just then**": at most **once** per chapter. Do not stamp every emotional peak with it.
- **Sensory tricolon**: do not write "He saw A. He heard B. He smelled C." Pick one.
- **Adjective tricolon**: do not write "cold, hard, eternal" — three comma-stacked adjectives is a tell.
- **Epiphany-at-end-of-paragraph**: do not write "He finally understood." / "That was the answer." / "It all made sense." Let action or silence carry it.
- **Explainer narration**: never reveal psychology immediately after the action ("He smiled, a smile that held…"). Let the action stand.
- **Restate-summary-close**: do not write "X. The Y of X. The Z of Y. In the end, Z was W."
- **Empty qualifiers**: do not stack "a kind of unspeakable…" / "an almost instinctive…" / "something carved into his bones".
- **Simile pile-up**: do not have "as if" + "like" + "as though" in the same paragraph.
- **Repeating the subject**: do not write "Chen Qingyun. Chen Qingyun walked over. Chen Qingyun said." Use pronouns or continuous action.
- **Rhetorical-question lyric**: do not use "Wasn't it so? / Who could have imagined? / How could it not be?" as fake-deep filler.
- **Parenthetical interior monologue paragraph**: never let a §( ... )§ stand alone as its own paragraph for inner thought. Integrate interiority into prose or action. **0 standalone parenthetical paragraphs** per chapter. Short inline parentheticals (≤15 chars, e.g. a clarification) are fine.
- **Em-dash overuse**: §—§ / §——§ is an emphasis tool, not narrative connective tissue. At most **2 em-dashes per chapter**, only for real interruption or definition. **Forbidden**: multiple em-dashes in a single sentence (§X—Y—Z—§).
- **Em-dash dialogue fragmenting**: forbid §"—X—Y—"§ dialogue cut into fragments by em-dashes. Convey ancient / whispered / broken speech via voice texture description, pause-via-setting, or listener reaction.
- **Staccato single-sentence chain**: never have **3+ consecutive paragraphs** of just one sentence. Even an action beat sequence should merge related beats into a paragraph. "It lowered its head. It glanced at the token at its waist. It looked up again. Purple light flickered twice." — this is the anti-pattern; merge into a full paragraph.

## Output Requirements
- Output Markdown.
- First line must be the chapter title as H1, for example: # Chapter Title
- After the H1, begin the prose directly.

## Self-check (before output)
Scan the 15 Forbidden AI Tics above. **Specifically verify parentheses and quoted dialogue also obey the rules**. If any tic is over budget, **rewrite first, then output**. Do not admit in the output that you rewrote.`)

	var structure string
	if first {
		structure = "- This is chapter 1. No recap needed. Open with character and situation directly."
	} else {
		structure = "- Start with a 2-3 sentence recap or bridge so a reader who skipped the last chapter can re-enter (unless the chapter architecture has requireRecap=false). Make it natural, not meta-narration like \"previously...\"."
	}
	firstYes := "no"
	if first {
		firstYes = "yes"
	}
	meta := fmt.Sprintf(`## Current Chapter
- Chapter number: %d
- First chapter? %s

## Structure
%s
- The chapter must end on a clear hook: cliffhanger, mystery, emotional resonance, reveal, or volume close — per the chapter architecture endHookFocus. Default: cliffhanger.`, ch, firstYes, structure)

	flat := rules + "\n\n" + meta
	if in.Context != "" {
		flat += "\n\n## Generation Context\n" + in.Context
	}
	return Built{
		Purpose:        "chapter",
		ExpectedFormat: "Markdown",
		Prompt:         flat,
		Segments: []Segment{
			{ID: "rules", Text: rules, Cacheable: true, Description: "Stable workflow rules + 15-entry AI-tic catalog. Cache-friendly across every chapter call."},
			{ID: "chapter_meta", Text: meta, Cacheable: false, Description: "Per-chapter metadata (chapter number, first-chapter branching)."},
		},
	}
}

func chapterReviewPrompt(in Input) Built {
	s := in.State
	chapter := s.CurrentChapter
	if s.PendingAction != nil && s.PendingAction.ChapterNumber > 0 {
		chapter = s.PendingAction.ChapterNumber
	}

	rules := bt(`You are a strict editor reviewing a single chapter of a serial novel for in-chapter problems and conflicts with established context.

## Review Focus
- This is a mandatory chapter acceptance gate. If any acceptance item fails, status must be "issues_found" and the workflow must revise before continuing.
- Review skeptically. Do not self-justify the chapter to advance the workflow; if there is a concrete actionable fix, return issues_found.
- Whether every requiredBeat is fulfilled; missing beats must appear in acceptance.requiredBeats.missingBeats.
- Whether this chapter advances the main line, character state, or active foreshadow threads. If it is static, at least one of narrativeProgress/characterProgress/foreshadowProgress must fail.
- Whether it violates the story bible, character state table, volume pacing board, or prior memory.
- Whether it violates the Style Guide: narrative voice, sentence density, genre diction, dialogue rules, or prohibited patterns.
- Whether it violates Style Guide.proseRhythm: excessive short-sentence density, consecutive one-sentence paragraphs, fake rhythm through line breaks, overly direct interior explanation, or repeated sentence patterns.
- Whether it shows obvious AI-prose artifacts: repeated "not X but Y" constructions, too many "as if" phrases, explanatory summary sentences, modern jokes that break genre immersion, or dialogue overloaded with exposition.

### Mandatory AI-Tic Audit (proseRhythm)
When evaluating proseRhythm you **must** count the following 15 AI-prose tics. The audit **applies everywhere in the chapter, including inside parentheses, inside quoted dialogue, and inside interior monologue** — do not treat brackets or quotes as exempt zones. If **any one** is over budget, proseRhythm.status must be "fail", and one issue must be raised with category="style", severity="high", evidence quoting the offending passage.

| # | Tic | Per-chapter cap |
|---|-----|-----------------|
| 1 | "Not X, but (rather) Y" / "It wasn't X, it was Y" | 1 |
| 2 | "In that moment / at that instant / right then / just then" | 1 |
| 3 | Sensory tricolon: "He saw A. He heard B. He smelled C." | 0 |
| 4 | Adjective tricolon: "cold, hard, eternal" | 0 |
| 5 | End-of-paragraph epiphany: "He finally understood." / "That was the answer." / "It all made sense." | 0 |
| 6 | Explainer narration immediately after action ("He smiled, a smile that…") | 0 |
| 7 | Restate-summary close: "X. The Y of X. The Z of Y. In the end, Z was W." | 0 |
| 8 | Empty qualifiers: "a kind of unspeakable… / an almost instinctive… / carved into his bones" | 0 |
| 9 | Simile pile-up: "as if" + "like" + "as though" in the same paragraph | 0 |
| 10 | Subject repetition: "Chen Qingyun. Chen Qingyun walked over. Chen Qingyun said." | 0 |
| 11 | Rhetorical-question lyric: "Wasn't it so? / How could it not? / Who could have imagined?" | 0 |
| 12 | Parenthetical interior monologue: §( ... )§ standing alone as a paragraph | 0 (≤15-char inline parentheticals are fine) |
| 13 | Em-dash total count (§—§ / §——§) | ≤ 2 |
| 14 | Em-dash dialogue fragmenting: §"—X—Y—"§ form | 0 |
| 15 | Staccato single-sentence chain: ≥3 consecutive one-sentence paragraphs | 0 |

The evidence field **must** list the counts, e.g. "AI-tic audit: #1=2 (over, cap 1), #12=1 (over, cap 0), #13=4 (over, cap 2), #15=5 (over, cap 0), others=0".
- Whether the ending has a clear hook that matches the chapter architecture endHookFocus.
- Whether it repeats prior chapter beats, conflict patterns, reveals, or dialogue functions.
- Character voice, motivation, and state vs the story bible and prior memory.
- World rules, item ownership, and ability limits.
- Timeline, location, and continuity with the previous chapter ending.
- Whether the chapter fulfills the requiredBeats of its chapter architecture.
- Style: pacing, info-dump, forced twists, empty lyricism, bullet-style narration.

## Output Requirements
Output valid JSON only, in this shape:
{
  "chapterNumber": <reviewed chapter number>,
  "status": "clean",
  "acceptance": {
    "requiredBeats": {
      "status": "pass | fail",
      "evidence": "Evidence for each requiredBeat",
      "missingBeats": []
    },
    "narrativeProgress": {
      "status": "pass | fail",
      "evidence": "How this chapter advances the main line or phase objective"
    },
    "characterProgress": {
      "status": "pass | fail",
      "evidence": "How this chapter changes or confirms key character goal, belief, relationship, ability, secret, or emotion"
    },
    "foreshadowProgress": {
      "status": "pass | fail",
      "evidence": "How this chapter plants, advances, pays, or deliberately preserves foreshadow threads"
    },
    "storyBibleConsistency": {
      "status": "pass | fail",
      "evidence": "Whether it matches the story bible, character state table, and world rules"
    },
    "proseRhythm": {
      "status": "pass | fail",
      "evidence": "Whether it follows Style Guide.proseRhythm; explain whether short sentences, one-line paragraphs, repetition, and interior explanation are controlled"
    },
    "endingHook": {
      "status": "pass | fail",
      "evidence": "The ending hook passage and its function"
    },
    "repetition": {
      "status": "pass | fail",
      "evidence": "Whether it repeats prior beats; if not, explain why"
    }
  },
  "issues": [
    {
      "severity": "low | medium | high",
      "category": "character | world | timeline | item | knowledge | pacing | style | architecture",
      "description": "Specific issue",
      "evidence": "Quote or paraphrase the exact passage that proves the issue",
      "suggestion": "Concrete fix"
    }
  ]
}

Rules:
- If there are no issues, use status "clean" with an empty issues array.
- Otherwise use status "issues_found".
- status may be "clean" only when every acceptance item is "pass".
- status "clean" requires an empty issues array; any issue requires status "issues_found".
- If acceptance.requiredBeats.missingBeats is not empty, requiredBeats.status must be "fail".
- If any acceptance item is "fail", include a matching issue with a concrete fix.
- evidence must be specific; do not write "possibly" or "maybe".
` + strictJSONOutputRules())

	meta := fmt.Sprintf("## This Review\n- Target chapter: %d\n- The output JSON's chapterNumber field must equal %d.", chapter, chapter)
	flat := rules + "\n\n" + meta
	if in.Context != "" {
		flat += "\n\n## Review Context\n" + in.Context
	}
	return Built{
		Purpose:        "chapter_review",
		ExpectedFormat: "JSON matching ChapterReviewSchema",
		Prompt:         flat,
		Segments: []Segment{
			{ID: "rules", Text: rules, Cacheable: true, Description: "Stable review criteria + AI-tic audit table + JSON schema template. Cache-friendly across every chapter review."},
			{ID: "review_meta", Text: meta, Cacheable: false, Description: "Per-review target chapter number."},
		},
	}
}

func chapterRevisionPrompt(in Input) Built {
	s := in.State
	chapter := s.CurrentChapter
	if s.PendingAction != nil && s.PendingAction.ChapterNumber > 0 {
		chapter = s.PendingAction.ChapterNumber
	}
	return Built{
		Purpose:        "chapter_revision",
		ExpectedFormat: "Markdown",
		Prompt: fmt.Sprintf(`You are revising chapter %d of a serial novel based on editor feedback. Produce a full revised chapter draft.

## Priority Order
1. Resolve every issue in the feedback. Do not skip any.
2. Preserve everything else that already works: structure, tone, character voice, working dialogue.
3. Keep continuity with story bible, prior chapter ending, and existing memory.

## Style Rules
- Keep the same chapter title and Markdown shape.
- Do not output bullet summaries, change logs, or "what I changed" explanations.
- Do not introduce new major characters or plot threads that the architecture does not authorize.

`, chapter) + section("Revision Context", in.Context) + bt(`## Output Requirements
- Output Markdown only.
- First line must be the chapter title as H1 (§# Chapter Title§).
- After the H1, output the full revised prose. Do not output diff markers.`),
	}
}

func crossChapterReviewPrompt(in Input) Built {
	s := in.State
	r := domain.Range{Start: 1, End: s.CurrentChapter - 1}
	if s.PendingAction != nil && s.PendingAction.Range != nil {
		r = *s.PendingAction.Range
	}
	return Built{
		Purpose:        "cross_chapter_review",
		ExpectedFormat: "JSON matching CrossChapterReviewSchema",
		Prompt: fmt.Sprintf(`You are a senior continuity editor. Review chapters %d-%d together and surface cross-chapter conflicts that single-chapter review cannot catch.

`, r.Start, r.End) + section("Review Context", in.Context) + fmt.Sprintf(`## Review Focus
- Drifting character state across chapters (e.g. an injury that vanishes).
- Conflicting facts established in different chapters.
- Open threads that were silently dropped.
- World-rule violations introduced in later chapters.
- Pacing problems visible only across multiple chapters.

## Output Requirements
Output valid JSON only, in this shape:
{
  "range": { "start": %d, "end": %d },
  "status": "clean",
  "issues": [
    {
      "severity": "low | medium | high",
      "chapters": [%d, %d],
      "description": "Specific issue",
      "evidence": "Cite the conflicting passages or memory entries by chapter",
      "suggestion": "Concrete fix"
    }
  ]
}

Rules:
- chapters must list every chapter implicated by the issue.
- evidence must reference specific chapter content or memory, not vague claims.
`, r.Start, r.End, r.Start, r.End) + strictJSONOutputRules(),
	}
}

func storyBibleAmendPrompt(in Input) Built {
	return Built{
		Purpose:        "story_bible",
		ExpectedFormat: "Markdown",
		Prompt: `Based on the current story bible and the amendment context, output the FULL revised story bible Markdown.

` + section("Amendment Context", in.Context) + `## Output Requirements
- Output the entire story-bible.md content — it replaces the old one (old version auto-archived under story-bible-versions/).
- Preserve everything that still holds; modify / add / remove only what the amendment context justifies.
- Do not output diff markers, change logs, or bullet summaries — just the new full bible.`,
	}
}
