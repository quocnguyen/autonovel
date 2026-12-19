# autonovel

Go port of [NovelForge](../novelforge-agent): a local-first, file-backed workflow
engine for long-form fiction. Port is done step by step; see the commit log for
progress.

## Layout

- `cmd/autonovel/` — CLI entry point
- `internal/domain/` — persisted data types and validation (ported from the zod schemas)
- `dev/` — local dev scripts and config
- `deploy/` — deployment scripts and config (not configured yet)

## Develop

    dev/dev.sh check   # gofmt, vet, tests
    dev/dev.sh build   # bin/autonovel
