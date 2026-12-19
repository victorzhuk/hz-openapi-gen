# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [0.6.1] - 2026-12-19

### Fixed

- In stub mode, a handler function already declared in another file of the same handler package is not generated again. The run warns and names the file, so an operation that moves to another tag, or a renamed tag, no longer produces a duplicate declaration.
- A JSON request body is recognized by its normalized media type: `application/json` with parameters (for example `; charset=utf-8`), any letter case, and `application/*+json`. Any other request body media type warns with `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED`.
- The `//go:generate` directive escapes `$` as `${DOLLAR}`, so a spec path that contains `$` replays unchanged through `go generate`.
- `make verify-mod` runs `go mod tidy -diff` and no longer rewrites `go.mod` or `go.sum`. The CI build jobs fail on an untidy module.

## [0.6.0] - 2026-12-19

### Added

- Component schemas that are not objects with properties become defined Go types: `type Status string`, `type PetList []Pet`, `type Counts map[string]int32`. `oneOf`, `anyOf`, and `allOf` component schemas emit `type <Name> any` and warn with `SCHEMA_ONE_OF_UNSUPPORTED` or `SCHEMA_ALLOF_UNSUPPORTED`.
- Model fields with a `description` get a folded doc comment.
- Path parameters declared on a PathItem are inherited by its operations. An operation parameter with the same `name` and `in` overrides the inherited one.

### Changed

- Generated models use `any` instead of `interface{}`.
- A `$ref` is typed only when it targets an existing `#/components/schemas/<name>`. Other references warn with `SCHEMA_REF_UNSUPPORTED` or `REQUEST_BODY_REF_UNSUPPORTED` and fall back to `any` or an untyped request.
- CI and the Makefile bound every test run with a deadline and worker caps, and the CI short-test job runs with the race detector.
- CI fails on unformatted Go files, and `make fmt-check` reports them locally without rewriting files.
- The linter enforces specific, explained `//nolint` directives, enables `modernize`, and drops `bodyclose`, `rowserrcheck`, and `sqlclosecheck`.
- The CI vulnerability scan is a blocking job.

### Fixed

- A tag without alphanumeric characters no longer produces a hidden `.go` handler file; the handler goes to `generated.go`. A whitespace-only tag falls back to `default`.
- Two operations with the same method and Hertz route (`GET /users/{id}` and `GET /users/{userId}`) fail with `DUPLICATE_ROUTE`, even with `-strict=false`. A partial-segment parameter or a literal colon in a path segment warns with `HERTZ_PATH_UNSUPPORTED`.
- A spec with zero operations generates `register.go` without the handler import, so the output compiles.
- Delegate mode omits `biz/opid/opid.go` for a spec with zero operations and removes the generated constants file when regeneration drops the last operation. A hand-written file at that path stays, even with `-force`.
- A JSON property name with a backtick produces a valid struct tag.
- The README flag table, the runbook and the developer guide match the CLI, the tests, and the golden workflow. The README lists the option rules the CLI enforces with exit code `2`: no empty path segments in `-module` and `-delegate-import`, a letter, digit and `. - + ~ _` whitelist for `-package-base` segments, and no Go keywords for `-delegate-package` and `-delegate-func`.
- `make lint` checks formatting first, and `make test-unit` runs with the race detector and without test caching, so both match the CI jobs they stand for.
- `TestRunPopulatedDelegateBecomesEmpty` skips its compile step under `-short`, so `-short` needs no Hertz module.

## [0.5.0] - 2026-12-18

### Added

- Regeneration removes stale `DO NOT EDIT` Go files from the model directory and, in delegate mode, the handler directory. It keeps unmarked files and files with only the stub marker. A preserved stub that still references a model scheduled for removal blocks the entire run, even with `-force`. Dry runs list removals as `- <path>`.

### Changed

- The CLI and library apply the same option validation before generation, including output package paths and delegate settings.
- Overwrite and merge markers must be complete line comments before `package`. A preceding build tag is allowed.

### Fixed

- `-h` and `--help` exit with status `0`. Positional arguments and invalid options exit with status `2`.
- Stub merge uses the Go syntax tree to distinguish package-level handlers from methods and comments and to detect delegate comments inside function bodies. Unparseable handlers and conflicting imports abort the batch.

### Security

- Preflight checks the batch before changing generated files. Writes stay inside `-out` and use a temporary file and rename for atomic replacement of each file.

## [0.4.0] - 2026-12-18

### Fixed

