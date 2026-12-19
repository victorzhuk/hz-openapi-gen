# Design

## Context

See `proposal.md` for motivation. Local verification showed `golangci-lint run . ./internal/...` passes with 0 issues but prints two warnings on every run because `.golangci.yml` excludes `testdata/` with `warn-unused: true` while the lint targets only pass `. ./internal/...`. In `golangci-lint` v2, formatters (`gofmt`, `goimports`) run only under `golangci-lint fmt`, which neither CI workflow invokes.

## Goals / Non-Goals

**Goals:**
- Make CI catch formatting drift, data races, and hangs via bounded test/lint commands.
- Make `golangci-lint run . ./internal/...` emit zero warnings and enforce `nolintlint` specificity + explanations.
- Keep `README.md` and `docs/*` 100% truthful to the actual CLI, tests, golden workflow, and generated dependencies.

**Non-Goals:**
- Adding release automation (GoReleaser) or container builds (out of scope for this change).
- Changing Go source code behavior (handled by the other three changes).

## Decisions

1. **Unused `testdata/` exclusion warnings in `.golangci.yml`**
   - Because `testdata/` contains committed golden Go snapshots that are not part of `. ./internal/...` (and `go test ./...` skips `testdata/` automatically), retain the source package scope. Keeping `warn-unused: true` and removing the redundant `testdata/` path rules eliminates the warnings while preserving `warn-unused` protection for real rule exclusions like `_test\.go`.
   - Note: `golangci-lint run ./...` still skips directories named `testdata` by Go toolchain rules.

2. **Enabling `modernize` linter**
   - Enable `modernize` after `modernize-go-idioms-and-packages`. Recheck findings against the final tree with the CI pin.

3. **Bounded test commands in `Makefile` and CI**
   - Bound each Make test recipe with `timeout 10m` and each CI test job with a 15-minute deadline. Include `golden` and `test-generated`. Standardize test invocations with `-timeout 2m -p 2 -parallel 2`. Exception: invocations that include `TestGeneratedServiceCompiles` (`make test`, `make test-race`, `make test-generated`) use `-timeout 8m`, because the network compile gate cannot fit 2m; the CI `test-short` job keeps 2m since `-short` skips that test (and `timeout-minutes: 15` on GitHub Actions jobs) and run `-race` in CI `test-short` so data races cannot merge silently.

4. **Vulnerability job (`govulncheck`)**
   - Verify `go tool govulncheck . ./internal/...` in an environment with network access before removing `allow_failure: true` / `continue-on-error: true`. Record the Go version, scan status and findings. A network error or timeout leaves verification blocked. A finding requires triage. Recorded result: image golang:1.26 (go1.26.12), x/vuln v1.11.0, x/tools v0.54.0, `go tool govulncheck . ./internal/...` printed `No vulnerabilities found.` and exited 0 with network access. If the scanner completes cleanly on Go 1.26, make it a blocking gate; if the upstream `x/tools` panic still reproduces, keep `allow_failure`/`continue-on-error` and carry the exact explanatory comment in both `.github/workflows/ci.yml` and `.gitlab-ci.yml`.

## Risks / Trade-offs

- [Enabling `golangci-lint fmt --diff` in CI may fail on unformatted files until formatted] -> Run `make fmt` and `golangci-lint fmt --diff . ./internal/...` locally before merging.
- Both pipelines already pin `v2.12.2`. Keep that pin. Verify a deliberately unformatted disposable source fails the formatting gate without modifying it. Check clean input also passes.
