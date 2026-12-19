# autonovel

A local, file-backed workflow engine for long-form fiction, and an MCP server
for AI hosts (Claude Code, Codex CLI, Cursor). This is the Go port of
[NovelForge](../novelforge-agent), which was an npm package. There is no npm
package here: the binary is the product.

## Build and install

    dev/dev.sh build                 # bin/autonovel
    bin/autonovel install            # register with Claude Code (default)
    bin/autonovel install --host codex
    bin/autonovel install --host cursor --print-only

`install` points the host at the binary it was run from, with
`AUTONOVEL_WORKSPACE` set to `~/autonovel` unless `--workspace` is given.

## Commands

    autonovel start --prompt "..." --length short --chapters-per-run 2
    autonovel next|status|list|threads <projectPath>
    autonovel submit <projectPath> --step chapter --file ch.md
    autonovel review|revise|cross-review <projectPath> ...
    autonovel retrieve <projectPath> --query "..."
    autonovel redo|delete-chapter|force-advance|fork|amend-bible|amend-metadata ...
    autonovel mcp                    # MCP server on stdio

Run `autonovel` with no arguments for the full usage list.

## Environment

| Variable | Meaning |
|---|---|
| `AUTONOVEL_WORKSPACE` | Root for projects (default: current directory). `NOVELFORGE_WORKSPACE` is still read. |
| `AUTONOVEL_STRICT_WORKSPACE=1` | Refuse paths outside the workspace. `NOVELFORGE_STRICT_WORKSPACE` is still read. |

System directories (`/etc`, `/usr`, `/System`, …) are always refused unless
they sit inside your home directory.

## Layout

- `cmd/autonovel/` — entry point
- `internal/cli/` — commands and host installer; end-to-end test ported from `scripts/e2e.sh`
- `internal/mcp/` — MCP tools (27) and slash-command prompts (11), built on the official Go SDK
- `internal/workflow/` — state machine, step handlers, side-track and review gate, redo/force/delete/fork
- `internal/store/` — project state and file IO (atomic writes), threads, characters, naming
- `internal/retrieval/` — BM25 index over chapters, bible sections and memory cards
- `internal/prompts/` — en-US prompt pack
- `internal/domain/` — persisted types and validation (JSON names match the TypeScript schema)
- `testdata/fixtures/` — deterministic fixtures for the end-to-end test
- `dev/`, `deploy/` — dev scripts; deploy is not configured yet

## Differences from the TypeScript version

- **Retrieval index** is our own BM25 format. Projects built by NovelForge rebuild
  their index on the next write; nothing else changes on disk.
- **`review_chapter` at an open gate** no longer swallows the gate (the fix from the
  TypeScript side, with regression tests).
- **Clearing optional fields** over MCP: `update_thread` uses `clear*` flags instead of
  JSON `null`.
- **Default chaptersPerRun is still 1.** The workflow pauses at `complete` after each
  chapter unless you pass `--chapters-per-run` or `chaptersPerRun`. The TypeScript
  `scripts/e2e.sh` omits the flag and fails at step 8 for this reason; the Go test
  passes it explicitly.

## Develop

    dev/dev.sh check    # gofmt, vet, tests
    dev/dev.sh build    # bin/autonovel
