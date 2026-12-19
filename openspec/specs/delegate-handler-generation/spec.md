# delegate-handler-generation Specification

## Purpose
Delegate handler mode lets a service keep its handler logic outside generated code: every generated Hertz handler forwards to one configured delegate function with the request context and a generated `operationId` constant, so regeneration never touches hand-written logic.

## Requirements

### Requirement: Delegate handler mode

The generator SHALL provide an opt-in delegate handler mode. In delegate handler mode, every generated operation handler SHALL call a configured delegate function with the current `context.Context`, the Hertz `*app.RequestContext`, and the operation's OpenAPI `operationId` passed as a generated constant. Generated handlers SHALL bind the configured alias explicitly, including when it matches the import path basename.

#### Scenario: Handler delegates with operationId

- **WHEN** the generator runs with delegate handler mode enabled for an operation whose `operationId` is `Adventures_GetProductById`
- **THEN** the generated handler calls the configured delegate function
- **AND** the call passes `ctx`, `c`, and the generated operationId constant whose value is `"Adventures_GetProductById"`

#### Scenario: Handler contains no stub logic

- **WHEN** a handler file generated in delegate mode is inspected
- **THEN** it contains no `StatusNotImplemented` response
- **AND** it contains no request model binding before the delegate call

#### Scenario: Import basename differs from the package declaration

- **WHEN** delegate mode runs with `-delegate-import=example.com/service/internal/public` and `-delegate-package=public`
- **THEN** handlers import `public "example.com/service/internal/public"` and compile even if the imported package declares a different name

#### Scenario: Non-matching delegate import alias is preserved

- **WHEN** delegate mode runs with `-delegate-import=example.com/service/internal/gateway` and `-delegate-package=public`
- **THEN** generated handler files import `public "example.com/service/internal/gateway"`

### Requirement: Generated operationId constants

In delegate handler mode, the generator SHALL emit a cover-mode constants file carrying `DoNotEditMarker` when at least one operation exists, and SHALL omit it when the spec has zero operations. Each exported string constant SHALL be named as the exported `operationId` with the verbatim `operationId` value, and delegate handlers SHALL reference these constants rather than string literals.

#### Scenario: Constant generated per operation

- **WHEN** the generator runs in delegate mode for an operation whose `operationId` is `Adventures_GetProductById`
- **THEN** the constants file declares an exported constant named `AdventuresGetProductByID` with value `"Adventures_GetProductById"`
- **AND** the generated handler passes that constant to the delegate function

#### Scenario: Constants are the single source of dispatch keys

- **WHEN** a handler file generated in delegate mode is inspected
- **THEN** no handler body contains an `operationId` string literal
- **AND** every handler passes a constant from the generated constants file

#### Scenario: Zero operations omits empty opid file

- **WHEN** delegate mode runs on an OpenAPI document with zero operations
- **THEN** no `opid.go` file is emitted

#### Scenario: A populated delegate service becomes empty

- **WHEN** regeneration removes the last operation
- **THEN** the plan retires only the constants file with the exact DO-NOT-EDIT header at `<base>/opid/opid.go` and stale owned handlers
- **AND** dry-run previews the removals and leaves all files intact
- **AND** real regeneration preserves unrelated files, passes build and vet, and a repeat removes nothing
- **AND** a hand-written constants file at that path survives even under `-force`

### Requirement: Delegate target is configurable and validated

The generator SHALL require a delegate import path, package name, and function name in delegate mode. Before rendering or writing files in CLI or library calls, it SHALL validate that the package name is a non-keyword Go identifier other than `_` and not a reserved handler name, the function name is an exported non-keyword Go identifier, and the import path is valid and distinct from the generated `opid` import.

#### Scenario: Missing delegate import fails

- **WHEN** delegate handler mode is enabled without a delegate import path
- **THEN** generation fails before writing files
- **AND** the error names the missing delegate import configuration

#### Scenario: Missing delegate package fails explicitly

- **WHEN** delegate handler mode is enabled without a delegate package name
- **THEN** generation fails before writing files
- **AND** the error names the missing delegate package configuration

#### Scenario: Invalid delegate function name fails

- **WHEN** delegate handler mode is enabled with a delegate function name that is not a valid Go identifier, is a Go keyword, is `_`, or is unexported (such as `serve`)
- **THEN** generation fails before writing files
- **AND** no generated file is changed

#### Scenario: Go keyword or blank identifier as delegate package fails

- **WHEN** delegate handler mode is enabled with `-delegate-package=type` or `-delegate-package=_`
- **THEN** generation fails before writing files
- **AND** no generated file is changed

