// Package retrieval is a small lexical (BM25) index over chapters, story bible
// sections and memory cards. It replaces the minisearch index used by the
// TypeScript version; the persisted format is our own, so old indexes are
// rebuilt on demand.
package retrieval

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/quocnguyen/autonovel/internal/domain"
)

const indexPath = ".index/lexical.json"

// Doc is one indexed passage.
type Doc struct {
	ID            string `json:"id"`
	Type          string `json:"type"` // chapter | bible | memory
	ChapterNumber int    `json:"chapterNumber,omitempty"`
	Section       string `json:"section,omitempty"`
	Text          string `json:"text"`
}

// Hit is a search result with its BM25 score.
type Hit struct {
	Doc
	Score float64 `json:"score"`
}

// Options controls Search.
type Options struct {
	TopK         int
	Types        []string
	ChapterRange *[2]int // inclusive start, end
}

// Tokenize splits mixed Chinese and Latin text. Latin/digit runs are emitted
// whole and lowercased; each CJK character is emitted as a unigram plus an
// overlapping bigram with the next CJK character.
func Tokenize(text string) []string {
	var tokens []string
	var alnum strings.Builder
	flush := func() {
		if alnum.Len() > 0 {
			tokens = append(tokens, alnum.String())
			alnum.Reset()
		}
	}
	runes := []rune(strings.ToLower(text))
	for i, r := range runes {
		switch {
		case isCJK(r):
			flush()
			tokens = append(tokens, string(r))
			if i+1 < len(runes) && isCJK(runes[i+1]) {
				tokens = append(tokens, string([]rune{r, runes[i+1]}))
			}
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			alnum.WriteRune(r)
		default:
			flush()
		}
	}
	flush()
	return tokens
}

func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || (r >= 0x3400 && r <= 0x9FFF) // covers the TS range 㐀-鿿
}

var paragraphSplit = regexp.MustCompile(`\n\s*\n+`)

const (
	paragraphMinChars = 40
	paragraphMaxChars = 600
)

// ChunkChapter splits chapter markdown into paragraph docs.
func ChunkChapter(chapter int, markdown string) []Doc {
	stripped := markdown
	if strings.HasPrefix(stripped, "#") {
		if i := strings.Index(stripped, "\n"); i >= 0 {
			stripped = stripped[i+1:]
		} else {
			stripped = ""
		}
	}
	var merged []string
	for _, part := range paragraphSplit.Split(stripped, -1) {
		t := strings.TrimSpace(part)
		if t == "" {
			continue
		}
		if len([]rune(t)) < paragraphMinChars && len(merged) > 0 {
			merged[len(merged)-1] += "\n" + t
		} else {
			merged = append(merged, t)
		}
	}
	var docs []Doc
	idx := 0
	for _, p := range merged {
		runes := []rune(p)
		for start := 0; start < len(runes); start += paragraphMaxChars {
			end := min(start+paragraphMaxChars, len(runes))
			docs = append(docs, Doc{
				ID:            fmt.Sprintf("chapter:%d:p:%d", chapter, idx),
				Type:          "chapter",
				ChapterNumber: chapter,
				Text:          string(runes[start:end]),
			})
			idx++
		}
	}
	return docs
}

// ChunkStoryBible splits the bible on "## " headings.
func ChunkStoryBible(markdown string) []Doc {
	var docs []Doc
	parts := splitHeadings(markdown)
	for i, section := range parts {
		t := strings.TrimSpace(section)
		if t == "" {
			continue
		}
		heading := fmt.Sprintf("section-%d", i)
		body := ""
		if nl := strings.Index(t, "\n"); nl >= 0 {
			heading = strings.TrimSpace(t[:nl])
			body = strings.TrimSpace(t[nl+1:])
		}
		if body == "" {
			continue
		}
		docs = append(docs, Doc{
			ID:      fmt.Sprintf("bible:%d:%s", i, heading),
			Type:    "bible",
			Section: heading,
			Text:    heading + "\n" + body,
		})
	}
	return docs
}

// splitHeadings splits at lines beginning with "## " (like /^##\s+/m).
func splitHeadings(markdown string) []string {
	re := regexp.MustCompile(`(?m)^##\s+`)
	locs := re.FindAllStringIndex(markdown, -1)
	if len(locs) == 0 {
		return []string{markdown}
	}
	out := []string{markdown[:locs[0][0]]}
	for i, loc := range locs {
		end := len(markdown)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		out = append(out, markdown[loc[1]:end])
	}
	return out
}

// ChunkMemoryCard renders a memory card as one searchable doc.
func ChunkMemoryCard(chapter int, c domain.MemoryCard) []Doc {
	lines := []string{fmt.Sprintf("chapter %d summary", chapter), c.Summary}
	for _, e := range c.KeyEvents {
		lines = append(lines, "event: "+e)
	}
	for _, f := range c.Facts {
		lines = append(lines, fmt.Sprintf("fact: %s %s %s", f.Subject, f.Predicate, f.Object))
	}
	for _, s := range c.StateChanges {
		lines = append(lines, fmt.Sprintf("state: %s %s -> %s", s.Entity, s.Before, s.After))
	}
	for _, e := range c.Entities {
		lines = append(lines, fmt.Sprintf("entity %s: %s - %s", e.Type, e.Name, e.State))
	}
	for _, t := range c.OpenThreads {
		lines = append(lines, "open: "+t)
	}
	return []Doc{{
		ID:            fmt.Sprintf("memory:%d", chapter),
		Type:          "memory",
		ChapterNumber: chapter,
		Text:          strings.Join(lines, "\n"),
	}}
}

