# cli-contract Specification

## Purpose

Defines the command-line contract for hz-openapi-gen, including flag validation, help and positional-argument handling, exit codes, and portable go:generate directive formatting.

## Requirements

### Requirement: Unexpected positional arguments are rejected

The CLI SHALL reject any unexpected positional arguments after flag parsing and exit with usage error code `2` without reading the spec or writing files.

#### Scenario: Trailing positional argument fails with usage error

- **WHEN** the CLI is invoked with `-spec=api.yaml -module=example.com/svc validate-only`
- **THEN** the CLI prints a usage error naming the unexpected arguments to stderr
- **AND** exits with code `2` without writing any files

### Requirement: Help flags exit cleanly

The CLI SHALL write usage help and exit with code `0` when invoked with `-h`, `-help`, or `--help`.

#### Scenario: Help flag prints usage and exits zero

- **WHEN** the CLI is invoked with `--help`
- **THEN** the CLI writes usage information
- **AND** exits with code `0`

### Requirement: Package base and module paths are validated before generation

The generator and CLI SHALL validate `-package-base` and `-module` before rendering or writing files. `-package-base` SHALL be a clean relative path whose segments are valid Go package path segments with no traversal segments (`..`), absolute prefix, or whitespace. Generation requires `-module`. Validation alone MAY omit it. A supplied module SHALL be a non-empty Go module path containing no whitespace, quotes, or control characters.

#### Scenario: Validate without a target module

- **WHEN** a valid spec passes through `-validate-only` without a module
- **THEN** the CLI exits 0 without creating the output directory
- **AND** supplying an invalid module instead exits 2 before loading the spec

#### Scenario: Traversal package base fails with usage error

- **WHEN** the CLI is invoked with `-spec=api.yaml -module=example.com/svc -package-base=../../etc`
- **THEN** execution fails before reading or writing target files
- **AND** the CLI exits with code `2`

#### Scenario: Whitespace in module path fails with usage error

- **WHEN** the CLI is invoked with `-spec=api.yaml -module="example.com/bad module"`
- **THEN** execution fails before rendering or writing files
- **AND** the CLI exits with code `2`

### Requirement: Generate directive is portable across platforms and paths with spaces

The generated `generate.go` directive SHALL normalize relative spec paths with forward slashes, quote flag arguments containing whitespace, and escape every `$` as `${DOLLAR}` so `go generate` reproduces the invocation reliably across platforms and does not expand `$NAME` sequences in any argument.

#### Scenario: Spec path with spaces is quoted in generate.go

- **WHEN** the generator runs with a spec path containing spaces such as `api specs/openapi.yaml`
- **THEN** the `//go:generate` directive quotes the spec argument so `go generate` parses it as a single flag

#### Scenario: Replay preserves the complete argument

- **WHEN** the generated directive runs from another directory with spaces in the relative spec path
- **THEN** the generator receives one complete `-spec=...` argument resolving to the original file
- **AND** the module, custom base, delegate flags and strict setting survive replay

#### Scenario: Spec path containing `$` replays unchanged

- **WHEN** the generator runs with a spec path that contains `$` and `go generate` runs the directive
- **THEN** the generator receives the `-spec=...` argument with the original path
