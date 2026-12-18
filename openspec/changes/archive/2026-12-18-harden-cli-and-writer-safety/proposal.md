# Proposal

## Why

The CLI, generator boundary, and file writer currently have input-validation, security, and AST-fragility gaps that can write files outside the target directory, emit uncompilable Go code, silently skip handler generation, or leave broken stale files on disk after regeneration. Fixing these boundaries before adding further features ensures the generator's safety contract holds for both CLI and library callers.

## What Changes

- Replace the hand-rolled ASCII identifier regex in `main.go` with Go's `go/token` rules so Go keywords (`type`, `func`, `map`), the blank identifier `_`, and unexported delegate function names (`serve`) are rejected before rendering or writing.
- Report a missing `-delegate-package` explicitly and validate `-package-base`, `-module`, and `-delegate-import` (including collision with the generated `opid` import) at both CLI and `generator.Generate` boundaries.
- Reject unexpected positional CLI arguments with exit code `2`, return exit code `0` for `-h`/`--help`, enforce the delegate-mode `operationId` requirement during `-validate-only`, and refactor `main.go` so `run` returns structured errors mapped to exit codes in `main`.
- Normalize `specFromOutDir` output with `filepath.ToSlash` and safely quote `//go:generate` arguments containing whitespace.
- Enforce `-out` directory containment in `internal/writer` using `filepath.IsLocal` and Go 1.24+ `os.Root`, removing the `//nolint:gosec` path-access suppressions, and preflight the entire plan and replace each file atomically via same-directory temp file and rename.
- Guard `writer.Write` against duplicate target paths in one plan, anchor generated-marker detection to file header comments before `package`, and remove the redundant `DoNotEditMarker` check in cover mode.
- Replace regex `HasGoFunction` and raw brace-counting `funcHasDelegateMarker` with single-pass `go/parser` AST inspection so only package-level functions match (ignoring comments, strings, and receiver methods), delegate markers are detected within AST function body spans, imports are added in one parse/format pass with identifier collision checks, and unparseable handler files always fail cleanly.
- Prune stale cover-mode files carrying `DoNotEditMarker` in owned output directories (`model` and delegate-mode `handler`) when schemas or tags are removed, refusing a batch that would strand preserved stub references, preventing compile breaks from orphaned delegate handlers referencing deleted `opid` constants while excluding unmarked files from pruning.

## Capabilities

### New Capabilities
- `cli-contract`: CLI argument parsing, exit-code behavior (`--help`, positional arguments), input validation for `-module` and `-package-base`, and portable `go:generate` directive quoting.
- `safe-file-writing`: Output-root containment (`os.Root`), atomic writes, anchored generated-marker checks, duplicate-path rejection, AST-based handler merge, and safe pruning of stale `DoNotEditMarker` files.

### Modified Capabilities
- `delegate-handler-generation`: Strengthen delegate target validation (keywords, blank identifier, exported function, explicit missing package, library-boundary checks), enforce `operationId` presence in `-validate-only`, and prune stale `DoNotEditMarker` delegate handler files on regeneration.

## Impact

- Affected packages: `main.go`, `main_test.go`, `internal/generator/generator.go`, `internal/generator/generator_test.go`, `internal/writer/writer.go`, `internal/writer/writer_test.go`, `internal/hzutil/go.go`, `internal/hzutil/hzutil_test.go`, `README.md`, `CHANGELOG.md`, and `docs/`.
- Public/CLI behavior: `-h`/`--help` exits `0` instead of `2`; positional args, Go-keyword/unexported delegate flags, and invalid `-package-base`/`-module` paths fail with exit code `2`; stale `DoNotEditMarker` models and delegate handlers are pruned on regeneration (reported as `- <path>` in dry-run).
- No new external dependencies (uses standard library `go/token`, `go/parser`, `go/ast`, and `os.Root`).
