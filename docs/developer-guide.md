# Developer Guide


| Command | Purpose |
|---------|---------|
| `make test-unit` | Run unit + golden tests with the race detector, skip the network-dependent compile gate |
| `make build` | Compile source packages |
| `make fmt-check` | Fail on unformatted Go source files without rewriting them |
| `make lint` | Check formatting (`fmt-check`), validate `.golangci.yml` and run the curated enterprise lint/static-analysis/security gate |
| `make vulncheck` | Scan reachable source packages for known vulnerabilities |
| `make test-generated` | Generate real services into temp dirs and run `go mod tidy`, `go build ./...`, and `go vet ./...` |
| `make golden` | Refresh generator golden snapshots |

## Adding OpenAPI extraction behavior

Extraction lives entirely in `internal/openapi/*`. Changes go here when you need to:

- Add support for a new OpenAPI construct (new schema types, parameter styles, response media types).
- Change how Go names or types are computed.
- Add or change diagnostic codes.

**Rules:**

- All Go names (handler names, model names, field names) must be computed during extraction and stored in `SpecModel`. Never compute names during rendering.
- Add tests in `internal/openapi/*_test.go`. Use `testdata/minimal.yaml` for targeted tests and `testdata/petstore.yaml` for integration-level coverage.
- Name diagnostic codes for the construct or conflict. Use `SCHEMA_*` for schema constructs and `REQUEST_BODY_*` for request bodies. Collision codes include `DUPLICATE_HANDLER_NAME`, `DUPLICATE_FIELD_NAME`, and `DUPLICATE_MODEL_FILE`.

## Changing generated templates

Templates are defined as Go string constants in `internal/generator/templates.go`:

| Constant | Contains | Rendered by |
|----------|----------|-------------|
| `routerTmpl` | `{{define "router"}}` — full router file | `render("router", …)` |
| `handlerTmpl` | `{{define "handler"}}` — full handler file skeleton | `render("handler", …)` |
| `handlerFuncTmpl` | `{{define "handlerFunc"}}` — single handler function | `renderHandlerFunc(…)` |
| `delegateHandlerTmpl` | `{{define "delegateHandler"}}` — full delegate handler file (cover mode) | `render("delegateHandler", …)` (delegate mode) |
| `opidConstantsTmpl` | `{{define "opidConstants"}}` — operationId constants file | `render("opidConstants", …)` (delegate mode) |
| `modelTmpl` | `{{define "model"}}` — full model file | `render("model", …)` |
| `mainTmpl` | `{{define "main"}}` — full main.go | `render("main", …)` |
| `generateTmpl` | `{{define "generate"}}` — full generate.go | `render("generate", …)` |

**Critical rule:** `renderHandlerFunc` returns a raw Go function snippet — it does **not** call `gocode.FormatGo`. Do not change `renderHandlerFunc` to format its output. `go/format.Source` requires a complete Go file (with `package` declaration), and formatting a bare function snippet will fail. The function snippet is later appended to a complete handler file, and only the final merged file is formatted by `writer.mergeGoFile`.

The delegate templates do not use `renderHandlerFunc`: `delegateHandlerTmpl` renders a complete file (package, imports, and every handler function for the tag) and goes through `render`, so it is formatted as a whole. `opidConstantsTmpl` renders the complete constants file the same way.

When you change a template, regenerate golden snapshots:

```
make golden
go test ./internal/generator/...
```

## Adding a generated file type

Before writing code, decide which of the three existing modes fits:

| If the file… | Use |
|--------------|-----|
| Is fully owned by the generator, can be replaced entirely | `WriteCover` |
| Should be written once and never touched again | `WriteCreate` |
| Should be extended incrementally (append missing pieces) | `WriteMerge` |

If no existing mode fits, add a new `WriteMode` constant in `internal/generator/generator.go`, add the corresponding branch in `internal/writer/writer.go:Write`, and write writer tests before generator tests. The writer is the safety boundary — test it first.

## Updating handler merge behavior

