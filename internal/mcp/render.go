// Package mcp exposes autonovel to MCP hosts. Tool results are compact
// markdown by default; verbose=true appends the raw JSON.
package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/workflow"
)

// previewChars bounds inline instruction/context size; larger payloads are
// written to .agent-recovery/mcp-context and referenced by path.
const previewChars = 8000

type bullet struct {
	Icon, Label, Value string
}

type section struct {
	Heading, Body, Language string
}

type toolResult struct {
	Status   string // success | error | info
	Title    string
	Bullets  []bullet
	Sections []section
	Verbose  bool
	Raw      any
}

func statusIcon(s string) string {
	switch s {
	case "error":
		return "❌"
	case "info":
		return "ℹ️"
	}
	return "✓"
}

// render produces the markdown text for a tool result.
func (r toolResult) render() *mcpsdk.CallToolResult {
	status := r.Status
	if status == "" {
		status = "success"
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("%s **%s**", statusIcon(status), r.Title))
	if len(r.Bullets) > 0 {
		lines = append(lines, "")
		for _, b := range r.Bullets {
			head := ""
			if b.Icon != "" {
				head = b.Icon + " "
			}
			label := ""
			if b.Label != "" {
				label = "**" + b.Label + "**: "
			}
			lines = append(lines, "- "+head+label+b.Value)
		}
	}
	for _, s := range r.Sections {
		lines = append(lines, "")
		if s.Language != "" {
			lines = append(lines, "### "+s.Heading, "", "```"+s.Language, s.Body, "```")
		} else {
			lines = append(lines, "### "+s.Heading, "", s.Body)
		}
	}
	if r.Verbose && r.Raw != nil {
		data, _ := json.MarshalIndent(r.Raw, "", "  ")
		lines = append(lines, "", "### Raw", "```json", string(data), "```")
	}
	return textResult(strings.Join(lines, "\n"))
}

func textResult(text string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: text}}}
}

// jsonResult is used by tools that historically returned raw JSON.
func jsonResult(v any) *mcpsdk.CallToolResult {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return textResult(fmt.Sprintf("marshal error: %v", err))
	}
	return textResult(string(data))
}

// boundPayload is an instruction/context that may have been truncated.
type boundPayload struct {
	Fields    map[string]any
	Path      string // fullContextPath when truncated
	Truncated bool
}