- `generate.go` uses `//go:build generate` so `go generate ./...` sees its directive. It no longer declares `func main`.
- The generated directive runs the version pinned in the service's `go.mod` (`go get -tool github.com/victorzhuk/hz-openapi-gen@latest`). It resolves `-spec` from the output directory and replays a custom `-package-base`, delegate mode with its `-delegate-*` options, and `-strict=false`.
- model fields that contain `time.Time` in maps or nested arrays now trigger the `time` import.
- two properties that map to the same Go field now fail with `DUPLICATE_FIELD_NAME`.
- two schemas that map to the same model file now fail with `DUPLICATE_MODEL_FILE`.
- Target file read errors other than "not exist" now fail the run. Previously an unreadable target could bypass marker checks without `-force`.
- a zero-value write mode now fails instead of dropping the planned file.
- multi-line `summary` and `description` strings fold to one `//` comment line.
- merging a handler reuses the existing model import without adding a duplicate or a `model` alias.
- handler and model file stems ending in a `test`, GOOS, or GOARCH segment get `_gen` (for example, `unit_test_gen.go` and `windows_gen.go`).
- `Exported` adds `X` when needed for names without a Latin uppercase letter, such as `بحث` -> `Xبحث`.

### Changed

- `Generate` and the CLI reject unknown handler modes. The zero-value mode still means stub.
- `ctx` and `c` are reserved delegate package names.
- inline `allOf` fields warn with `SCHEMA_ALLOF_UNSUPPORTED`. inline request bodies warn with `REQUEST_BODY_INLINE_UNSUPPORTED`. inline response bodies stay untyped without a warning.
- Fresh and merged handler stubs share one body. The generator and writer share the `// delegated` marker. Opid constants reuse the extracted handler name.
- dependencies: `libopenapi` v0.38.1 -> v0.45.5, `x/tools` v0.46.0 -> v0.54.0, `testify` v1.11.1 -> v1.12.1, `x/vuln` v1.4.0 -> v1.11.0.

### Removed

- Unused data-model fields: `Diagnostic.Suggestion`, `FieldDef.ValidationTags`, `OpDef.HertzMethod`, and `ModelDef.PackageName`. Removed the unreachable Go keyword check in name sanitization.

## [0.3.1] - 2026-06-30

### Fixed

- `--version` reported `dev` on binaries installed with `go install` because the build-time ldflag is only applied by `make build`/`make install`. The version now falls back to the module version Go embeds in `go install` builds.

## [0.3.0] - 2026-06-30

### Added

- Delegate handler mode (`-handler-mode=delegate`) for proxy/gateway services. Generated handlers call a configured delegate function with `ctx`, `c`, and a generated operationId constant from `biz/opid/opid.go`.
- OperationId constants file in delegate mode (`biz/opid/opid.go`), cover-mode with DO-NOT-EDIT marker.
- Safe stub↔delegate mode switches: cover mode accepts the generated marker for overwrite, and stub regeneration warns when an existing handler body is a delegate call.
- CLI validation for delegate-mode flags (required import/function, valid Go identifiers, reserved package-name collision) and non-empty operationId enforcement in delegate mode.

## [0.2.2] - 2026-06-24

### Fixed

- Model generation produced an invalid Go field for property names with non-alphanumeric characters. `google.protobuf.Any`'s `@type` property became `X@type`, which `go/format` rejects. `splitWords` now treats any non-alphanumeric rune as a word separator, so `@type` maps to the exported field `Type` while the `json:"@type"` tag is preserved.

## [0.2.1] - 2026-06-19

### Changed

- **Breaking:** `main.go` moved from `cmd/hz-openapi-gen/` to repo root. Install with `go install github.com/victorzhuk/hz-openapi-gen@latest` (no `/cmd/hz-openapi-gen` suffix needed).

## [0.2.0] - 2026-06-19

Re-tag of 0.1.2 — the breaking module-path migration promoted to a minor release line.

## [0.1.2] - 2026-06-19

### Changed

- **Breaking:** Module path migrated from `gitlab.wildberries.ru/travel/travel-backend/adv/core/hz-openapi-gen` to `github.com/victorzhuk/hz-openapi-gen`. Install with `go install github.com/victorzhuk/hz-openapi-gen/cmd/hz-openapi-gen@latest`.

### Fixed

- `gofmt` violation: missing blank line between `const` block and `var` declaration.

## [0.1.1] - 2026-06-19

### Fixed

- `gofmt` violation in `cmd/hz-openapi-gen/main.go`.

## [0.1.0] - 2026-06-19

### Added

- OpenAPI 3.x to CloudWeGo Hertz generator CLI (`main.go`) that emits routers, handler stubs, models, and optional `main.go` / `generate.go` files.
- Direct OpenAPI parsing with `pb33f/libopenapi`, without routing generation through `hz`, `thriftgo`, or `protoc`.
- Deterministic extraction for operation names, Hertz paths, schema models, parameters, responses, diagnostics, and unsupported schema warnings.
- Generated file safety modes: replace generated routers/models, create optional entrypoint files once, and merge missing handler functions while preserving custom handler code.
- Development and CI quality gates for build, short tests, generated-service compilation, linting, and `govulncheck`.
- Project documentation for architecture, developer workflow, and runbook procedures.

[0.6.1]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/victorzhuk/hz-openapi-gen/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/victorzhuk/hz-openapi-gen/releases/tag/v0.1.0
