# Tasks

## 1. Linter Configuration and Makefile Hygiene

- [ ] 1.1 Update `.golangci.yml` to remove the unused `testdata/` exclusion warnings, add `settings.nolintlint` (`require-specific: true`, `require-explanation: true`), prune inapplicable `bodyclose`/`rowserrcheck`/`sqlclosecheck` linters, and enable `modernize` (after the modernization sprint); verify `golangci-lint config verify && golangci-lint run . ./internal/...` exits `0` with zero warnings and zero issues.
- [ ] 1.2 Clean up `Makefile`: remove unused `DOTENV` include boilerplate, add explicit `-timeout`, `-p`, and `-parallel` bounds to `test`, `test-unit`, `test-race`, `test-generated`, and `golden`, and add a `fmt-check` target (`golangci-lint fmt --diff $(SRC_PKGS)`); verify `make help`, `make fmt-check`, and `make test-unit` succeed.

## 2. CI Pipeline Hardening

- [ ] 2.1 Update `.github/workflows/ci.yml` and `.gitlab-ci.yml` to run `golangci-lint fmt --diff . ./internal/...`, enable `-race` with explicit `-timeout`/`-p`/`-parallel` bounds in `test-short`, bound both providers’ jobs and Make recipes with outer deadlines, add `-count=1` and timeout bounds to `test-generated-service`, and verify the shared `v2.12.2` pin; verify workflow YAML validity and local command parity.
- [ ] 2.2 Verify `go tool govulncheck . ./internal/...` on the current Go 1.26 / `x/vuln v1.11.0` toolchain and either promote the vulnerability job to blocking (removing `continue-on-error`/`allow_failure`) or synchronize the explanatory comment across both CI files. Preserve the existing module edit. Run `go mod tidy -diff` and `go mod verify` on the declared toolchain. Report drift separately.

## 3. Documentation Synchronization

- [ ] 3.1 Update `README.md` to add `-module` to the Flags table, document GitHub Actions alongside GitLab CI, align the pipeline stages with `docs/architecture.md`, and normalize flag/prose casing; verify every flag in `main.go` matches the `README.md` table.
- [ ] 3.2 Fix verified inaccuracies in `docs/runbook.md` (remove `-module` from `-validate-only` example, replace `libopenapi` with `hertz` under `TestGeneratedServiceCompiles` troubleshooting) and `docs/developer-guide.md` (fix `TestWriterMerge` -> `TestWriteMergesGeneratedHandler`, correct golden-snapshot instructions to match `TestGenerateGolden`), and confirm every documented command and test name exists in the repo.
- [ ] 3.3 Verify clean and deliberately unformatted disposable inputs with the pinned formatter. Require failure on drift without rewriting files. Distinguish scan findings, reproducible panic and unavailable network. Verify every test recipe has a process deadline and worker caps.

## Acceptance

Use existing-service-strict coverage. Record revision, command, toolchain, exit status and skips. Run `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...`.
Run `timeout 10m make test-generated GOFLAGS="-p=2 -parallel=2 -timeout=8m"` separately. Require build and vet for every generated fixture.
Stop on a contract change or after three correction rounds. A blocked, flaky or skipped required case keeps the change open.

## Workflow follow-up

- Archive `harden-ci-lint-and-sync-docs` after review and verification pass.
