package cli

// End-to-end port of scripts/e2e.sh: drives the full workflow through the CLI
// with the deterministic fixtures in testdata/fixtures. No LLM involved.

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quocnguyen/autonovel/internal/store"
)

const fixtures = "../../testdata/fixtures"

// run invokes the CLI and decodes its JSON output into v (if non-nil).
func run(t *testing.T, cwd string, v any, args ...string) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := Run(args, cwd, &out); err != nil {
		t.Fatalf("autonovel %s: %v", strings.Join(args, " "), err)
	}
	if v != nil {
		if err := json.Unmarshal(out.Bytes(), v); err != nil {
			t.Fatalf("decode output of %v: %v\n%s", args, err, out.String())
		}
	}
	return out.Bytes()
}

type submitOut struct {
	Validation struct {
		OK      bool   `json:"ok"`
		Message string `json:"message"`
	} `json:"validation"`
	State struct {
		ProjectPath string `json:"projectPath"`
		CurrentStep string `json:"currentStep"`
	} `json:"state"`
}

func submit(t *testing.T, cwd, project, step, file string) submitOut {
	t.Helper()
	var o submitOut
	run(t, cwd, &o, "submit", project, "--step", step, "--file", filepath.Join(fixtures, file))
	if !o.Validation.OK {
		t.Fatalf("%s not accepted: %s", step, o.Validation.Message)
	}
	return o
}

func TestEndToEndWorkflow(t *testing.T) {
	cwd := t.TempDir()

	var start struct {
		State struct {
			ProjectPath string `json:"projectPath"`
		} `json:"state"`
	}
	// --chapters-per-run 2: the default budget of 1 pauses at "complete" after
	// chapter 1. The TypeScript e2e.sh omits this flag and fails at step 8
	// for the same reason, so the Go port keeps the default and the test opts in.
	run(t, cwd, &start, "start", "--prompt", "凡人觉醒上古剑灵的修真故事", "--chapters", "2", "--total-chapters", "2", "--output", "novels", "--chapters-per-run", "2")
	project := start.State.ProjectPath
	if _, err := os.Stat(project); err != nil {
		t.Fatalf("project not created: %v", err)
	}

	// novel_metadata renames the project to the title slug; follow the new path.
	meta := submit(t, cwd, project, "novel_metadata", "novel.json")
	project = meta.State.ProjectPath
	if _, err := os.Stat(filepath.Join(project, "novel.json")); err != nil {
		t.Fatalf("novel.json missing after rename: %v", err)
	}

	submit(t, cwd, project, "story_bible", "bible.md")
	submit(t, cwd, project, "style_guide", "style-guide.json")
	submit(t, cwd, project, "architecture", "architecture.json")

	chapters := store.ReadJSONArray[map[string]any](project, "architecture/chapters.json")
	withTarget := 0
	for _, c := range chapters {
		if c["targetWords"] == float64(1500) {
			withTarget++
		}
	}
	if withTarget < 2 {
		t.Fatalf("targetWords not preserved in chapters.json")
	}

	// Chapter 1: write, review (clean), memory card.
	submit(t, cwd, project, "chapter", "ch-1.md")
	submit(t, cwd, project, "chapter_review", "review-1-clean.json")
	submit(t, cwd, project, "memory_card", "mem-1.json")
	if n := len(store.LoadThreads(project)); n != 3 {
		t.Fatalf("threads after chapter 1 = %d, want 3", n)
	}

	// Context for chapter 2 must carry threads and retrieval snippets.
	ctxOut := string(run(t, cwd, nil, "context", project, "--purpose", "chapter_generation", "--chapter", "2"))
	if !strings.Contains(ctxOut, "Active Foreshadow Threads") {
		t.Fatal("active threads not injected into chapter 2 context")
	}
	if !strings.Contains(ctxOut, "Retrieved Relevant Snippets") {
		t.Fatal("retrieval snippets not injected into chapter 2 context")
	}

	// Chapter 2 and the rest of the loop.
	submit(t, cwd, project, "chapter", "ch-2.md")
	submit(t, cwd, project, "chapter_review", "review-2-clean.json")
	submit(t, cwd, project, "memory_card", "mem-2.json")

	var building []map[string]any
	run(t, cwd, &building, "threads", project, "--status", "building")
	if len(building) < 1 {
		t.Fatal("expected a thread in building after chapter 2")
	}

	next := struct {
		CurrentStep string `json:"currentStep"`
	}{}
	run(t, cwd, &next, "next", project)
	if next.CurrentStep != "continuity_review" {
		t.Fatalf("next step = %s, want continuity_review", next.CurrentStep)
	}
	final := submit(t, cwd, project, "continuity_review", "continuity.json")
	if final.State.CurrentStep != "complete" {
		t.Fatalf("workflow step after continuity = %s, want complete", final.State.CurrentStep)
	}

	// Retrieval smoke.
	var hits struct {
		Hits []map[string]any `json:"hits"`
	}
	run(t, cwd, &hits, "retrieve", project, "--query", "昆吾", "--top-k", "8")
	if len(hits.Hits) < 2 {
		t.Fatalf("retrieve '昆吾' hits = %d, want >= 2", len(hits.Hits))
	}

	// Fork, amend the bible on the fork, delete chapter 2, redo metadata.
	var fork struct {
		NewProjectPath string `json:"newProjectPath"`
	}
	run(t, cwd, &fork, "fork", project, "--label", "branch-a")
	forkPath := fork.NewProjectPath
	if _, err := os.Stat(filepath.Join(forkPath, "chapters", "001.md")); err != nil {
		t.Fatalf("fork did not copy chapter 1: %v", err)
	}

	bible := filepath.Join(t.TempDir(), "new-bible.md")
	if err := os.WriteFile(bible, []byte("# 故事圣经 v2\n\n## 核心人物\n- 陈青云：少年剑修。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var amended struct {
		ArchivedPath string `json:"archivedPath"`
	}
	run(t, cwd, &amended, "amend-bible", forkPath, "--file", bible, "--reason", "test")
	if amended.ArchivedPath == "" {
		t.Fatal("amend-bible did not archive prior version")
	}

	run(t, cwd, nil, "delete-chapter", forkPath, "--chapter", "2")
	if _, err := os.Stat(filepath.Join(forkPath, "chapters", "002.md")); !os.IsNotExist(err) {
		t.Fatal("chapter 2 still exists after delete-chapter")
	}

	var redo struct {
		CurrentStep string `json:"currentStep"`
	}
	run(t, cwd, &redo, "redo", forkPath, "--step", "novel_metadata")
	if redo.CurrentStep != "novel_metadata" {
		t.Fatalf("redo step = %s", redo.CurrentStep)
	}
	if _, err := os.Stat(filepath.Join(forkPath, "novel.json")); !os.IsNotExist(err) {
		t.Fatal("novel.json should be gone after redo")
	}

	var projects []map[string]any
	run(t, cwd, &projects, "list", "--output", "novels")
	if len(projects) < 2 {
		t.Fatalf("list returned %d projects, want >= 2", len(projects))
	}
}
