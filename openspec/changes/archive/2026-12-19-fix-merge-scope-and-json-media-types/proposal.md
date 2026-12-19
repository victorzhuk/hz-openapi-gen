# Proposal

## Why

The review round after `6e823ad` found four gaps that produce broken or surprising results without a diagnostic. Stub merge inspects only the target file, so an operation that moves to another tag, or a tag that is renamed, leaves the old function in place and appends a duplicate to the new file; the run exits 0 with no warning and the package no longer compiles. The request body lookup accepts the exact string `application/json`, so `application/json; charset=utf-8`, `APPLICATION/JSON`, and `application/vnd.x+json` silently produce untyped handlers. The `generate.go` directive does not escape `$`, which `go generate` expands across the whole command line, so a spec path with `$` replays as a different path. `make verify-mod` runs `go mod tidy`, which mutates, and no CI job fails on an untidy `go.mod`.

## What Changes

- Scope the stub merge duplicate check to the handler package. Before merging, the writer parses every regular `.go` file of the target directory except `_test.go` files and the target itself. A planned function declared in a sibling file is dropped from the plan with a warning naming the sibling. A missing target receives only the remaining functions; when nothing remains, no file is written. `-force` does not bypass the check.
- Match request body media types by normalized type. `mime.ParseMediaType` lowercases the type and drops parameters. The exact `application/json` entry wins over `application/*+json`. A request body with no JSON media type warns with `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED`.
- Escape `$` as `${DOLLAR}` in the `//go:generate` directive.
- `make verify-mod` runs `go mod tidy -diff` instead of `go mod tidy`. The CI build jobs run `go mod tidy -diff`.

## Capabilities

### Modified Capabilities

- `safe-file-writing`: Stub handler merge is package-scoped.
- `openapi-extraction-and-codegen`: Request body JSON media types are matched by normalized type.
- `cli-contract`: The generate directive escapes `$`.

## Impact

- Affected packages: `internal/writer/*`, `internal/openapi/*`, `internal/generator/*`, `main_test.go`, `Makefile`, `.gitlab-ci.yml`, `.github/workflows/ci.yml`, `README.md`, `docs/*.md`, `CHANGELOG.md`.
- Golden snapshots do not change. Normal new-file output stays byte-identical.
- The new `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED` warning is visible where the drop was silent before.
