# Tasks

## 1. Linter Configuration and Makefile Hygiene

- [x] 1.1 Update `.golangci.yml` to remove the unused `testdata/` exclusion warnings, add `settings.nolintlint` (`require-specific: true`, `require-explanation: true`), prune inapplicable `bodyclose`/`rowserrcheck`/`sqlclosecheck` linters, and enable `modernize` (after the modernization sprint); verify `golangci-lint config verify && golangci-lint run . ./internal/...` exits `0` with zero warnings and zero issues.
- [x] 1.2 Clean up `Makefile`: remove unused `DOTENV` include boilerplate, add explicit `-timeout`, `-p`, and `-parallel` bounds to `test`, `test-unit`, `test-race`, `test-generated`, and `golden`, and add a `fmt-check` target (`golangci-lint fmt --diff $(SRC_PKGS)`); verify `make help`, `make fmt-check`, and `make test-unit` succeed.

## 2. CI Pipeline Hardening

- [x] 2.1 Update `.github/workflows/ci.yml` and `.gitlab-ci.yml` to run `golangci-lint fmt --diff . ./internal/...`, enable `-race` with explicit `-timeout`/`-p`/`-parallel` bounds in `test-short`, bound both providers’ jobs and Make recipes with outer deadlines, add `-count=1` and timeout bounds to `test-generated-service`, and verify the shared `v2.12.2` pin; verify workflow YAML validity and local command parity.
- [x] 2.2 Verify `go tool govulncheck . ./internal/...` on the current Go 1.26 / `x/vuln v1.11.0` toolchain and either promote the vulnerability job to blocking (removing `continue-on-error`/`allow_failure`) or synchronize the explanatory comment across both CI files. Preserve the existing module edit. Run `go mod tidy -diff` and `go mod verify` on the declared toolchain. Report drift separately.

## 3. Documentation Synchronization

- [x] 3.1 Update `README.md` to add `-module` to the Flags table, document GitHub Actions alongside GitLab CI, align the pipeline stages with `docs/architecture.md`, and normalize flag/prose casing; verify every flag in `main.go` matches the `README.md` table.
- [x] 3.2 Fix verified inaccuracies in `docs/runbook.md` (remove `-module` from `-validate-only` example, replace `libopenapi` with `hertz` under `TestGeneratedServiceCompiles` troubleshooting) and `docs/developer-guide.md` (fix `TestWriterMerge` -> `TestWriteMergesGeneratedHandler`, correct golden-snapshot instructions to match `TestGenerateGolden`), and confirm every documented command and test name exists in the repo.
- [x] 3.3 Verify clean and deliberately unformatted disposable inputs with the pinned formatter. Require failure on drift without rewriting files. Distinguish scan findings, reproducible panic and unavailable network. Verify every test recipe has a process deadline and worker caps.

## Acceptance

Use existing-service-strict coverage. Record revision, command, toolchain, exit status and skips. Run `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...`.
Run `timeout 10m make test-generated GOFLAGS="-p=2 -parallel=2 -timeout=8m"` separately. Require build and vet for every generated fixture.
Record:

- Base revision `a51c0b9` plus the uncommitted working tree of this change.
- `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...` on go1.27.5-X:nodwarf5 linux/amd64: exit 0, 6 packages ok, one skip: `TestGeneratedServiceCompiles` skips itself under `-short` by design; it is covered by the separate `make test-generated` gate.
- Image `golang:1.26` on go1.26.12 (the version declared in `go.mod`), repo mounted read-only, `GOFLAGS="-mod=mod -buildvcs=false"` (the read-only `.git` mount breaks VCS stamping in one test that runs `go build`), same test command with `timeout 10m` around the container: exit 0, 6 packages ok.
- `timeout 10m make test-generated GOFLAGS="-p=2 -parallel=2 -timeout=8m"`: not run in the implementing session; the owning script runs it after handoff. It is the only acceptance gate still open for this change, which stays open until that command exits 0.
- Container image `golangci/golangci-lint:v2.12.2` on go1.26.12: `golangci-lint config verify` exit 0, `golangci-lint fmt --diff . ./internal/...` exit 0, `golangci-lint run . ./internal/...` 0 issues and no warnings, `go tool govulncheck . ./internal/...` exit 0 (see design decision 4).
- Disposable copy with one unformatted file: `golangci-lint fmt --diff . ./internal/...` exit 1 with a diff, file left unrewritten.
- `go mod tidy -diff` exit 0, `go mod verify` printed `all modules verified`.

Stop on a contract change or after three correction rounds. A blocked, flaky or skipped required case keeps the change open.

## Workflow follow-up

- Archive `harden-ci-lint-and-sync-docs` after review and verification pass.
