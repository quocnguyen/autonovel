package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/quocnguyen/autonovel/internal/domain"
	"github.com/quocnguyen/autonovel/internal/mcp"
	"github.com/quocnguyen/autonovel/internal/retrieval"
	"github.com/quocnguyen/autonovel/internal/store"
	"github.com/quocnguyen/autonovel/internal/workflow"
)

const usage = `usage: autonovel <command> [args]

  install [--host claude-code|codex|cursor] [--workspace DIR] [--name NAME] [--print-only]
  mcp                      run the MCP server on stdio
  start --prompt TEXT [--language en-US] [--chapters N] [--total-chapters N]
        [--length short|medium|long] [--output DIR] [--chapters-per-run N]
  next <projectPath>
  submit <projectPath> --step STEP --file FILE
  context <projectPath> [--purpose P] [--chapter N] [--start N --end N]
  review <projectPath> --chapter N
  revise <projectPath> --chapter N [--feedback-file F | --feedback TEXT]
  cross-review <projectPath> [--start N --end N]
  list [--output DIR]
  status <projectPath>
  retrieve <projectPath> --query Q [--top-k N] [--start N --end N] [--types a,b]
  amend-metadata <projectPath> [--file F] [--title T] [--genre G] [--premise P] [--language L] [--style S]
  amend-bible <projectPath> --file F
  threads <projectPath> [--status S]
  update-thread <projectPath> --id ID [--status S] [--planned-payoff N] [--description D] [--notes N]
  fork <projectPath> [--label L]
  delete-chapter <projectPath> --chapter N
  force-advance <projectPath> [--chapter N]
  redo <projectPath> --step STEP [--chapter N]
  version`

