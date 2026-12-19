# Architecture

## Purpose

`hz-openapi-gen` generates CloudWeGo Hertz routers, handler stubs, model structs, an optional `main.go`, and an optional `generate.go` directly from an OpenAPI 3.x document. OpenAPI is the source of truth; no intermediate IDL or code generator (hz, thriftgo, protoc) is involved.

## Pipeline

`load → extract → render → write`

### 1. Load (`internal/openapi`)

`openapi.Load` parses raw YAML or JSON bytes through `libopenapi.NewDocument` and `BuildV3Model`. Swagger 2.0 documents are rejected at this stage. The caller receives a resolved `*v3.Document` with all `$ref` pointers resolved.

### 2. Extract (`internal/openapi`)

`openapi.Extract` walks the resolved document and produces an `openapi.SpecModel`:

- Paths are iterated in source order; `components.schemas` in source order.
- `operationId` becomes the exported Go handler name (`FuncName`) via `openapi.Exported`, preserving known initialisms (e.g. `getUserByID` → `GetUserByID`).
- OpenAPI path templates are rewritten to Hertz syntax (`{id}` → `:id`) by `openapi.hertzPath`.
- PathItem parameters are inherited by each operation; an operation parameter with the same `name` and `in` replaces the inherited one.
- A schema `$ref` resolves to a Go type name only when it targets an existing top-level `#/components/schemas/<name>`. Other references warn (`SCHEMA_REF_UNSUPPORTED`, `REQUEST_BODY_REF_UNSUPPORTED`) and fall back to `any` or an untyped request. References the loader cannot resolve fail the load.
- A component schema that is not an object with properties becomes a defined type (`type Status string`, `type PetList []Pet`, `type Counts map[string]int32`). `oneOf`, `anyOf`, and `allOf` components warn (`SCHEMA_ONE_OF_UNSUPPORTED`, `SCHEMA_ALLOF_UNSUPPORTED`) and emit `type <Name> any`. Inline unions use `any` and warn with the same codes. Inline request bodies warn and stay untyped. Inline response bodies stay untyped without a warning.
- A request body binds a typed model from the first JSON media type, matched by normalized type: `application/json` with parameters or any letter case, then `application/*+json`. A request body with no JSON media type warns (`REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED`) and stays untyped.
- Diagnostics (`diag.Set`) collect blocking errors and non-blocking warnings, reported in a stable deterministic order.

Blocking name collisions include:

- `DUPLICATE_HANDLER_NAME`: two operations map to the same Go handler name.
- `DUPLICATE_FIELD_NAME`: two properties in one schema map to the same Go field.
- `DUPLICATE_MODEL_FILE`: two schemas map to the same model file.
- `DUPLICATE_ROUTE`: two operations share a method and a Hertz route, because Hertz matches `:param` segments by position.

`HERTZ_PATH_UNSUPPORTED` is a warning for a path segment with a partial parameter (`{name}.{ext}`) or a literal colon.

All Go names, types, and Hertz paths are fully computed during extraction. The generator package never touches `libopenapi`.

### 3. Render (`internal/generator`)

The CLI and `generator.Generate` share option checks through `generator.ValidateOptions`.

`generator.Generate` produces `[]generator.GeneratedFile` in this fixed order:

| # | Kind | Mode | File(s) |
|---|------|------|---------|
| 1 | router | `WriteCover` | `biz/router/register.go` |
| 2 | opid | `WriteCover` | `biz/opid/opid.go` (delegate mode, at least one operation) |
| 3 | handler | `WriteMerge` (stub) / `WriteCover` (delegate) | `biz/handler/{tag}.go` (one per tag) |
| 4 | model | `WriteCover` | `biz/model/{schema}.go` (one per schema) |
| 5 | main | `WriteCreate` | `main.go` (optional, `-generate-main`) |
| 6 | generate | `WriteCreate` | `generate.go` (default, `-generate-go-generate`) |

`generate.go` uses `//go:build generate` so `go generate` scans it without including it in ordinary builds.

In delegate mode, handlers render from the `delegateHandler` template and write as `WriteCover` with `DoNotEditMarker` (fully owned, replaced on regen). In the default stub mode they render from `handler`/`handlerFunc` and write as `WriteMerge` with `GeneratedMarker` (extension points).

