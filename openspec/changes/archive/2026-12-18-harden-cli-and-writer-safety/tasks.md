# Tasks

## 1. Authoritative Option Validation and CLI Entrypoint Hardening

- [x] 1.1 Implement `generator.ValidateOptions` (with `ErrInvalidOption`) using `go/token` (`token.IsIdentifier`, `token.IsExported`, rejecting `_` and Go keywords), explicit missing `-delegate-package` checks, `-package-base`/`-module`/`-delegate-import` validation, and `delegateImport != opidImport` collision checks; call it from `generator.Generate` and add unit tests in `internal/generator/generator_test.go` covering every rejection path (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/generator/...`).
- [x] 1.2 Refactor `main.go` so `run` returns errors mapped to exit codes in `main`, rejects unexpected positional arguments with exit `2`, returns exit `0` on `flag.ErrHelp`, invokes `generator.ValidateOptions`, enforces delegate-mode `operationId` validation during `-validate-only`, normalizes `specFromOutDir` with `filepath.ToSlash`, and quotes `//go:generate` args containing spaces; add CLI tests in `main_test.go` (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 .`).

## 2. Output Containment, Atomic Writes, and Anchored Marker Checks

- [x] 2.1 Harden `internal/writer/writer.go` with `filepath.IsLocal` + `os.Root` containment (removing `//nolint:gosec` suppressions), duplicate planned-path rejection, anchored header marker parsing before `package`, simplified `WriteCover` marker check, and atomic temp-file + rename writes; add tests in `internal/writer/writer_test.go` for path traversal, symlink escape, duplicate paths, mid-line marker spoofing, build-tag header markers, and zero mutation on preflight rejection, temporary cleanup and partial progress on late rename failure (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/writer/...`).
- [x] 2.2 Implement safe stale-file pruning in `writer.Write` for `OwnedCoverDirs` (removing only stale `.go` files carrying `DoNotEditMarker`, reporting `Removed` in `writer.Result` and `- <path>`/`removed <path>` in `main.go`), wire `model` and delegate-mode `handler` dirs from `main.go`, and verify with unit tests in `internal/writer/writer_test.go` and `main_test.go` that stale delegate handlers/models are removed while unmarked files are preserved (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 . ./internal/writer/...`).

## 3. Single-Pass AST Handler Merge

- [x] 3.1 Replace regex `HasGoFunction` and brace-counting `funcHasDelegateMarker` with single-pass `go/parser` AST inspection in `internal/hzutil/go.go` and `internal/writer/writer.go` (matching only package-level `func` declarations with `Recv == nil`, checking `// delegated` comments inside AST function body spans, detecting import-name collisions against different import paths, and formatting once per merged file); update and expand tests in `internal/hzutil/hzutil_test.go` and `internal/writer/writer_test.go` (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/hzutil/... ./internal/writer/...`).

## 4. Verification and Docs

- [x] 4.1 Update `README.md`, `docs/architecture.md`, `docs/developer-guide.md`, and `docs/runbook.md` for AST-based merge, anchored marker rules, and stale cover-file pruning, then run `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...` and `golangci-lint run . ./internal/...` to confirm zero failures and zero lint issues.
- [x] 4.2 Exercise the executable on disposable output trees. Assert exits 0/1/2/3, module-free validation, replay with spaces, sorted dry-run removals, force limits and repeat-run stability. Cover preserved stubs referencing obsolete models through normal and renamed imports, invalid prune roots, forged markers and import conflicts. Use focused writer tests for late rename failures.
- [x] 4.3 Extend TestGeneratedServiceCompiles with tag removal and preserved stubs. Update [Unreleased] with validation, overwrite and pruning rules.

## Acceptance

Use existing-service-strict coverage. Record revision, command, toolchain, exit status and skips. Run `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...`.
Run `timeout 10m make test-generated GOFLAGS="-p=2 -parallel=2 -timeout=8m"` separately. Require build and vet for every generated fixture.
Stop on a contract change or after three correction rounds. A blocked, flaky or skipped required case keeps the change open.

## Workflow follow-up

- Archive `harden-cli-and-writer-safety` after review and implementation verification pass.
