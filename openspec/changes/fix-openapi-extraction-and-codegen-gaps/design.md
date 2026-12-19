# Design

## Context

See `proposal.md` for motivation. Extraction (`internal/openapi`) and template rendering (`internal/generator`) currently assume every component schema is a flat object with properties, every `$ref` points to a top-level generated schema, every spec has at least one operation, and template contexts are untyped `map[string]any` values.

## Goals / Non-Goals

**Goals:**
- Guarantee that extraction and generation emit valid, compilable Go for schema-only specs, non-object component schemas, non-alphanumeric tags, backtick JSON names, and PathItem-level parameters.
- Turn silent broken-code cases (non-schema `$ref`, Hertz route conflicts, `oneOf`/`anyOf`/`allOf` component schemas) into explicit diagnostics.
- Replace untyped `map[string]any` template inputs with typed structs and `missingkey=error`.
- Prune genuinely dead extraction code and modernize generated dynamic types from `interface{}` to `any`.

**Non-Goals:**
- Generating Go `const` enum values or full request-parameter binding structs (kept out of prototype scope; `OpDef.Parameters` remains extracted for future request-struct work).
- Recursive `allOf` inheritance flattening across cyclic schemas (component-level `allOf` warns with `SCHEMA_ALLOF_UNSUPPORTED` and emits `type <Name> any`, matching inline `allOf`).
- Changing CLI exit codes or writer containment (covered by `harden-cli-and-writer-safety`).

## Decisions

1. **Component schema representation (`ModelDef.UnderlyingType`)**
   - Add `UnderlyingType string` to `ModelDef`. When `UnderlyingType != ""`, `modelTmpl` renders `type {{.Name}} {{.UnderlyingType}}`; otherwise it renders `type {{.Name}} struct { ... }`.
   - In `extractModels`:
     - If `len(sch.OneOf) > 0 || len(sch.AnyOf) > 0`: warn `SCHEMA_ONE_OF_UNSUPPORTED`, set `UnderlyingType = "any"`.
     - If `len(sch.AllOf) > 0`: warn `SCHEMA_ALLOF_UNSUPPORTED`, set `UnderlyingType = "any"`.
     - If `firstType(sch.Type)` is `string`, `integer`, `number`, `boolean`, `array`, or (`object`/empty with `AdditionalProperties` and no `Properties`, for schema-valued maps): resolve via `goTypeForSchema` and set `UnderlyingType`.
     - Otherwise extract `Fields` as a struct.
   - For map-only objects with boolean additional properties, true emits `map[string]any` and false keeps a closed struct.
   - Update `ModelDef.UsesTime()` to check both `m.UnderlyingType` and every `f.GoType`.
   - *Alternative considered:* Always emit `struct{}` and warn. Rejected because named string enums (`type Status string`) and named arrays (`type PetList []Pet`) are ubiquitous in OpenAPI and trivial to emit idiomatically.

2. **Strict local schema `$ref` resolution**
   - Build the set of valid component schema names (`doc.Components.Schemas` keys) before extracting operations and models, and add `schemaRefName(ref string, known map[string]bool) (string, bool)` that requires exact prefix `#/components/schemas/` with no nested `/` segment and presence in `known`.
   - Propagate the same schema set through parameters, fields, array items, map values and JSON request schemas. Loader errors remain fatal. Use `schemaRefName` in both `goTypeForProxy` and `requestModel`. Non-matching refs emit `SCHEMA_REF_UNSUPPORTED` (falling back to `any`) or `REQUEST_BODY_REF_UNSUPPORTED` (falling back to untyped request).

3. **Parameter inheritance, empty services and route conflicts**
   - Merge parameters per operation without mutating the PathItem. Replace matching pairs in place and append new pairs in declaration order.
   - Omit the handler import for empty routes. In empty delegate runs, pass only the exact stale constants path to the writer. Require the full ownership marker and the same preflight and preview rules. Stub runs preserve constants for previously delegated bodies.
   - Normalize each Hertz path by replacing `:param` segments with a canonical placeholder (`:`) to form a conflict key `METHOD + " " + normalizedPath`. Track `seenRoute[key]` and emit blocking error `DUPLICATE_ROUTE` on collision.
   - Inspect each slash-separated segment of the raw OpenAPI path: if a segment contains `{...}` alongside other characters (e.g. `{name}.{ext}`) or contains a literal `:` (e.g. `{id}:archive`), emit `HERTZ_PATH_UNSUPPORTED`.

4. **Backtick-safe struct tags & typed templates**
   - Change `jsonTag(f openapi.FieldDef) string` to return the complete Go struct tag literal: `` `json:"..."` `` in the normal case, and `strconv.Quote("json:" + strconv.Quote(val))` when `f.JSONName` contains `` ` ``.
   - Remove the surrounding raw delimiters from the template. Preserve `omitempty` and verify the tag value by reflection.
   - Define unexported typed template structs (`routerData`, `handlerData`, `delegateHandlerData`, `opidData`, `modelData`, `mainData`, `generateData`) in `internal/generator/templates.go` and configure `template.New("hz").Option("missingkey=error")`.
   - Keep the explicit delegate alias. A path basename cannot establish the package declaration.

5. **Dead model field cleanup**
   - Remove unused `SpecModel.Title`, `SpecModel.Version`, `OpDef.Description`, `OpDef.Tag`, `OpDef.ResponseModel`, `OpDef.Responses`, `ResponseDef`, `ModelDef.SourceRef`, `primaryResponseModel`, and `extractResponses`. Retain `OpDef.Parameters` and `ParamDef` because PathItem inheritance directly fixes documented parameter extraction.
   - Render `FieldDef.Description` as folded `//` comments above struct fields in `modelTmpl`.
6. **`Exported` lead check**
   - The `X` prefix applies when the lead rune is not a letter, or is a letter that is neither upper nor lower (caseless scripts). `!unicode.IsUpper(r)` alone would prefix every lower-case-led name, so `Exported("createUser")` would give `XcreateUser`.

## Risks / Trade-offs

- Review dynamic type and description changes in golden output. Verify delegate imports with a package declaration that differs from its path basename.
- [Removing unused `SpecModel` fields is a breaking change for any external consumer of `internal/openapi`] -> `internal/` packages cannot be imported outside this module; all in-repo callers and tests are updated in the same change.
