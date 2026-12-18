# Spec Delta

## MODIFIED Requirements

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
