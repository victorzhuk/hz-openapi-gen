# Tasks

## 1. OpenAPI Naming, Parameters, and Route Diagnostics

- [x] 1.1 Trim whitespace on `op.Tags[0]` in `internal/openapi/extractor.go`, guard `FileStem` against empty stems by returning `"generated"`, and simplify `Exported` to test `unicode.IsUpper(r)` / `unicode.IsLower(r)` instead of `unicode.ToUpper(r) == unicode.ToLower(r)`; add unit tests in `internal/openapi/names_test.go` and `internal/openapi/extractor_test.go` (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/openapi/...`).
- [x] 1.2 Merge PathItem-level `item.Parameters` with operation-level `op.Parameters` (operation overrides by `name` + `in`), and add Hertz route collision (`DUPLICATE_ROUTE`) and unsupported path-segment (`HERTZ_PATH_UNSUPPORTED`) diagnostics; add tests in `internal/openapi/extractor_test.go` (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/openapi/...`).

## 2. Schema Shapes, Ref Validation, and Dead Code Removal

- [x] 2.1 Support `ModelDef.UnderlyingType` in `internal/openapi` for primitive, array, and map-only component schemas, emit `any` + warning (`SCHEMA_ONE_OF_UNSUPPORTED` / `SCHEMA_ALLOF_UNSUPPORTED`) for union/composition component schemas, switch all emitted `interface{}` types to `any`, and update `UsesTime()` to inspect `UnderlyingType`; add tests in `internal/openapi/extractor_test.go` (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/openapi/...`).
- [x] 2.2 Validate `$ref` targets against known `#/components/schemas/<name>` keys in `goTypeForProxy` and `requestModel` (emitting `SCHEMA_REF_UNSUPPORTED` / `REQUEST_BODY_REF_UNSUPPORTED` on invalid/deep/missing refs), and remove dead unused extraction code (`primaryResponseModel`, `extractResponses`, `ResponseDef`, and unused `SpecModel`/`OpDef`/`ModelDef` fields); verify with `timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/openapi/...`.

## 3. Typed Templates, Zero-Op Specs, and Delegate Alias Compatibility

- [x] 3.1 Replace all `map[string]any` template contexts in `internal/generator` with typed structs, enable `template.Option("missingkey=error")`, hoist `modelDir`/`modelImport` out of the handler loop, render `ModelDef.UnderlyingType` and `FieldDef.Description` comments, make `jsonTag` backtick-safe, handle zero-operation specs (omit `handler` import in router and omit empty `opid.go`), and keep explicit delegate aliases; add tests in `internal/generator/generator_test.go` (`timeout 5m go test -race -timeout 2m -p 2 -parallel 2 ./internal/generator/...`).
- [x] 3.2 Review affected golden fixtures and refresh only expected differences (`timeout 5m make golden GOFLAGS="-p=2 -parallel=2 -timeout=2m"`), update `README.md` and `docs/architecture.md` for `any`, component defined types, and new diagnostics, and verify with `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...` and `golangci-lint run . ./internal/...`.
- [x] 3.3 Extend TestGeneratedServiceCompiles with both empty modes, populated-to-empty delegate regeneration, a custom base, container time imports and an import ending in `public` that declares `package gateway`. Preview removals, preserve unrelated files and repeat for stability.
- [x] 3.4 Check same-method collisions and distinct methods through the CLI. Test parameter order, loader versus extractor errors, map booleans, tag reflection and folded comments. Remove obsolete Tag initializers from generator tests. Update [Unreleased].

## Acceptance

Use existing-service-strict coverage. Record revision, command, toolchain, exit status and skips. Run `timeout 5m go test -short -race -count=1 -timeout 2m -p 2 -parallel 2 ./...`.
Run `timeout 10m make test-generated GOFLAGS="-p=2 -parallel=2 -timeout=8m"` separately. Require build and vet for every generated fixture.
Stop on a contract change or after three correction rounds. A blocked, flaky or skipped required case keeps the change open.

## Workflow follow-up

- Archive `fix-openapi-extraction-and-codegen-gaps` after review and implementation verification pass.