Templates are defined as named Go constants in `templates.go` and rendered with `text/template` from typed structs with `missingkey=error`, so an unknown field fails the render. A spec with zero operations renders `register.go` without the handler import. Complete files go through `render`, which applies `gocode.FormatGo` (`go/format.Source`) with a hard failure on invalid Go. Standalone handler functions go through `renderHandlerFunc`, which returns raw function snippets — these are never formatted as standalone Go files because `go/format.Source` requires a complete file.

### 4. Write (`internal/writer`)

`writer.Write` checks the plan before modifying generated files. It uses `os.Root`
to contain file operations within `-out` and writes each file to a temporary file
in the target directory before renaming it into place. A late I/O error can leave
earlier changes in place.

## Data model

`openapi.SpecModel` is the single data structure shared between extraction and generation:

| Type | Purpose |
|------|---------|
| `SpecModel` | Top-level container: `Operations []OpDef`, `Models []ModelDef` |
| `OpDef` | One HTTP operation: `OperationID`, `FuncName`, `Method`, `OpenAPIPath`, `HertzPath`, `Summary`, `HandlerFile`, `RequestModel`, `Parameters []ParamDef` |
| `ModelDef` | One Go type: `Name`, `Fields []FieldDef`, `Description`. `UnderlyingType` is set instead of `Fields` when the schema is a defined type. `UsesTime()` reports a `time.Time` in either. |
| `FieldDef` | one struct field: `Name` (exported Go), `JSONName`, `GoType`, `Required`, `Description` |
| `ParamDef` | Path/query/header/cookie parameter: `Name`, `GoName`, `In`, `Required`, `SchemaType`, `GoType`, `BindTag` |

Name computation (`openapi.Exported`, `openapi.FileStem`, and the unexported `openapi.schemaRefName`, which resolves a schema `$ref` to a component name) is deterministic and stateless. The `UsesTime()` method on `ModelDef` avoids an unconditional `"time"` import in model files.

`openapi.Exported` prefixes `X` when needed to make an identifier exported (for example, `بحث` becomes `Xبحث`). `openapi.FileStem` appends `_gen` to handler and model file stems ending in a `test`, GOOS, or GOARCH segment.

## Generated file modes

| Mode | Applies to | Marker required | Behavior on existing file |
|------|-----------|-----------------|--------------------------|
| `WriteCover` | Router, models, opid constants, delegate handlers | `DoNotEditMarker` (or `GeneratedMarker`) | Replace entire content. Identical content is skipped (no write). A file carrying either marker is accepted, so a stub→delegate switch regenerates handler files without global `-force`. |
| `WriteCreate` | `main.go`, `generate.go` | None | Skip if exists; never overwrite. |
| `WriteMerge` | Stub handlers | `GeneratedMarker` (or `DoNotEditMarker`) | Append only missing package-level functions. Existing custom code is preserved. |

**Markers:**

- `generator.DoNotEditMarker`: `// Code generated by hz-openapi-gen. DO NOT EDIT.`
- `generator.GeneratedMarker`: `// Code generated by hz-openapi-gen.`

Without `-force`, both `WriteCover` and `WriteMerge` accept either marker.
A marker counts only as a complete line comment before `package`. A
`//go:build` line may precede it. A missing marker raises
`writer.ErrUnsafeOverwrite` (exit code 3).

With `-force`, overwrite and merge marker checks are skipped. Stub handlers are still merged, never overwritten.

## Handler merge semantics

Handler merge is a structured append, not a text diff. Each `generator.GeneratedFile` with `Mode: WriteMerge` carries a `*generator.GoMergePlan`:

- `GoMergePlan` holds `[]GoFunction`.
- Each `GoFunction` has a `Name` (e.g. `GetUserByID`), `Content` (raw function snippet from `renderHandlerFunc`), and `Imports []GoImport`.

The writer parses the existing handler file once with `go/parser`. A parse error
aborts the batch. `writer.mergeGoFile` then uses that parsed file:

1. Skip a handler if a package-level function already has its name. Receiver methods and comments do not count.
2. Add imports to the same parsed file. Reuse an import with the same path and
   binding. Abort the batch if the name binds a different path or the required
   path has an incompatible alias.
3. Append the function snippet at the end of the file with a blank-line separator.
4. Format the entire merged file with `gocode.FormatGo` (`go/format.Source`). Any failure here aborts the entire write.

Before the merge, `writer.declaredElsewhere` parses every other regular `.go`
file of the target directory (`_test.go` files excluded; a file that does not
parse warns and is skipped). A planned function declared there is dropped
with a warning: `handler <path>: function <name> is already declared in <sibling> and was not generated again`. A missing target receives only the remaining functions, through a bare skeleton built by `writer.mergeSkeleton`; when nothing remains, no file is written. `-force` does not bypass this check.

