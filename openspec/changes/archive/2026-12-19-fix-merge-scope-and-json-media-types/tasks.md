# Tasks

## 1. Package-scoped stub merge

- [x] 1.1 Add `writer.declaredElsewhere` and `writer.mergeSkeleton`, filter the merge plan in `Write`, and cover missing target, existing target, all functions skipped, `_test.go` and unparsable siblings, and dry run in `internal/writer/writer_test.go` (`timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./internal/writer/...`).
- [x] 1.2 Add the `stub op moves to another tag file` and `stub op moves to a new tag file` subtests to `TestGeneratedServiceCompiles` in `main_test.go`.

## 2. Normalized JSON media types

- [x] 2.1 Add `openapi.jsonMediaType`, the `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED` warning in `requestModel`, and `TestRequestBodyMatchesNormalizedJSONMediaType` in `internal/openapi/extractor_test.go` (`timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./internal/openapi/...`).
- [x] 2.2 Add `TestRunBindsJSONBodyWithCharsetParameter` to `main_test.go`.

## 3. `$` escape in the generate directive

- [x] 3.1 Escape `$` in `generator.quoteGenerateArg` and add `TestGenerateDirectiveEscapesDollar` in `internal/generator/generator_test.go` (`timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./internal/generator/...`).
- [x] 3.2 Add `TestRunGenerateDirectiveReplaysDollarPath` to `main_test.go`.

## 4. Tidy gate

- [x] 4.1 Run `go mod tidy -diff` in `make verify-mod` and in the CI build jobs.

## 5. Docs and specs

- [x] 5.1 Add the spec deltas for `safe-file-writing`, `openapi-extraction-and-codegen`, and `cli-contract`.
- [x] 5.2 Update `README.md`, `docs/architecture.md`, `docs/runbook.md`, `docs/developer-guide.md`, and `CHANGELOG.md`.

## Acceptance

Use existing-service-strict coverage. Record revision, command, toolchain, exit status and skips.

```
go build . ./internal/...
timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...
timeout 8m go test . -run 'TestGeneratedServiceCompiles|TestRunGenerateDirectiveReplaysDollarPath' -count=1 -timeout 8m -p 2 -parallel 2
make lint
make verify-mod && git status --short
openspec validate 2026-12-19-fix-merge-scope-and-json-media-types --type change --strict --no-interactive
```

`make verify-mod` must leave `git status --short` without `go.mod` or `go.sum` entries. Golden snapshots must not change.

## Workflow follow-up

- Archive `fix-merge-scope-and-json-media-types` after review and implementation verification pass.
