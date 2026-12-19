// Package workflow holds the state machine that drives a novel project through
// its steps, plus the context builder that packs project files into prompts.
package workflow

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/retrieval"
	"github.com/quocnguyen/autonovel/internal/store"
)

// ContextPurpose selects which project files are packed into a prompt.
type ContextPurpose string

const (
	PurposeChapterGeneration     ContextPurpose = "chapter_generation"
	PurposeStyleGuide            ContextPurpose = "style_guide"
	PurposeArchitectureExtension ContextPurpose = "architecture_extension"
	PurposeMemoryExtraction      ContextPurpose = "memory_extraction"
	PurposeContinuityReview      ContextPurpose = "continuity_review"
	PurposeRevision              ContextPurpose = "revision"
	PurposeChapterReview         ContextPurpose = "chapter_review"
	PurposeCrossChapterReview    ContextPurpose = "cross_chapter_review"
)

// ContextInput describes one context build.
type ContextInput struct {
	ProjectPath string
	Purpose     ContextPurpose
	Chapter     int
	Range       *domain.Range
	Feedback    string
}

// truncateRunes keeps the last (tail=true) or first n runes, matching JS slice on code units closely enough for prompts.
func head(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}

func formatThreadLines(threads []domain.Thread) string {
	var lines []string
	for _, t := range store.ActiveThreads(threads) {
		flags := []string{
			"#" + t.ID,
			"status=" + string(t.Status),
			fmt.Sprintf("planted=ch%d", t.PlantedAt),
		}
		if t.PlannedPayoffAt != nil {
			flags = append(flags, fmt.Sprintf("payoff=ch%d", *t.PlannedPayoffAt))
		}
		if t.LastTouchedAt != t.PlantedAt {
			flags = append(flags, fmt.Sprintf("touched=ch%d", t.LastTouchedAt))
		}
		lines = append(lines, fmt.Sprintf("- %s  (%s)", t.Description, strings.Join(flags, ", ")))
	}
	return strings.Join(lines, "\n")
}

// volumePacingSection renders the pacing board for a volume, or all boards if none matches.
func volumePacingSection(pacingJSON, volumeID string) string {
	if pacingJSON == "" {
		return ""
	}
	var boards []domain.VolumePacingBoard
	if err := json.Unmarshal([]byte(pacingJSON), &boards); err != nil {
		return "## Volume Pacing Board\n" + pacingJSON
	}
	var payload any = boards
	if volumeID != "" {
		for _, b := range boards {
			if b.VolumeID == volumeID {
				payload = b
				break
			}
		}
	}
	data, _ := json.MarshalIndent(payload, "", "  ")
	return "## Volume Pacing Board\n" + string(data)
}

func chapterArchitectureList(chaptersJSON string) []domain.ChapterArchitecture {
	var chapters []domain.ChapterArchitecture
	_ = json.Unmarshal([]byte(chaptersJSON), &chapters)
	return chapters
}

func findChapter(chapters []domain.ChapterArchitecture, n int) *domain.ChapterArchitecture {
	for i := range chapters {
		if chapters[i].ChapterNumber == n {
			return &chapters[i]
		}
	}
	return nil
}

