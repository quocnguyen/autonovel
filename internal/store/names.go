package store

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// pinyinFallback keeps the TypeScript slug table: a few CJK characters map to
// romanised words so project directory names stay ASCII-friendly.
var pinyinFallback = map[rune]string{
	'星': "xing",
	'火': "huo",
	'长': "chang",
	'夜': "ye",
}

var nonWordRun = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// MakeProjectSlug mirrors makeProjectSlug in fileNames.ts.
func MakeProjectSlug(title string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(title) {
		if word, ok := pinyinFallback[r]; ok {
			b.WriteString("-" + word + "-")
		} else {
			b.WriteRune(r)
		}
	}
	decomposed, _, err := transform.String(
		transform.Chain(norm.NFKD, runes.Remove(runes.In(unicode.Mn))),
		b.String(),
	)
	if err != nil {
		decomposed = b.String()
	}
	slug := nonWordRun.ReplaceAllString(strings.ToLower(decomposed), "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return fmt.Sprintf("novel-%d", time.Now().UnixMilli())
	}
	return slug
}

// PadChapter returns the three-digit chapter number, or an error for invalid input.
func PadChapter(n int) (string, error) {
	if n <= 0 {
		return "", fmt.Errorf("invalid chapter number: %d", n)
	}
	return fmt.Sprintf("%03d", n), nil
}

func mustPad(n int) string {
	s, err := PadChapter(n)
	if err != nil {
		panic(err)
	}
	return s
}

// ChapterFileName is e.g. "001.md".
func ChapterFileName(n int) string { return mustPad(n) + ".md" }

// MemoryFileName is e.g. "chapter-001.json".
func MemoryFileName(n int) string { return "chapter-" + mustPad(n) + ".json" }

// ChapterReviewFileName is e.g. "chapter-001.json".
func ChapterReviewFileName(n int) string { return "chapter-" + mustPad(n) + ".json" }

// CrossChapterReviewFileName is e.g. "cross-001-003.json".
func CrossChapterReviewFileName(start, end int) string {
	return "cross-" + mustPad(start) + "-" + mustPad(end) + ".json"
}

// VersionTimestamp makes an ISO timestamp safe for file names.
func VersionTimestamp(ts string) string {
	return strings.NewReplacer(":", "-", ".", "-").Replace(ts)
}

// ChapterVersionFileName is e.g. "001.2026-12-19T09-00-00-000Z.md".
func ChapterVersionFileName(n int, ts string) string {
	return mustPad(n) + "." + VersionTimestamp(ts) + ".md"
}

// StoryBibleVersionFileName is e.g. "story-bible.<ts>.md".
func StoryBibleVersionFileName(ts string) string {
	return "story-bible." + VersionTimestamp(ts) + ".md"
}
