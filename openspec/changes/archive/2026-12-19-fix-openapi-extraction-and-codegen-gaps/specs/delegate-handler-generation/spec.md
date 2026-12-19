# Spec Delta

## MODIFIED Requirements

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
