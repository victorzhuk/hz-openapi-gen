# Proposal

## Why

Several OpenAPI extraction and code-generation edge cases currently produce uncompilable or semantically broken Go code without warning: non-alphanumeric tags emit hidden `.go` files that `go build` ignores, zero-operation specs emit an unused import of a nonexistent `handler` package, non-object component schemas silently become empty `struct{}` types, non-schema `$ref` pointers generate references to nonexistent types, colliding Hertz path parameters panic at runtime, and untyped `map[string]any` template inputs hide key typos. Closing these gaps makes generated output compile reliably across real-world OpenAPI 3.x documents.

## What Changes

- Guard `openapi.FileStem` against empty sanitized stems (trimming whitespace on tags and falling back to `"generated"`) so `biz/handler/.go` can never be emitted, and simplify `openapi.Exported` to case-class tests (`unicode.IsUpper` / `unicode.IsLower`) instead of comparing `ToUpper` with `ToLower`.
- Merge PathItem-level `parameters` with operation-level `parameters` (operation overrides path-level by `name` + `in`).
- Emit defined Go types (`type Status string`, `type PetList []Pet`, `type Counts map[string]int32`) for primitive, array, and map-only component schemas instead of silent empty `struct{}` definitions, and emit `type Foo any` with `SCHEMA_ONE_OF_UNSUPPORTED` / `SCHEMA_ALLOF_UNSUPPORTED` warnings for `oneOf`/`anyOf`/`allOf` component schemas.
- Validate `$ref` targets in fields and request bodies so only local top-level `#/components/schemas/<name>` references pointing to an existing component schema emit a typed model reference; other references emit a clear diagnostic (`SCHEMA_REF_UNSUPPORTED` / `REQUEST_BODY_REF_UNSUPPORTED`) and fall back safely.
- Detect Hertz route collisions (for example `GET /users/{id}` vs `GET /users/{userId}`) as blocking errors (`DUPLICATE_ROUTE`) and warn on partial-segment parameters or literal colons in path segments (`HERTZ_PATH_UNSUPPORTED`).
- Handle zero-operation OpenAPI documents cleanly by omitting the unused `handler` import in `biz/router/register.go` and skipping empty `opid` output and retiring the exact owned constants file on delegate regeneration.
- Emit idiomatic `any` instead of `interface{}` in generated models and diagnostics, escape backticks safely in struct tags, render `FieldDef.Description` comments on model fields, and remove dead unused extraction code (`primaryResponseModel`, `extractResponses`, and unread `SpecModel`/`OpDef`/`ModelDef` fields).
- Replace all `map[string]any` template data in `internal/generator` with typed structs, enable `template.Option("missingkey=error")`, hoist `modelDir`/`modelImport` out of the handler loop, and retain the explicit delegate alias.

## Capabilities

### New Capabilities
- `openapi-extraction-and-codegen`: Sound OpenAPI-to-Go extraction and rendering for file stems, component schema shapes, `$ref` target validation, path parameter inheritance, Hertz route conflict detection, zero-operation specs, `any` typing, backtick-safe struct tags, and typed templates.

### Modified Capabilities
- `delegate-handler-generation`: Preserve configured aliases and handle zero-operation specs cleanly.

## Impact

- Affected packages: `internal/openapi/*`, `internal/generator/*`, `internal/writer/*`, `main.go`, `main_test.go`, `CHANGELOG.md`, `testdata/golden-delegate/biz/handler/*.go`, `README.md`, `docs/architecture.md`.
- **Golden review**. Check changes for dynamic types and field descriptions. Delegate aliases remain explicit.
- **Internal API change**: Dead fields (`SpecModel.Title`, `SpecModel.Version`, `OpDef.Description`, `OpDef.Tag`, `OpDef.ResponseModel`, `OpDef.Responses`, `ResponseDef`, `ModelDef.SourceRef`) are removed from `internal/openapi`.