// flagValue returns the value after name, or "" when absent.
func flagValue(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

func needInt(args []string, name string) (int, error) {
	v := flagValue(args, name)
	if v == "" {
		return 0, fmt.Errorf("missing %s", name)
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	return n, nil
}

func optInt(args []string, name string) int {
	n, _ := strconv.Atoi(flagValue(args, name))
	return n
}

func printJSON(w io.Writer, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(data))
	return err
}

// Run executes one CLI command. cwd is the workspace for project-creating commands.
func Run(args []string, cwd string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	cmd, rest := args[0], args[1:]
	projectPath := ""
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "--") {
		projectPath = rest[0]
	}
	needProject := func() error {
		if projectPath == "" {
			return errors.New("missing projectPath")
		}
		return nil
	}

	switch cmd {
	case "version":
		fmt.Fprintln(stdout, "autonovel", mcp.Version)
		return nil

	case "mcp":
		return runMCP()

	case "install":
		host, err := ParseHost(flagValue(rest, "--host"))
		if err != nil {
			return err
		}
		res, err := RunInstall(InstallOptions{
			Host: host, Workspace: flagValue(rest, "--workspace"), Name: flagValue(rest, "--name"),
			PrintOnly: hasFlag(rest, "--print-only"),
		})
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, FormatInstallResult(res))
		return nil

	case "start":
		prompt := flagValue(rest, "--prompt")
		if strings.TrimSpace(prompt) == "" {
			return errors.New("missing --prompt")
		}
		lang := flagValue(rest, "--language")
		if lang == "" {
			lang = "en-US"
		}
		if lang != "en-US" {
			return errors.New("invalid --language; use en-US")
		}
		preset := domain.NovelLengthPreset(flagValue(rest, "--length"))
		if preset == "" {
			preset = domain.LengthMedium
		}
		if preset != domain.LengthShort && preset != domain.LengthMedium && preset != domain.LengthLong {
			return errors.New("invalid --length; use short | medium | long")
		}
		chapters := optInt(rest, "--chapters")
		if chapters == 0 {
			chapters = 5
		}
		outDir := flagValue(rest, "--output")
		if outDir == "" {
			outDir = "novels"
		}
		perRun := optInt(rest, "--chapters-per-run")
		if perRun == 0 {
			perRun = 1
		}
		state, err := store.CreateProject(store.CreateProjectInput{
			WorkspaceRoot: cwd, Prompt: prompt, Language: lang, OutputDir: outDir,
			TargetChapters: chapters, LengthPreset: preset,
			PlannedTotalChapters: optInt(rest, "--total-chapters"), ChaptersPerRun: perRun,
		})
		if err != nil {
			return err
		}
		next, err := workflow.GetNextStep(state.ProjectPath)
		if err != nil {
			return err
		}
		return printJSON(stdout, map[string]any{"state": state, "next": next})

	case "next":
		if err := needProject(); err != nil {
			return err
		}
		next, err := workflow.GetNextStep(projectPath)
		if err != nil {
			return err
		}
		return printJSON(stdout, next)

	case "submit":
		if err := needProject(); err != nil {
			return err
		}
		step, file := flagValue(rest, "--step"), flagValue(rest, "--file")
		if step == "" || file == "" {
			return errors.New("missing --step or --file")
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		res, err := workflow.SubmitStepResult(projectPath, domain.WorkflowStep(step), string(data))
		if err != nil {
			return err
		}
		return printJSON(stdout, res)

	case "context":
		if err := needProject(); err != nil {
			return err
		}
		purpose := flagValue(rest, "--purpose")
		if purpose == "" {
			purpose = "chapter_generation"
		}
		p, ok := contextPurposes[purpose]
		if !ok {
			return fmt.Errorf("unknown --purpose %q", purpose)
		}
		var rng *domain.Range
		if s, e := optInt(rest, "--start"), optInt(rest, "--end"); s > 0 && e > 0 {
			rng = &domain.Range{Start: s, End: e}
		}
		fmt.Fprintln(stdout, workflow.BuildContext(workflow.ContextInput{
			ProjectPath: projectPath, Purpose: p, Chapter: optInt(rest, "--chapter"), Range: rng,
		}))
		return nil

	case "review":
		if err := needProject(); err != nil {
			return err
		}
		ch, err := needInt(rest, "--chapter")
		if err != nil {
			return err
		}
		inst, err := workflow.RequestSideTrack(workflow.RequestSideTrackInput{ProjectPath: projectPath, Step: domain.StepChapterReview, Chapter: ch})
		if err != nil {
			return err
		}
		return printJSON(stdout, inst)

	case "revise":
		if err := needProject(); err != nil {
			return err
		}
		ch, err := needInt(rest, "--chapter")
		if err != nil {
			return err
		}
		feedback := flagValue(rest, "--feedback")
		if f := flagValue(rest, "--feedback-file"); f != "" {
			data, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			feedback = string(data)
		}
		inst, err := workflow.RequestSideTrack(workflow.RequestSideTrackInput{ProjectPath: projectPath, Step: domain.StepChapterRevision, Chapter: ch, Feedback: feedback})
		if err != nil {
			return err
		}
		return printJSON(stdout, inst)

	case "cross-review":
		if err := needProject(); err != nil {
			return err
		}
		var rng *domain.Range
		if s, e := optInt(rest, "--start"), optInt(rest, "--end"); s > 0 && e > 0 {
			rng = &domain.Range{Start: s, End: e}
		}
		inst, err := workflow.RequestSideTrack(workflow.RequestSideTrackInput{ProjectPath: projectPath, Step: domain.StepCrossChapterReview, Range: rng})
		if err != nil {
			return err
		}
		return printJSON(stdout, inst)

	case "list":
		outDir := flagValue(rest, "--output")
		if outDir == "" {
			outDir = "novels"
		}
		return printJSON(stdout, workflow.ListProjects(cwd, outDir))

	case "status":
		if err := needProject(); err != nil {
			return err
		}
		st, err := workflow.GetProjectStatus(projectPath)
		if err != nil {
			return err
		}
		return printJSON(stdout, st)

	case "retrieve":
		if err := needProject(); err != nil {
			return err
		}
		q := flagValue(rest, "--query")
		if q == "" {
			return errors.New("missing --query")
		}
		opt := retrieval.Options{TopK: optInt(rest, "--top-k")}
		if t := flagValue(rest, "--types"); t != "" {
			opt.Types = strings.Split(t, ",")
		}
		if s, e := optInt(rest, "--start"), optInt(rest, "--end"); s > 0 && e > 0 {
			opt.ChapterRange = &[2]int{s, e}
		}
		return printJSON(stdout, map[string]any{"query": q, "hits": retrieval.Search(projectPath, q, opt)})

	case "amend-bible":
		if err := needProject(); err != nil {
			return err
		}
		file := flagValue(rest, "--file")
		if file == "" {
			return errors.New("missing --file with new bible Markdown")
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		res, err := workflow.AmendStoryBible(projectPath, string(data))
		if err != nil {
			return err
		}
		return printJSON(stdout, res)

	case "amend-metadata":
		if err := needProject(); err != nil {
			return err
		}
		req := workflow.AmendMetadataInput{ProjectPath: projectPath}
		if f := flagValue(rest, "--file"); f != "" {
			data, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			req.Content = string(data)
		}
		str := func(name string) *string {
			if v := flagValue(rest, name); v != "" {
				return &v
			}
			return nil
		}
		req.Title, req.Genre, req.Premise = str("--title"), str("--genre"), str("--premise")
		req.Language, req.Style = str("--language"), str("--style")
		res, err := workflow.AmendNovelMetadata(req)
		if err != nil {
			return err
		}
		return printJSON(stdout, res)

	case "threads":
		if err := needProject(); err != nil {
			return err
		}
		status := flagValue(rest, "--status")
		var out []domain.Thread
		for _, t := range store.LoadThreads(projectPath) {
			if status == "" || string(t.Status) == status {
				out = append(out, t)
			}
		}
		return printJSON(stdout, out)

	case "update-thread":
		if err := needProject(); err != nil {
			return err
		}
		id := flagValue(rest, "--id")
		if id == "" {
			return errors.New("missing --id")
		}
		var patch store.ThreadPatch
		if s := flagValue(rest, "--status"); s != "" {
			st := domain.ThreadStatus(s)
			patch.Status = &st
		}
		if v := optInt(rest, "--planned-payoff"); v > 0 {
			n := int64(v)
			patch.PlannedPayoffAt = &n
		}
		if d := flagValue(rest, "--description"); d != "" {
			patch.Description = &d
		}
		if n := flagValue(rest, "--notes"); n != "" {
			patch.Notes = &n
		}
		t, err := store.UpdateThread(projectPath, id, patch)
		if err != nil {
			return err
		}
		return printJSON(stdout, t)

	case "fork":
		if err := needProject(); err != nil {
			return err
		}
		path, id, err := workflow.ForkProject(projectPath, flagValue(rest, "--label"))
		if err != nil {
			return err
		}
		return printJSON(stdout, map[string]string{"newProjectPath": path, "newProjectId": id})

	case "delete-chapter":
		if err := needProject(); err != nil {
			return err
		}
		ch, err := needInt(rest, "--chapter")
		if err != nil {
			return err
		}
		res, err := workflow.DeleteChapter(projectPath, ch)
		if err != nil {
			return err
		}
		return printJSON(stdout, res)

	case "force-advance":
		if err := needProject(); err != nil {
			return err
		}
		res, err := workflow.ForceAdvance(projectPath, optInt(rest, "--chapter"))
		if err != nil {
			return err
		}
		return printJSON(stdout, res)

	case "redo":
		if err := needProject(); err != nil {
			return err
		}
		step := flagValue(rest, "--step")
		if step == "" {
			return errors.New("missing --step")
		}
		res, err := workflow.RedoStep(projectPath, domain.WorkflowStep(step), optInt(rest, "--chapter"))
		if err != nil {
			return err
		}
		return printJSON(stdout, res)
	}

	return errors.New(usage)
}

var contextPurposes = map[string]workflow.ContextPurpose{
	"chapter_generation":     workflow.PurposeChapterGeneration,
	"style_guide":            workflow.PurposeStyleGuide,
	"architecture_extension": workflow.PurposeArchitectureExtension,
	"memory_extraction":      workflow.PurposeMemoryExtraction,
	"continuity_review":      workflow.PurposeContinuityReview,
	"revision":               workflow.PurposeRevision,
	"chapter_review":         workflow.PurposeChapterReview,
	"cross_chapter_review":   workflow.PurposeCrossChapterReview,
}

// runMCP serves MCP over stdio. Workspace comes from AUTONOVEL_WORKSPACE, with
// NOVELFORGE_WORKSPACE accepted for existing configs.
func runMCP() error {
	ws := firstEnv("AUTONOVEL_WORKSPACE", "NOVELFORGE_WORKSPACE")
	if ws == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		ws = wd
	}
	home, _ := os.UserHomeDir()
	strict := firstEnv("AUTONOVEL_STRICT_WORKSPACE", "NOVELFORGE_STRICT_WORKSPACE") == "1"
	srv := mcp.NewServer(mcp.Config{Workspace: ws, Strict: strict, Home: home})
	return srv.Run(context.Background(), &mcpsdk.StdioTransport{})
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}
