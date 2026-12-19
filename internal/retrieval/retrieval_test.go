package retrieval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenizeMixesCJKAndLatin(t *testing.T) {
	got := Tokenize("陈青云走 Hello42")
	want := map[string]bool{"陈": true, "陈青": true, "青": true, "青云": true, "云": true, "云走": true, "走": true, "hello42": true}
	for _, tok := range got {
		delete(want, tok)
	}
	if len(want) != 0 {
		t.Fatalf("missing tokens %v in %v", want, got)
	}
}

func TestSearchRanksPhraseMatchFirst(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".index"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := IndexChapter(dir, 1, "# One\n\n陈青云在雨里走过旧站台，手里握着一封旧信。"); err != nil {
		t.Fatal(err)
	}
	if err := IndexChapter(dir, 2, "# Two\n\n林岚在码头等船，天色很暗，没有人说话。"); err != nil {
		t.Fatal(err)
	}
	hits := Search(dir, "陈青云", Options{TopK: 3})
	if len(hits) == 0 || hits[0].ChapterNumber != 1 {
		t.Fatalf("top hit = %+v, want chapter 1", hits)
	}
	none := Search(dir, "龙王", Options{TopK: 3})
	if len(none) != 0 {
		t.Fatalf("unexpected hits for absent term: %+v", none)
	}
}

func TestChunkStoryBibleSplitsOnHeadings(t *testing.T) {
	docs := ChunkStoryBible("# Title\n\n## Core\nA detective.\n\n## World\nFog everywhere.")
	if len(docs) != 2 {
		t.Fatalf("docs = %d, want 2", len(docs))
	}
	if !strings.HasPrefix(docs[0].Text, "Core\n") {
		t.Fatalf("first section = %q", docs[0].Text)
	}
}
