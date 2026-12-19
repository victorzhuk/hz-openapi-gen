# Proposal

## Why

The CI pipelines, linter configuration, Makefile, and project documentation have drifted from the actual Go 1.26 codebase: CI skips Go formatting checks (`golangci-lint fmt --diff` is separate from `run` in v2) and race detection, test commands lack timeout and parallelism bounds, `.golangci.yml` emits unused-exclusion warnings on every run and omits `nolintlint` settings and `modernize`, and multiple docs contain missing flags or factually incorrect statements (`README.md` omits `-module`, `docs/runbook.md` claims generated services depend on `libopenapi`, and `docs/developer-guide.md` references a nonexistent test and an unimplemented golden auto-discovery behavior).

## What Changes

- **`.golangci.yml`**:
  - Eliminate the unused `testdata/` exclusion warnings emitted on every `golangci-lint run . ./internal/...` run.
  - Add `settings.nolintlint` (`require-specific: true`, `require-explanation: true`).
  - Enable the `modernize` linter (after `modernize-go-idioms-and-packages`) and drop inapplicable HTTP/SQL linters (`bodyclose`, `rowserrcheck`, `sqlclosecheck`).
- **CI (`.github/workflows/ci.yml` and `.gitlab-ci.yml`) & `Makefile`**:
  - Add formatting enforcement (`golangci-lint fmt --diff . ./internal/...`) to the lint job in both GitHub Actions and GitLab CI.
  - Enable `-race` in CI `test-short` jobs, add explicit `timeout-minutes` on GitHub Actions jobs, and bound `go test` calls with `-timeout`, `-p`, and `-parallel` in CI and `Makefile`.
  - Add `-count=1` and timeout bounds to `test-generated-service` in CI, verify the shared `golangci-lint` v2.12.2 pin across both CIs, verify the existing `go.mod` edit separately without changing the module floor, and remove unused `DOTENV` boilerplate from `Makefile`.
  - Re-verify `go tool govulncheck . ./internal/...` against `x/vuln v1.11.0` + `x/tools v0.54.0` and either drop `allow_failure`/`continue-on-error` if the Go 1.26 panic is resolved or document the exact status identically in both CI files.
- **Documentation (`README.md`, `docs/architecture.md`, `docs/developer-guide.md`, `docs/runbook.md`)**:
  - Add the missing `-module` flag to the `README.md` Flags table, normalize `-version` flag formatting, and document GitHub Actions alongside GitLab CI.
  - Fix `docs/runbook.md`: omit unnecessary `-module` from the `-validate-only` example and replace the false "`libopenapi` version mismatch in the generated `go.mod`" bullet with `hertz`.
  - Fix `docs/developer-guide.md`: correct the nonexistent `TestWriterMerge` name to `TestWriteMergesGeneratedHandler` and remove the false claim that `make golden` auto-creates subdirectories for arbitrary new `testdata/*.yaml` files.
  - Align the pipeline stage description between `README.md` and `docs/architecture.md` and clean up inconsistent casing in recent doc additions.

## Capabilities

### New Capabilities

None (CI, linter configuration, Makefile, and documentation fixes only; `.openspec.yaml` sets `skip_specs: true`).

### Modified Capabilities

None.

## Impact

- Affected files: `.golangci.yml`, `.github/workflows/ci.yml`, `.gitlab-ci.yml`, `Makefile`, `README.md`, `docs/architecture.md`, `docs/developer-guide.md`, `docs/runbook.md`.
- Also touched, outside the list above: `main_test.go` (one test helper adopts `fmt.Appendf`, reported by the new `modernize` linter) and `CHANGELOG.md`.
- Zero changes to runtime CLI behavior or generated Go output.
