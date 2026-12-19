# Proposal

## Why

Several internal packages still carry pre-Go-1.21 standard-library patterns, a generic `hzutil` package name whose path helpers have only one caller, a slice-allocating `HasErrors()` check, and unexercised unit-test paths (Swagger 2.0 rejection, schema diagnostics, dry-run output, and `t.Context()`). Cleaning up these Go idioms and test gaps improves maintainability and prepares the codebase for enabling the `modernize` linter without changing external behavior.

## What Changes

- Rename `internal/hzutil` to a domain-named package `internal/gocode` (owning Go source formatting and AST helpers) and move the generator-only `SubPackage` and `SubDir` helpers into `internal/generator` as unexported functions.
- Modernize Go standard-library usage for Go 1.26 across internal packages:
  - Replace `sort.Strings` and `sort.SliceStable` with `slices.Sort`, `slices.SortStableFunc`, and `cmp.Compare` (`internal/diag`, `internal/openapi`, `internal/generator`, `internal/writer`).
  - Replace `strings.Fields` with `strings.FieldsSeq` (`internal/openapi/names.go`), remaining `bytes.IndexByte` splits with `bytes.Cut` where applicable (`internal/writer/writer.go`), and manual default `if` blocks with `cmp.Or` (`internal/generator/generator.go`).
  - Make `diag.Set.HasErrors()` zero-allocation via `slices.ContainsFunc`.
- Modernize and tighten tests:
  - Replace `context.Background()` in `main_test.go` with `t.Context()`. The proposal also planned to replace direct `os.Stderr` arguments with `&bytes.Buffer{}`; none exist in `main_test.go`, so that part is a no-op.
  - Add missing unit test coverage for `openapi.Load` (Swagger 2.0 rejection, malformed YAML), `internal/openapi` diagnostics (`SCHEMA_ONE_OF_UNSUPPORTED`, `SCHEMA_ALLOF_UNSUPPORTED`, `SCHEMA_INLINE_OBJECT_UNSUPPORTED`, `REQUEST_BODY_INLINE_UNSUPPORTED`, `DUPLICATE_MODEL_NAME`, OpenAPI 3.1 `type: ["string", "null"]`), custom HTTP methods (`TRACE`), and CLI `-dry-run` output.

## Capabilities

### New Capabilities

None (internal refactor, Go stdlib modernization, and test coverage only; `.openspec.yaml` sets `skip_specs: true`).

### Modified Capabilities

None.

## Impact

- Affected packages: `internal/hzutil` (renamed to `internal/gocode`), `internal/diag`, `internal/openapi`, `internal/generator`, `internal/writer`, `main.go` (`cmp.Or` package base default, `slices.Sort` in `reportResult`, both required by the lint command covering `.`), `main_test.go`, `README.md` (renamed package in the render description), `docs/architecture.md`, `docs/developer-guide.md`.
- Zero externally observable CLI or generated-file behavior changes; all post-codegen golden snapshots remain byte-identical.
