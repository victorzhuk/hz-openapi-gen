# Design

## Context

See `proposal.md` for motivation. After the safety and extraction changes, rerun `modernize` against the resulting code. `internal/hzutil` mixes Go source helpers (used by `generator` and `writer`) with `SubPackage`/`SubDir` path helpers that have zero callers outside `internal/generator`.

## Goals / Non-Goals

**Goals:**
- Replace the `util`-named package with a clear responsibility boundary (`internal/gocode`) and co-locate generator-only path helpers inside `internal/generator`.
- Align sorting, defaulting, string/byte splitting, and test context usage with Go 1.21-1.26 standard-library idioms so `golangci-lint run --enable modernize` passes cleanly.
- Close unit-test coverage gaps for existing behavior without altering output contracts.

**Non-Goals:**
- Changing CLI validation, writer containment, AST merge logic, or OpenAPI extraction behavior (covered by `harden-cli-and-writer-safety` and `fix-openapi-extraction-and-codegen-gaps`).
- Editing CI workflows or `.golangci.yml` (covered by `harden-ci-lint-and-sync-docs`).

## Decisions

1. **Package split: `internal/hzutil` -> `internal/gocode` + unexported helpers in `internal/generator`**
   - `rg "hzutil\."` confirms `SubPackage` and `SubDir` are called exclusively inside `internal/generator/generator.go`. Moving them to unexported `subPackage` and `subDir` in `internal/generator` removes an unnecessary cross-package export.
   - `FormatGo` and AST helpers remain shared between `internal/generator` and `internal/writer`, earning their own package named `internal/gocode`.
   - *Alternative considered:* Inline `FormatGo` into both packages and delete `hzutil`. Rejected because `FormatGo` and AST helpers represent a coherent Go-source manipulation boundary shared by two packages.

2. **Zero-allocation `diag.Set.HasErrors()` and `slices`/`cmp` sorting**
   - `HasErrors()` currently calls `len(s.Errors()) > 0`, allocating a new slice of every error diagnostic. Replacing it with `slices.ContainsFunc(s.items, func(d Diagnostic) bool { return d.Level == LevelError })` removes the allocation while preserving semantics.
   - `diag.Set.Report` switches from `sort.SliceStable` to `slices.SortStableFunc` with `cmp.Or(cmp.Compare(...))` for concise, type-safe deterministic ordering.

3. **Order relative to other changes**
   - Apply after both behavior changes. Move the resulting AST helpers once. Skip obsolete byte splitting if header parsing removed it.

## Risks / Trade-offs

- [Merge conflicts with `harden-cli-and-writer-safety` in `internal/hzutil/go.go` and `internal/writer/writer.go`] -> Apply `harden-cli-and-writer-safety` first so the AST helper changes are not duplicated across `hzutil` and `gocode`.