Handler merge is coordinated across three places:

1. `generator.GoMergePlan` — the merge plan structure in `generator.go`.
2. `writer.mergeGoFile` — the merge implementation in `writer.go`.
3. `writer/writer_test.go` — writer tests covering merge.

`gocode.ParseGoFile` uses one `go/parser` pass to inspect the existing handler.
Duplicate detection matches only package-level functions. Receiver methods and
comments do not count. A parse error aborts the batch. Delegate markers count
only as exact `// delegated` comments within AST function body spans, regardless
of braces in strings or comments.

Duplicate detection is package-scoped: `writer.declaredElsewhere` parses every
other regular `.go` file of the target directory first, and a function found
there is dropped from the plan with a warning that names the file. `_test.go`
files and files that do not parse are not counted; an unparsable file warns.
The check does not depend on `-force`.

`(*gocode.GoFile).AddImport` updates the same parsed file. The merge assumes
that a plain import binds the last segment of its path. It does not read the
declared package name of the imported package. An aliased import binds its
explicit name. The merge reuses an existing path with the requested binding. A
name bound to another path, or a required path with an incompatible alias,
aborts the batch.

When changing merge behavior, update the applicable writer tests, such as `TestWriteMergesGeneratedHandler`. Update the generator tests if the plan changes.

## Golden files

Golden snapshots live under `testdata/golden/` and are generated from `testdata/minimal.yaml`.

**Regenerate:**

```
make golden
```

or, equivalently for the generator package:

```
UPDATE_GOLDEN=1 go test ./internal/generator/...
```

**Verify:**

```
go test ./internal/generator/...
```

Golden tests compare the rendered output byte-for-byte. Any template, name computation, or type-mapping change that affects output requires a golden update.

## Testing delegate handler mode

Delegate mode has its own golden fixtures and dedicated tests:

- `testdata/golden-delegate/` — golden snapshots for delegate mode, including the `biz/opid/opid.go` constants file. Regenerate the same way: `UPDATE_GOLDEN=1 go test ./internal/generator/...` (or `make golden`).
- `TestGenerateDelegateGolden` (`internal/generator`) — byte-for-byte comparison of delegate-mode output against `testdata/golden-delegate/`.
- `TestDelegateHandlersReferenceConstants` (`internal/generator`) — asserts delegate handler bodies contain no `StatusNotImplemented`/`BindAndValidate` and reference `opid.<FuncName>` constants rather than string literals.
- `TestRunDelegateModeValidation` (`main_test.go`) — covers default mode, valid delegate mode, and the usage-error paths (missing import/function, invalid identifiers, reserved package name).
- `TestRunDelegateModeRequiresOperationID` (`main_test.go`) — non-empty `operationId` is enforced regardless of `-strict`.
- The `delegate` subtest of `TestGeneratedServiceCompiles` (`main_test.go`) — writes a tiny local delegate package alongside the generated service and asserts it builds and vets (skipped in `-short`, needs the module cache).

The writer side of mode switches is covered by `TestWriteStubToDelegateReplacesWithoutForce`, `TestWriteCoverAcceptsGeneratedMarker`, and `TestWriteDelegateToStubEmitsWarning` in `internal/writer/writer_test.go`.

`TestRunBindsJSONBodyWithCharsetParameter` (`main_test.go`) covers a JSON request body with a `charset` parameter. `TestRunGenerateDirectiveReplaysDollarPath` (`main_test.go`) covers a `go generate` replay of a spec path that contains `$`.

## Adding fixtures

- Place new OpenAPI specs in `testdata/*.yaml`.
- `make golden` does not discover new specs. `TestGenerateGolden` and `TestGenerateDelegateGolden` in `internal/generator/generator_test.go` read `testdata/minimal.yaml` only. To snapshot a new spec, add a snapshot test in `internal/generator` (`make golden` runs that package only) that renders it and writes under a golden directory, then run `make golden` to create the files.
- If the spec is only for extraction or writer tests, no golden update is needed.
