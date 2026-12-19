// Package cli implements the autonovel command line: project commands, the
// MCP server entry point, and host installation.
package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Host is an MCP host autonovel can register itself with.
type Host string

const (
	HostClaudeCode Host = "claude-code"
	HostCodex      Host = "codex"
	HostCursor     Host = "cursor"
)

// InstallOptions mirrors the TypeScript installer options.
type InstallOptions struct {
	Host      Host
	Workspace string
	Name      string
	PrintOnly bool
	// Binary is the absolute path the host should launch. Defaults to this executable.
	Binary string
}

// InstallResult describes what was done and how to verify it.
type InstallResult struct {
	Host          Host
	Name          string
	Workspace     string
	Applied       bool
	Method        string // cli | config-edit | print-only
	Message       string
	ManualSnippet string
	VerifyHint    string
}

func defaultWorkspace() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "autonovel"
	}
	return filepath.Join(home, "autonovel")
}

func mcpServerJSON(name, binary, workspace string) string {
	cfg := map[string]any{
		"mcpServers": map[string]any{
			name: map[string]any{
				"command": binary,
				"args":    []string{"mcp"},
				"env":     map[string]string{"AUTONOVEL_WORKSPACE": workspace},
			},
		},
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return string(data)
}

func codexTOMLSnippet(name, binary, workspace string) string {
	return strings.Join([]string{
		fmt.Sprintf("[mcp_servers.%s]", name),
		fmt.Sprintf(`command = %q`, binary),
		`args = ["mcp"]`,
		"",
		fmt.Sprintf("[mcp_servers.%s.env]", name),
		fmt.Sprintf(`AUTONOVEL_WORKSPACE = %q`, workspace),
		"",
	}, "\n")
}

func verifyHint(host Host) string {
	switch host {
	case HostCodex:
		return `In Codex CLI, ask the assistant: "list_projects 现在能用吗?". The host should call list_projects and return an empty array.`
	case HostCursor:
		return "In Cursor, the agent should be able to call list_projects from the autonovel MCP server."
	}
	return `In Claude Code, ask the assistant: "list_projects 现在能用吗?". The host should call list_projects and return an empty array.`
}

// RunInstall registers autonovel with the chosen host.
func RunInstall(opt InstallOptions) (InstallResult, error) {
	host := opt.Host
	if host == "" {
		host = HostClaudeCode
	}
	workspace := opt.Workspace
	if workspace == "" {
		workspace = defaultWorkspace()
	}
	workspace, err := filepath.Abs(workspace)
	if err != nil {
		return InstallResult{}, err
	}
	name := opt.Name
	if name == "" {
		name = "autonovel"
	}
	binary := opt.Binary
	if binary == "" {
		binary, err = os.Executable()
		if err != nil {
			return InstallResult{}, err
		}
		if resolved, err := filepath.EvalSymlinks(binary); err == nil {
			binary = resolved
		}
	}
	if !opt.PrintOnly {
		if err := os.MkdirAll(filepath.Join(workspace, "novels"), 0o755); err != nil {
			return InstallResult{}, err
		}
	}
	base := InstallResult{Host: host, Name: name, Workspace: workspace, VerifyHint: verifyHint(host)}
	switch host {
	case HostClaudeCode:
		return installClaude(base, binary, opt.PrintOnly), nil
	case HostCodex:
		return installCodex(base, binary, opt.PrintOnly), nil
	case HostCursor:
		base.Method = "print-only"
		base.Message = `Cursor: open Settings → Tools & Integrations → MCP, click "Add new MCP server", and paste the snippet below.`
		base.ManualSnippet = mcpServerJSON(name, binary, workspace)
		return base, nil
	}
	return InstallResult{}, fmt.Errorf("unknown host: %s", host)
}

func installClaude(r InstallResult, binary string, printOnly bool) InstallResult {
	snippet := mcpServerJSON(r.Name, binary, r.Workspace)
	r.ManualSnippet = snippet
	if printOnly {
		r.Method = "print-only"
		r.Message = "Print-only mode. Run the snippet below or invoke without --print-only to apply automatically."
		return r
	}
	// The server name must come before -e: the CLI's -e flag is variadic and
	// would otherwise swallow the name as an environment variable.
	cmd := exec.Command("claude", "mcp", "add", r.Name, "-s", "user",
		"-e", "AUTONOVEL_WORKSPACE="+r.Workspace, "--", binary, "mcp")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err == nil {
		r.Applied, r.Method = true, "cli"
		r.Message = "Registered via `claude mcp add`.\n" + strings.TrimSpace(out.String())
		return r
	} else {
		r.Method = "print-only"
		r.Message = fmt.Sprintf("`claude` CLI not available (%v). Paste the snippet below into ~/.claude.json under \"mcpServers\", or run `claude mcp add -s user -e AUTONOVEL_WORKSPACE=%s %s -- %s mcp`.",
			err, r.Workspace, r.Name, binary)
	}
	return r
}

func installCodex(r InstallResult, binary string, printOnly bool) InstallResult {
	snippet := codexTOMLSnippet(r.Name, binary, r.Workspace)
	r.ManualSnippet = snippet
	home, _ := os.UserHomeDir()
	configPath := filepath.Join(home, ".codex", "config.toml")
	if printOnly {
		r.Method = "print-only"
		r.Message = fmt.Sprintf("Print-only mode. Append the snippet below to %s.", configPath)
		return r
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		r.Method = "print-only"
		r.Message = fmt.Sprintf("Could not create %s: %v. Append the snippet manually.", filepath.Dir(configPath), err)
		return r
	}
	existing, _ := os.ReadFile(configPath)
	if strings.Contains(string(existing), fmt.Sprintf("[mcp_servers.%s]", r.Name)) {
		r.Method = "config-edit"
		r.Message = fmt.Sprintf("Section [mcp_servers.%s] already exists in %s. Edit it manually if you want to change settings.", r.Name, configPath)
		return r
	}
	text := string(existing)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := os.WriteFile(configPath, []byte(text+"\n"+snippet), 0o644); err != nil {
		r.Method = "print-only"
		r.Message = fmt.Sprintf("Could not write %s: %v. Append the snippet manually.", configPath, err)
		return r
	}
	r.Applied, r.Method = true, "config-edit"
	r.Message = fmt.Sprintf("Appended [mcp_servers.%s] to %s.", r.Name, configPath)
	return r
}

// FormatInstallResult renders an install result for the terminal.
func FormatInstallResult(r InstallResult) string {
	var parts []string
	parts = append(parts,
		"Host:        "+string(r.Host),
		"MCP name:    "+r.Name,
		"Workspace:   "+r.Workspace,
		fmt.Sprintf("Applied:     %s (%s)", map[bool]string{true: "yes", false: "no"}[r.Applied], r.Method),
		"",
		r.Message,
	)
	if r.ManualSnippet != "" {
		parts = append(parts, "", "--- Snippet ---", r.ManualSnippet, "---------------")
	}
	parts = append(parts, "", "Verify: "+r.VerifyHint)
	return strings.Join(parts, "\n")
}

var errUnknownHost = errors.New("unknown --host; use claude-code | codex | cursor")

// ParseHost maps the --host flag to a Host.
func ParseHost(v string) (Host, error) {
	switch strings.ToLower(v) {
	case "", "claude-code", "claude":
		return HostClaudeCode, nil
	case "codex", "codex-cli":
		return HostCodex, nil
	case "cursor":
		return HostCursor, nil
	}
	return "", errUnknownHost
}
