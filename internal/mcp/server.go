package mcp

import (
	"context"
	"fmt"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version is stamped by the build; it is reported to MCP hosts.
var Version = "0.1.0-dev"

// NewServer builds the MCP server with all tools and prompts registered.
func NewServer(cfg Config) *mcpsdk.Server {
	srv := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "autonovel", Version: Version}, nil)
	s := &server{cfg: cfg}
	s.registerTools(srv)
	registerPrompts(srv)
	return srv
}

type promptSpec struct {
	name, desc string
	args       []promptArg
	text       func(a map[string]string) string
}

type promptArg struct {
	name, desc string
	required   bool
}

func arg(a map[string]string, k string) string { return a[k] }

// argOr returns the argument or a default value.
func argOr(a map[string]string, k, d string) string {
	if v := a[k]; v != "" {
		return v
	}
	return d
}

func quoteJSON(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func registerPrompts(srv *mcpsdk.Server) {
	for _, p := range prompts() {
		spec := p
		var pargs []*mcpsdk.PromptArgument
		for _, a := range spec.args {
			pargs = append(pargs, &mcpsdk.PromptArgument{Name: a.name, Description: a.desc, Required: a.required})
		}
		srv.AddPrompt(&mcpsdk.Prompt{Name: spec.name, Description: spec.desc, Arguments: pargs},
			func(_ context.Context, req *mcpsdk.GetPromptRequest) (*mcpsdk.GetPromptResult, error) {
				var args map[string]string
				if req != nil && req.Params != nil {
					args = req.Params.Arguments
				}
				for _, a := range spec.args {
					if a.required && strings.TrimSpace(args[a.name]) == "" {
						return nil, fmt.Errorf("missing required argument %q", a.name)
					}
				}
				return &mcpsdk.GetPromptResult{Messages: []*mcpsdk.PromptMessage{{
					Role:    "user",
					Content: &mcpsdk.TextContent{Text: spec.text(args)},
				}}}, nil
			})
	}
}

func prompts() []promptSpec {
	return []promptSpec{
		{
			name: "nf-start", desc: "Start a brand new novel project under the configured workspace.",
			args: []promptArg{
				{"prompt", "User idea / premise / genre, in any language.", true},
				{"chapters", "First-batch architecture size. Defaults to 5. NOT the number of chapters to write this run.", false},
				{"length", "short=12 chapters, medium=100 chapters, long=open-ended.", false},
				{"totalChapters", "Explicit whole-book target chapter count. Overrides length.", false},
				{"chaptersPerRun", "Chapters to write before pausing at complete. Default 1.", false},
			},
			text: func(a map[string]string) string {
				chapters := argOr(a, "chapters", "5")
				perRun := argOr(a, "chaptersPerRun", "1")
				if a["totalChapters"] != "" || a["length"] != "" {
					planned := fmt.Sprintf(`, lengthPreset="%s"`, a["length"])
					if a["totalChapters"] != "" {
						planned = ", plannedTotalChapters=" + a["totalChapters"]
					}
					return fmt.Sprintf("Use the autonovel MCP server. Call start_novel_project with prompt=%s, targetChapters=%s, chaptersPerRun=%s%s. Per-run default is 1 chapter — DO NOT raise chaptersPerRun unless the user explicitly asked for multiple chapters in one run (e.g. \"一次写 5 章\"). Then enter the autonomous loop: read the current instruction/context, generate the requested content, write long artifacts to a project-local file, call submit_step_result with contentPath for long chapter/review/memory/architecture payloads, then call get_next_step for the next full instruction/context. STOP the loop when currentStep is \"complete\" — tell the user the run paused after the budgeted chapter(s) and they can ask to continue (which will call continue_novel_project). Show me the projectPath after start_novel_project returns.",
						quoteJSON(a["prompt"]), chapters, perRun, planned)
				}
				return fmt.Sprintf("Before calling start_novel_project, ask me to choose novel length: short (~12 chapters), medium (~100 chapters), or long/open-ended. After I choose, call start_novel_project with prompt=%s, targetChapters=%s, chaptersPerRun=%s, and the matching lengthPreset. Per-run default is 1 chapter — DO NOT raise chaptersPerRun unless I explicitly asked for multiple chapters in one run. Do not silently default an unspecified novel to 12 chapters.",
					quoteJSON(a["prompt"]), chapters, perRun)
			},
		},
		{
			name: "nf-continue", desc: "Resume a paused autonovel project for another batch of chapters.",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"chapters", "How many chapters to write this run. Defaults to 1.", false},
			},
			text: func(a map[string]string) string {
				return fmt.Sprintf("Use the autonovel MCP server. Call continue_novel_project with projectPath=%s, chaptersPerRun=%s. Then enter the autonomous loop: read each get_next_step instruction, generate the requested content (use contentPath for long artifacts), call submit_step_result, repeat. STOP the loop when currentStep is \"complete\" — the per-run budget has been spent; tell me the run paused and I can ask to continue again.",
					quoteJSON(a["projectPath"]), argOr(a, "chapters", "1"))
			},
		},
		{
			name: "nf-next", desc: "Continue the current autonovel workflow by one step.",
			args: []promptArg{{"projectPath", "Absolute path to the project.", true}},
			text: func(a map[string]string) string {
				return fmt.Sprintf("Use the autonovel MCP server. Call get_next_step with projectPath=%s. Read the returned instruction + context and produce the requested artifact. For long artifacts, write the artifact to a project-local file first and call submit_step_result with contentPath instead of inline content. The submit result is compact; call get_next_step again only if you need the next full instruction/context. Show me what step was advanced.",
					quoteJSON(a["projectPath"]))
			},
		},
		{
			name: "nf-list", desc: "List all autonovel projects in the workspace.",
			text: func(map[string]string) string {
				return "Use the autonovel MCP server: call list_projects with no arguments. Show me the result in a compact table (title, currentStep, chaptersWritten/plannedTotalChapters, updatedAt, projectPath)."
			},
		},
		{
			name: "nf-status", desc: "Show a one-screen status for an autonovel project.",
			args: []promptArg{{"projectPath", "Absolute path to the project.", true}},
			text: func(a map[string]string) string {
				return fmt.Sprintf("Use the autonovel MCP server: call get_project_status with projectPath=%s. Summarize: title, current step, chapters written, open threads count, latest review verdict.",
					quoteJSON(a["projectPath"]))
			},
		},
		{
			name: "nf-review-chapter", desc: "Run a single-chapter editorial review.",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"chapterNumber", "Chapter number to review.", true},
			},
			text: func(a map[string]string) string {
				return fmt.Sprintf("Use the autonovel MCP server: call review_chapter with projectPath=%s, chapterNumber=%s. Read the returned instruction + context, produce the JSON chapter review, write it to a project-local file, then call submit_step_result with step=\"chapter_review\" and contentPath. The submit result is compact; call get_next_step only if you need the resumed full instruction/context. Summarize the findings for me.",
					quoteJSON(a["projectPath"]), a["chapterNumber"])
			},
		},
		{
			name: "nf-revise-chapter", desc: "Revise a chapter based on review feedback or new instructions.",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"chapterNumber", "Chapter number to revise.", true},
				{"feedback", "Optional revision feedback.", false},
			},
			text: func(a map[string]string) string {
				fb := ""
				if a["feedback"] != "" {
					fb = ", feedback=" + quoteJSON(a["feedback"])
				}
				return fmt.Sprintf("Use the autonovel MCP server: call revise_chapter with projectPath=%s, chapterNumber=%s%s. Read the returned instruction + context, produce the revised Markdown chapter, write it to a project-local file, then call submit_step_result with step=\"chapter_revision\" and contentPath. The submit result is compact; call get_next_step only if you need the next full instruction/context. Confirm the previous version was archived.",
					quoteJSON(a["projectPath"]), a["chapterNumber"], fb)
			},
		},
		{
			name: "nf-cross-review", desc: "Cross-chapter continuity review over a range.",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"start", "First chapter of the range.", false},
				{"end", "Last chapter of the range.", false},
			},
			text: func(a map[string]string) string {
				rng := ""
				if a["start"] != "" && a["end"] != "" {
					rng = fmt.Sprintf(", start=%s, end=%s", a["start"], a["end"])
				}
				return fmt.Sprintf("Use the autonovel MCP server: call cross_chapter_review with projectPath=%s%s. Read the returned instruction + context, produce the JSON cross-chapter review, write it to a project-local file, then call submit_step_result with step=\"cross_chapter_review\" and contentPath. The submit result is compact; call get_next_step only if you need the resumed full instruction/context. Summarize verdict and any issues.",
					quoteJSON(a["projectPath"]), rng)
			},
		},
		{
			name: "nf-retrieve", desc: "Lexical retrieval over a project (BM25).",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"query", "Search text.", true},
			},
			text: func(a map[string]string) string {
				return fmt.Sprintf("Use the autonovel MCP server: call retrieve with projectPath=%s, query=%s, topK=8. List the hits with chapter attribution and short excerpts.",
					quoteJSON(a["projectPath"]), quoteJSON(a["query"]))
			},
		},
		{
			name: "nf-amend-bible", desc: "Amend the story bible with new content (previous version auto-archived).",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"reason", "What to change.", false},
			},
			text: func(a map[string]string) string {
				reason := argOr(a, "reason", "(no specific reason supplied — ask the user what to change)")
				return fmt.Sprintf("Use the autonovel MCP server. First call get_project_status with projectPath=%s to confirm the project exists, then read the current story-bible.md (you may use the host's filesystem tools). Apply the following amendment intent and produce a complete revised story bible Markdown:\n\n%s\n\nThen call amend_story_bible with projectPath=%s and the new content. Confirm the archived version path.",
					quoteJSON(a["projectPath"]), reason, quoteJSON(a["projectPath"]))
			},
		},
		{
			name: "nf-threads", desc: "Show foreshadow threads for a project.",
			args: []promptArg{
				{"projectPath", "Absolute path to the project.", true},
				{"status", "planted | building | paid | dropped", false},
			},
			text: func(a map[string]string) string {
				st := ""
				if a["status"] != "" {
					st = fmt.Sprintf(", status=%q", a["status"])
				}
				return fmt.Sprintf("Use the autonovel MCP server: call list_threads with projectPath=%s%s. Show me the threads as a compact list: id, status, plantedAt, plannedPayoffAt (if set), description.",
					quoteJSON(a["projectPath"]), st)
			},
		},
	}
}