**Delegate→stub diagnostic.** The writer detects exact `// delegated` comments
within AST function body spans. Braces in strings or comments do not affect
these spans. Merge keeps existing delegate bodies and records a warning per
function: `handler <path>: existing function <name> was generated in delegate mode and was not replaced`.
Warnings are collected in `Result.Warnings` and reported by `main`. To regenerate
fresh stubs, delete or rename the delegate handler files first.

## Delegate handler mode

Delegate mode (`-handler-mode=delegate`) dispatches each operation to one function. Set `-delegate-import` (import path), `-delegate-package` (package name), and `-delegate-func` (exported function name). The package must be a Go identifier other than `_`. Reserved package names: `context`, `app`, `consts`, `opid`, `ctx`, and `c`. The delegate import must differ from the generated `opid` import.

In delegate mode:

- Handlers render from the `delegateHandler` template and write as `WriteCover` with `DoNotEditMarker`. Each handler calls `<package>.<func>(ctx, c, opid.<Operation>)` and is replaced wholesale on regeneration.
- An operationId constants file (`biz/opid/opid.go`, kind `opid`, `WriteCover`, `DoNotEditMarker`) is emitted from the `opidConstants` template — one exported constant per operation, named like the handler func and valued with the verbatim `operationId`. This makes the dispatch key a single source of truth: a spec rename changes the constant and fails to compile in callers.
- With zero operations the constants file is not emitted. The run passes `biz/opid/opid.go` to the writer as a stale file: a copy with `DoNotEditMarker` is removed, and any other file at that path is kept even with `-force`.
- Generated handlers always bind the delegate import with an explicit alias, so the imported package may declare another name.
- Every selected operation must have a non-empty `operationId`, regardless of `-strict`; otherwise generation fails before any file is written.

Safe mode switches: `WriteCover` accepts either `DoNotEditMarker` or `GeneratedMarker`, so a stub→delegate switch regenerates the tool-owned handler files without global `-force`. A delegate→stub switch is the inverse — merge keeps the existing delegate bodies and emits a per-function warning (see [Handler merge semantics](#handler-merge-semantics)).

## Package responsibilities

| Package | Role |
|---------|------|
| `main.go` | CLI entry point: flag parsing, orchestration, exit codes, result reporting |
| `internal/openapi` | OpenAPI loading (`libopenapi`), extraction to `SpecModel`, Go name computation, schema-to-Go-type mapping |
| `internal/generator` | Option validation, template definitions, `Generate` orchestration, file plan construction, generated package path construction, `GoMergePlan`, handler-mode selection |
| `internal/gocode` | Go formatting (`go/format.Source`), AST inspection and import insertion |
| `internal/writer` | Preflight, write-mode dispatch, marker checks, handler merge, per-file atomic writes, stale-file pruning |
| `internal/diag` | Diagnostic collection and deterministic reporting |
| `testdata/` | Spec fixtures (`minimal.yaml`, `petstore.yaml`) and golden snapshots (`golden/`, `golden-delegate/`) |

## Safety rules

1. **Router and model files are disposable.** Regeneration replaces them. It also removes stale regular `.go` files with the full `DO NOT EDIT` marker directly under `model` and, in delegate mode, `handler`. Files outside those directories, unmarked files, and files with only the stub marker are not pruned.
2. **Optional `main.go` and `generate.go` are create-only.** Once present, they are never overwritten by the generator — even with `-force`.
3. **Stub handler files are extension points.** Custom code between generated handler functions is preserved. Only missing functions are appended. Delegate handler files, by contrast, are fully owned and replaced on regeneration.
4. **Unmarked existing files are refused** unless `-force` is set. This prevents the generator from silently overwriting hand-written code.
5. **Preflight before file changes.** Target read errors other than "not exist", parse errors, format errors, import conflicts, and marker violations abort the batch. If a preserved stub references a model scheduled for removal, preflight refuses the batch even with `-force`.
6. **Handler file format errors block the entire generation.** If a handler file does not parse as valid Go, the generator refuses to merge and directs the operator to fix the file.
7. **Delegate mode owns handler files.** Switching a service to delegate mode overwrites stub handler bodies because they carry `GeneratedMarker`, which cover mode accepts. This is opt-in and intended; a service carrying real handler logic is not a delegate-mode candidate.