type indexFile struct {
	Docs []Doc `json:"docs"`
}

func load(projectPath string) []Doc {
	raw, err := os.ReadFile(filepath.Join(projectPath, indexPath))
	if err != nil {
		return nil
	}
	var f indexFile
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	return f.Docs
}

func save(projectPath string, docs []Doc) error {
	full := filepath.Join(projectPath, indexPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(indexFile{Docs: docs})
	if err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o644)
}

// upsert drops docs matching remove and appends the new ones.
func upsert(projectPath string, remove func(id string) bool, add []Doc) error {
	var kept []Doc
	for _, d := range load(projectPath) {
		if !remove(d.ID) {
			kept = append(kept, d)
		}
	}
	return save(projectPath, append(kept, add...))
}

// IndexChapter replaces the chapter's paragraphs in the index.
func IndexChapter(projectPath string, chapter int, markdown string) error {
	prefix := fmt.Sprintf("chapter:%d:", chapter)
	return upsert(projectPath, func(id string) bool { return strings.HasPrefix(id, prefix) }, ChunkChapter(chapter, markdown))
}

// IndexStoryBible replaces all bible sections in the index.
func IndexStoryBible(projectPath, markdown string) error {
	return upsert(projectPath, func(id string) bool { return strings.HasPrefix(id, "bible:") }, ChunkStoryBible(markdown))
}

// IndexMemoryCard replaces the chapter's memory doc.
func IndexMemoryCard(projectPath string, chapter int, c domain.MemoryCard) error {
	id := fmt.Sprintf("memory:%d", chapter)
	return upsert(projectPath, func(d string) bool { return d == id }, ChunkMemoryCard(chapter, c))
}

// RemoveChapter drops a chapter's paragraphs from the index.
func RemoveChapter(projectPath string, chapter int) error {
	prefix := fmt.Sprintf("chapter:%d:", chapter)
	return upsert(projectPath, func(id string) bool { return strings.HasPrefix(id, prefix) }, nil)
}

// RemoveMemoryCard drops a chapter's memory doc from the index.
func RemoveMemoryCard(projectPath string, chapter int) error {
	id := fmt.Sprintf("memory:%d", chapter)
	return upsert(projectPath, func(d string) bool { return d == id }, nil)
}

// Search runs BM25 over the index. Any query token may match (OR semantics).
func Search(projectPath, query string, opt Options) []Hit {
	if strings.TrimSpace(query) == "" {
		return nil
	}
	topK := opt.TopK
	if topK == 0 {
		topK = 6
	}
	var pool []Doc
	for _, d := range load(projectPath) {
		if len(opt.Types) > 0 && !contains(opt.Types, d.Type) {
			continue
		}
		if opt.ChapterRange != nil && d.Type != "bible" {
			if d.ChapterNumber < opt.ChapterRange[0] || d.ChapterNumber > opt.ChapterRange[1] {
				continue
			}
		}
		pool = append(pool, d)
	}
	if len(pool) == 0 {
		return nil
	}

	// Term statistics over the filtered pool.
	tokenized := make([][]string, len(pool))
	df := map[string]int{}
	totalLen := 0
	for i, d := range pool {
		toks := Tokenize(d.Text)
		tokenized[i] = toks
		totalLen += len(toks)
		seen := map[string]bool{}
		for _, t := range toks {
			if !seen[t] {
				seen[t] = true
				df[t]++
			}
		}
	}
	avgLen := float64(totalLen) / float64(len(pool))
	if avgLen == 0 {
		avgLen = 1
	}
	const k1, b = 1.2, 0.7
	n := float64(len(pool))

	queryTerms := map[string]bool{}
	for _, t := range Tokenize(query) {
		queryTerms[t] = true
	}

	var hits []Hit
	for i, toks := range tokenized {
		tf := map[string]int{}
		for _, t := range toks {
			tf[t]++
		}
		score := 0.0
		dl := float64(len(toks))
		for term := range queryTerms {
			f := float64(tf[term])
			if f == 0 {
				continue
			}
			idf := math.Log(1 + (n-float64(df[term])+0.5)/(float64(df[term])+0.5))
			score += idf * (f * (k1 + 1)) / (f + k1*(1-b+b*dl/avgLen))
		}
		if score > 0 {
			hits = append(hits, Hit{Doc: pool[i], Score: score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	if len(hits) > topK {
		hits = hits[:topK]
	}
	return hits
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// FormatHits renders hits as markdown sections for prompt context.
func FormatHits(hits []Hit) string {
	var parts []string
	for _, h := range hits {
		var tag string
		switch h.Type {
		case "chapter":
			tag = fmt.Sprintf("Chapter %d", h.ChapterNumber)
		case "memory":
			tag = fmt.Sprintf("Chapter %d Memory", h.ChapterNumber)
		default:
			tag = "Bible: " + h.Section
		}
		parts = append(parts, fmt.Sprintf("### %s (score %.2f)\n%s", tag, h.Score, h.Text))
	}
	return strings.Join(parts, "\n\n")
}