// BuildContext packs the project files relevant to a purpose.
func BuildContext(in ContextInput) string {
	p := in.ProjectPath
	var parts []string
	metadata := store.ReadOptional(filepath.Join(p, "novel.json"))
	storyBible := store.ReadOptional(filepath.Join(p, "story-bible.md"))
	styleGuide := store.ReadOptional(filepath.Join(p, "style-guide.json"))
	chaptersJSON := store.ReadOptional(filepath.Join(p, "architecture/chapters.json"))
	charactersJSON := store.ReadOptional(filepath.Join(p, "characters.json"))
	pacingJSON := store.ReadOptional(filepath.Join(p, "architecture/volume-pacing.json"))

	if metadata != "" {
		parts = append(parts, "## Novel Metadata\n"+metadata)
	}
	if storyBible != "" {
		parts = append(parts, "## Story Bible\n"+head(storyBible, 4000))
	}
	if styleGuide != "" {
		parts = append(parts, "## Style Guide\n"+styleGuide)
	}
	if charactersJSON != "" {
		parts = append(parts, "## Character State Table\n"+charactersJSON)
	}

	threads := store.LoadThreads(p)

	switch in.Purpose {
	case PurposeChapterGeneration:
		if in.Chapter > 0 {
			chapters := chapterArchitectureList(chaptersJSON)
			var query []string
			if ch := findChapter(chapters, in.Chapter); ch != nil {
				data, _ := json.MarshalIndent(ch, "", "  ")
				parts = append(parts, "## Current Chapter Architecture\n"+string(data))
				if s := volumePacingSection(pacingJSON, ch.VolumeID); s != "" {
					parts = append(parts, s)
				}
				query = append(query, ch.Title, ch.Summary, strings.Join(ch.RequiredBeats, " "))
			}
			if in.Chapter > 1 {
				if prev := store.ReadChapter(p, in.Chapter-1); prev != "" {
					parts = append(parts, "## Previous Chapter Ending\n"+tail(prev, 1600))
				}
				if mem := store.ReadMemory(p, in.Chapter-1); mem != "" {
					parts = append(parts, "## Previous Chapter Memory\n"+mem)
				}
				if q := strings.TrimSpace(strings.Join(query, " ")); q != "" {
					hits := retrieval.Search(p, q, retrieval.Options{
						TopK:         5,
						ChapterRange: &[2]int{1, in.Chapter - 1},
					})
					if formatted := retrieval.FormatHits(hits); formatted != "" {
						parts = append(parts, "## Retrieved Relevant Snippets (lexical, BM25-style)\n"+formatted)
					}
				}
				if lines := formatThreadLines(threads); lines != "" {
					parts = append(parts, "## Active Foreshadow Threads (do not silently drop or contradict)\n"+lines)
				}
			}
		}

	case PurposeMemoryExtraction:
		if in.Chapter > 0 {
			if ch := store.ReadChapter(p, in.Chapter); ch != "" {
				parts = append(parts, "## Current Chapter\n"+ch)
			}
		}

	case PurposeContinuityReview:
		if chaptersJSON != "" {
			parts = append(parts, "## Chapter Architecture List\n"+chaptersJSON)
		}
		var mem []string
		for i := 1; i <= 20; i++ {
			if m := store.ReadMemory(p, i); m != "" {
				mem = append(mem, fmt.Sprintf("### Chapter %d\n%s", i, m))
			}
		}
		if len(mem) > 0 {
			parts = append(parts, "## Memory Cards\n"+strings.Join(mem, "\n"))
		}

	case PurposeArchitectureExtension:
		if chaptersJSON != "" {
			parts = append(parts, "## Existing Chapter Architecture List\n"+chaptersJSON)
		}
		if pacingJSON != "" {
			parts = append(parts, "## Existing Volume Pacing Boards\n"+pacingJSON)
		}
		start := max(1, in.Chapter-5)
		end := max(0, in.Chapter-1)
		var mem []string
		for i := start; i <= end; i++ {
			if m := store.ReadMemory(p, i); m != "" {
				mem = append(mem, fmt.Sprintf("### Chapter %d Memory\n%s", i, m))
			}
		}
		if len(mem) > 0 {
			parts = append(parts, "## Recent Memory Cards\n"+strings.Join(mem, "\n"))
		}
		if lines := formatThreadLines(threads); lines != "" {
			parts = append(parts, "## Active Foreshadow Threads\n"+lines)
		}

	case PurposeChapterReview:
		if in.Chapter > 0 {
			if ch := findChapter(chapterArchitectureList(chaptersJSON), in.Chapter); ch != nil {
				data, _ := json.MarshalIndent(ch, "", "  ")
				parts = append(parts, "## Target Chapter Architecture\n"+string(data))
				if s := volumePacingSection(pacingJSON, ch.VolumeID); s != "" {
					parts = append(parts, s)
				}
			}
			if text := store.ReadChapter(p, in.Chapter); text != "" {
				parts = append(parts, fmt.Sprintf("## Chapter %d Text\n%s", in.Chapter, text))
			}
			if in.Chapter > 1 {
				if m := store.ReadMemory(p, in.Chapter-1); m != "" {
					parts = append(parts, "## Previous Chapter Memory\n"+m)
				}
			}
		}

	case PurposeRevision:
		if in.Chapter > 0 {
			if text := store.ReadChapter(p, in.Chapter); text != "" {
				parts = append(parts, "## Current Chapter Text\n"+text)
			}
			if ch := findChapter(chapterArchitectureList(chaptersJSON), in.Chapter); ch != nil {
				if s := volumePacingSection(pacingJSON, ch.VolumeID); s != "" {
					parts = append(parts, s)
				}
			}
			review := store.ReadOptional(filepath.Join(p, "reviews/chapter", store.ChapterReviewFileName(in.Chapter)))
			if review != "" {
				parts = append(parts, "## Editor Review\n"+review)
			}
			if in.Feedback != "" {
				parts = append(parts, "## Additional Feedback\n"+in.Feedback)
			}
			if in.Chapter > 1 {
				if prev := store.ReadChapter(p, in.Chapter-1); prev != "" {
					parts = append(parts, "## Previous Chapter Ending\n"+tail(prev, 1600))
				}
			}
		}

	case PurposeCrossChapterReview:
		if in.Range != nil {
			if chaptersJSON != "" {
				parts = append(parts, "## Chapter Architecture List\n"+chaptersJSON)
			}
			var mem, tails []string
			for i := in.Range.Start; i <= in.Range.End; i++ {
				if m := store.ReadMemory(p, i); m != "" {
					mem = append(mem, fmt.Sprintf("### Chapter %d Memory\n%s", i, m))
				}
			}
			for i := in.Range.Start; i <= in.Range.End; i++ {
				if c := store.ReadChapter(p, i); c != "" {
					tails = append(tails, fmt.Sprintf("### Chapter %d Last 800 Chars\n%s", i, tail(c, 800)))
				}
			}
			if len(mem) > 0 {
				parts = append(parts, "## Memory Cards In Range\n"+strings.Join(mem, "\n"))
			}
			if len(tails) > 0 {
				parts = append(parts, "## Chapter Tails\n"+strings.Join(tails, "\n"))
			}
		}
	}

	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}
