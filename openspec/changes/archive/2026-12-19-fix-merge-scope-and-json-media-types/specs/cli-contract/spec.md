# cli-contract Specification Delta

## MODIFIED Requirements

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