#### Scenario: Reserved delegate package name fails

- **WHEN** delegate handler mode is enabled with a delegate package name that collides with a reserved handler import name (`context`, `app`, `consts`, `opid`, `ctx`, or `c`)
- **THEN** generation fails before writing files
- **AND** no generated file is changed

#### Scenario: Delegate import collides with generated constants

- **WHEN** the delegate import equals the effective module and package base joined with `opid`
- **THEN** the CLI exits 2 and direct generation returns `ErrInvalidOption` before rendering

#### Scenario: Library caller validation matches CLI validation

- **WHEN** a Go caller invokes `generator.Generate` directly in delegate mode with missing or invalid delegate options
- **THEN** `generator.Generate` returns a validation error before rendering templates

### Requirement: Generate directive replays options and resolves the spec path

The generated `generate.go` SHALL carry a `go:generate` directive that reproduces every non-default generator option: a custom package base, the delegate mode with its delegate import, package and function, and the lenient strict setting. The directive SHALL resolve the spec path relative to the directory that holds `generate.go`, so `go generate` works from any working directory. The file SHALL NOT declare a `main` function.

#### Scenario: Delegate options are replayed

- **WHEN** the generator runs in delegate mode with a custom package base, a delegate import, package and function, and `-strict=false`
- **THEN** the generated `generate.go` directive contains each of those flags

#### Scenario: Default options add no flag

- **WHEN** the generator runs with default options
- **THEN** the generated `generate.go` directive contains only the spec, output, and module flags

#### Scenario: Spec path is relative to the output directory

- **WHEN** the generator runs with a relative spec path and an output directory other than the current directory
- **THEN** the generated directive names the spec path relative to the output directory

#### Scenario: Generate file has no main function

- **WHEN** `generate.go` is generated
- **THEN** it declares no `main` function
- **AND** `go vet` reports no error for the package that holds it

### Requirement: Delegate mode requires operation identifiers

In delegate handler mode the generator SHALL fail when any selected operation has an empty `operationId`, regardless of the strict setting or `-validate-only`, before writing files.

#### Scenario: Empty operationId fails in delegate mode

- **WHEN** delegate handler mode is enabled and a selected operation has no `operationId`
- **THEN** generation fails before writing files
- **AND** the error names the operation missing an `operationId`

#### Scenario: Validate-only rejects missing operationId in delegate mode

- **WHEN** the CLI runs with `-validate-only -handler-mode=delegate -strict=false` with valid delegate options on a spec containing an operation without `operationId`
- **THEN** validation fails with exit code `1`
- **AND** the diagnostic names the operation missing an `operationId`

### Requirement: Delegate handlers are fully generated files

In delegate handler mode, handler files SHALL be generated cover-mode files with the DO-NOT-EDIT marker. Regeneration SHALL replace handler files from the OpenAPI document instead of merge-appending functions, and SHALL prune stale handler files carrying `DoNotEditMarker` whose tag is no longer present in the spec.

#### Scenario: Delegate handler regeneration replaces stale content

- **WHEN** a delegate-mode handler file already exists with stale generated content
- **AND** the generator runs again with delegate handler mode enabled
- **THEN** the handler file is replaced with fresh generated content
- **AND** no merge-mode stub is appended

#### Scenario: Switching a stub service to delegate mode replaces handlers

- **WHEN** handler files previously generated in stub mode exist and carry the generated marker
- **AND** the generator runs again with delegate handler mode enabled
- **THEN** the handler files are replaced with delegate content
- **AND** no force override is required

#### Scenario: Switching delegate handlers back to stub warns

- **WHEN** handler files previously generated in delegate mode exist
- **AND** the generator runs again in stub mode
- **THEN** the generator emits a diagnostic that an existing handler body was generated in delegate mode and was not replaced

#### Scenario: Removed tag prunes orphaned delegate handler file

- **WHEN** a tag previously generated into `biz/handler/legacy.go` with `DoNotEditMarker` is removed from the OpenAPI spec
- **AND** the generator runs again in delegate mode
- **THEN** `biz/handler/legacy.go` is removed so the service does not fail to compile on deleted `opid` constants

### Requirement: Stub mode remains backward compatible

The existing stub handler mode SHALL remain the default. When delegate handler mode is not enabled, handler files SHALL keep their existing merge-mode behavior and default `501 Not Implemented` bodies.

#### Scenario: Default generation is unchanged

- **WHEN** the generator runs without delegate handler mode
- **THEN** generated handler files use merge mode
- **AND** missing handlers are generated with the existing `501 Not Implemented` stub behavior
