package mcp

import (
	"context"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect runs the server and a client over in-memory transports.
func connect(t *testing.T, ws string) *mcpsdk.ClientSession {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	ct, st := mcpsdk.NewInMemoryTransports()
	srv := NewServer(Config{Workspace: ws})
	go func() { _ = srv.Run(ctx, st) }()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func textOf(t *testing.T, res *mcpsdk.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("empty tool result")
	}
	tc, ok := res.Content[0].(*mcpsdk.TextContent)
	if !ok {
		t.Fatalf("unexpected content type %T", res.Content[0])
	}
	return tc.Text
}

func TestServerExposesToolsAndPrompts(t *testing.T) {
	cs := connect(t, t.TempDir())
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Tools) != 27 {
		t.Fatalf("tools = %d, want 27", len(tools.Tools))
	}
	prompts, err := cs.ListPrompts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompts.Prompts) != 11 {
		t.Fatalf("prompts = %d, want 11", len(prompts.Prompts))
	}
}

func TestStartThenStatusOverMCP(t *testing.T) {
	ws := t.TempDir()
	cs := connect(t, ws)
	ctx := context.Background()

	res, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: "start_novel_project",
		Arguments: map[string]any{"prompt": "a lighthouse mystery", "lengthPreset": "short"}})
	if err != nil {
		t.Fatal(err)
	}
	text := textOf(t, res)
	if !strings.Contains(text, "Project created") || !strings.Contains(text, "novel_metadata") {
		t.Fatalf("unexpected start result:\n%s", text)
	}

	list, err := cs.CallTool(ctx, &mcpsdk.CallToolParams{Name: "list_projects", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(textOf(t, list), "Found 1 project") {
		t.Fatalf("list_projects did not see the new project:\n%s", textOf(t, list))
	}
}

func TestPathOutsideWorkspaceIsRejected(t *testing.T) {
	cs := connect(t, t.TempDir())
	res, err := cs.CallTool(context.Background(), &mcpsdk.CallToolParams{Name: "get_project_status",
		Arguments: map[string]any{"projectPath": "/etc/passwd"}})
	if err != nil {
		t.Fatalf("tool errors should arrive as isError results, got protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected isError result for a system path")
	}
}