var unsafeLabel = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func saveMCPPayload(projectPath, label string, v any) (string, error) {
	dir := filepath.Join(projectPath, ".agent-recovery", "mcp-context")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ts := strings.NewReplacer(":", "-", ".", "-").Replace(time.Now().UTC().Format(time.RFC3339Nano))
	safe := strings.Trim(unsafeLabel.ReplaceAllString(strings.ToLower(label), "-"), "-")
	if safe == "" {
		safe = "context"
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.json", ts, safe))
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, append(data, '\n'), 0o644)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// boundContext returns context inline when small, or a preview plus file path.
func boundContext(projectPath, label, context string, extra map[string]any) (map[string]any, error) {
	out := map[string]any{}
	for k, v := range extra {
		out[k] = v
	}
	if len(context) <= previewChars {
		out["context"] = context
		out["contextLength"] = len(context)
		out["contextTruncated"] = false
		return out, nil
	}
	payload := map[string]any{}
	for k, v := range extra {
		payload[k] = v
	}
	payload["context"] = context
	path, err := saveMCPPayload(projectPath, label, payload)
	if err != nil {
		return nil, err
	}
	out["contextPreview"] = truncateRunes(context, previewChars)
	out["contextLength"] = len(context)
	out["contextPreviewLength"] = previewChars
	out["contextTruncated"] = true
	out["fullContextPath"] = path
	out["truncationHint"] = "The full context was too large for an MCP tool result. Read fullContextPath when exact full context is needed."
	return out, nil
}

// boundInstruction returns an instruction with its context, truncating large parts.
func boundInstruction(inst workflow.Instruction) (map[string]any, error) {
	base := map[string]any{
		"projectId":      inst.ProjectID,
		"projectPath":    inst.ProjectPath,
		"currentStep":    inst.CurrentStep,
		"expectedFormat": inst.ExpectedFormat,
		"modelHint":      inst.ModelHint,
	}
	iTrunc := len(inst.Instruction) > previewChars
	cTrunc := len(inst.Context) > previewChars
	if !iTrunc && !cTrunc {
		base["instruction"] = inst.Instruction
		base["instructionLength"] = len(inst.Instruction)
		base["instructionTruncated"] = false
		base["context"] = inst.Context
		base["contextLength"] = len(inst.Context)
		base["contextTruncated"] = false
		return base, nil
	}
	full, err := saveMCPPayload(inst.ProjectPath, "next-step-"+string(inst.CurrentStep), map[string]any{
		"projectId": inst.ProjectID, "projectPath": inst.ProjectPath, "currentStep": inst.CurrentStep,
		"expectedFormat": inst.ExpectedFormat, "modelHint": inst.ModelHint,
		"instruction": inst.Instruction, "context": inst.Context,
	})
	if err != nil {
		return nil, err
	}
	if iTrunc {
		base["instructionPreview"] = truncateRunes(inst.Instruction, previewChars)
		base["instructionLength"] = len(inst.Instruction)
		base["instructionPreviewLength"] = previewChars
		base["instructionTruncated"] = true
	} else {
		base["instruction"] = inst.Instruction
		base["instructionLength"] = len(inst.Instruction)
		base["instructionTruncated"] = false
	}
	if cTrunc {
		base["contextPreview"] = truncateRunes(inst.Context, previewChars)
		base["contextLength"] = len(inst.Context)
		base["contextPreviewLength"] = previewChars
		base["contextTruncated"] = true
	} else {
		base["context"] = inst.Context
		base["contextLength"] = len(inst.Context)
		base["contextTruncated"] = false
	}
	base["fullContextPath"] = full
	base["truncationHint"] = "The full instruction/context was too large for an MCP tool result. Read fullContextPath when exact full payload is needed."
	return base, nil
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

// formatBoundInstruction renders a bound instruction as markdown.
func formatBoundInstruction(title string, bound map[string]any, extra []bullet, verbose bool) *mcpsdk.CallToolResult {
	bullets := []bullet{
		{"⏭", "Step", "`" + str(bound, "currentStep") + "`"},
		{"📝", "Expected", str(bound, "expectedFormat")},
	}
	if hint := str(bound, "modelHint"); hint != "" {
		bullets = append(bullets, bullet{"🤖", "modelHint", hint})
	}
	if fp := str(bound, "fullContextPath"); fp != "" {
		if t, _ := bound["contextTruncated"].(bool); t {
			bullets = append(bullets, bullet{"⚠️", "Truncated", "full at `" + fp + "`"})
		}
	}
	bullets = append(bullets, extra...)
	var sections []section
	instr := str(bound, "instruction")
	if instr == "" {
		instr = str(bound, "instructionPreview")
	}
	if instr != "" {
		sections = append(sections, section{Heading: "Instruction", Body: instr})
	}
	ctx := str(bound, "context")
	if ctx == "" {
		ctx = str(bound, "contextPreview")
	}
	if ctx != "" {
		sections = append(sections, section{Heading: "Context", Body: ctx})
	}
	return toolResult{Status: "info", Title: title, Bullets: bullets, Sections: sections, Verbose: verbose, Raw: bound}.render()
}

// formatBoundContext renders a context-only result.
func formatBoundContext(title string, bound map[string]any, extra []bullet, hint string, verbose bool) *mcpsdk.CallToolResult {
	var bullets []bullet
	if n, ok := bound["contextLength"].(int); ok {
		bullets = append(bullets, bullet{"📏", "Context length", fmt.Sprintf("%d chars", n)})
	}
	if fp := str(bound, "fullContextPath"); fp != "" {
		if t, _ := bound["contextTruncated"].(bool); t {
			bullets = append(bullets, bullet{"⚠️", "Truncated", "full at `" + fp + "`"})
		}
	}
	if hint != "" {
		bullets = append(bullets, bullet{"ℹ️", "Hint", hint})
	}
	bullets = append(bullets, extra...)
	var sections []section
	ctx := str(bound, "context")
	if ctx == "" {
		ctx = str(bound, "contextPreview")
	}
	if ctx != "" {
		sections = append(sections, section{Heading: "Context", Body: ctx})
	}
	return toolResult{Status: "info", Title: title, Bullets: bullets, Sections: sections, Verbose: verbose, Raw: bound}.render()
}

// compactSubmit is the reduced submit result returned to hosts.
type compactSubmit struct {
	Validation   workflow.Validation `json:"validation"`
	State        map[string]any      `json:"state"`
	SavedPaths   []string            `json:"savedPaths"`
	RecoveryPath string              `json:"recoveryPath,omitempty"`
	Next         map[string]any      `json:"next,omitempty"`
}

func compactState(s domain.AgentState) map[string]any {
	return map[string]any{
		"projectId":            s.ProjectID,
		"projectPath":          s.ProjectPath,
		"currentStep":          s.CurrentStep,
		"currentChapter":       s.CurrentChapter,
		"targetChapters":       s.TargetChapters,
		"lengthPreset":         s.LengthPreset,
		"plannedTotalChapters": s.PlannedTotalChapters,
		"completedSteps":       s.CompletedSteps,
		"files":                s.Files,
		"pendingAction":        s.PendingAction,
		"revisionCounts":       s.RevisionCounts,
		"forceAdvanced":        s.ForceAdvanced,
		"updatedAt":            s.UpdatedAt,
	}
}

func compactSubmitResult(r workflow.SubmitResult) compactSubmit {
	out := compactSubmit{
		Validation:   r.Validation,
		State:        compactState(r.State),
		SavedPaths:   r.SavedPaths,
		RecoveryPath: r.RecoveryPath,
	}
	if r.Next != nil {
		out.Next = map[string]any{
			"projectId":         r.Next.ProjectID,
			"projectPath":       r.Next.ProjectPath,
			"currentStep":       r.Next.CurrentStep,
			"expectedFormat":    r.Next.ExpectedFormat,
			"instructionLength": len(r.Next.Instruction),
			"contextLength":     len(r.Next.Context),
			"hint":              "Call get_next_step with this projectPath when you need the next full instruction and context.",
		}
	}
	return out
}

func formatSubmitSuccess(title string, c compactSubmit, verbose bool) *mcpsdk.CallToolResult {
	bullets := []bullet{{"⏭", "Now at", "`" + fmt.Sprint(c.State["currentStep"]) + "`"}}
	if ch, _ := c.State["currentChapter"].(int); ch > 0 {
		bullets = append(bullets, bullet{"📖", "Chapter", fmt.Sprint(ch)})
	}
	if len(c.SavedPaths) > 0 {
		quoted := make([]string, len(c.SavedPaths))
		for i, p := range c.SavedPaths {
			quoted[i] = "`" + p + "`"
		}
		bullets = append(bullets, bullet{"💾", "Saved", strings.Join(quoted, ", ")})
	}
	if c.Next != nil {
		bullets = append(bullets,
			bullet{"➡️", "Next", fmt.Sprintf("`%v` (%v)", c.Next["currentStep"], c.Next["expectedFormat"])},
			bullet{"ℹ️", "Hint", "Call `get_next_step` for the next full instruction."},
		)
	}
	if fa, ok := c.State["forceAdvanced"].([]int); ok && len(fa) > 0 {
		vals := make([]string, len(fa))
		for i, v := range fa {
			vals[i] = fmt.Sprint(v)
		}
		bullets = append(bullets, bullet{"⚠️", "Force-advanced chapters", strings.Join(vals, ", ")})
	}
	return toolResult{Title: title, Bullets: bullets, Verbose: verbose, Raw: c}.render()
}

func formatSubmitFailure(title string, c compactSubmit, verbose bool) *mcpsdk.CallToolResult {
	bullets := []bullet{{"⛔", "Reason", c.Validation.Message}}
	if c.RecoveryPath != "" {
		bullets = append(bullets, bullet{"💾", "Recovery", "`" + c.RecoveryPath + "`"})
	}
	bullets = append(bullets,
		bullet{"⏭", "Still at", "`" + fmt.Sprint(c.State["currentStep"]) + "`"},
		bullet{"🔄", "Action", "Fix the content and re-submit."},
	)
	return toolResult{Status: "error", Title: title, Bullets: bullets, Verbose: verbose, Raw: c}.render()
}

// stamp is used by tests and logs to produce a file-safe timestamp.
func stamp() string {
	return strings.NewReplacer(":", "-", ".", "-").Replace(time.Now().UTC().Format(time.RFC3339Nano))
}
