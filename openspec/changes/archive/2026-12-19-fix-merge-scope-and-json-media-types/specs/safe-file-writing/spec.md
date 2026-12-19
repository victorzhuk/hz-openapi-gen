# safe-file-writing Specification Delta

## ADDED Requirements

### Requirement: Stub handler merge is package-scoped

Before merging stub handlers into a target file, the writer SHALL inspect every regular `.go` file of the target's directory except `_test.go` files and the target itself. A planned function that a sibling file declares at package level SHALL be dropped from the plan with a warning that names the sibling file. The check SHALL apply with and without `-force`, in dry runs, and for a missing target.

#### Scenario: Function declared in a sibling file is skipped with a warning

- **WHEN** a sibling file of the target directory declares a package-level function that the merge plan contains
- **THEN** the function is not appended to the target file
- **AND** the run emits one warning naming the function and the sibling file

#### Scenario: New tag file receives only the remaining functions

- **WHEN** the target file is missing and one planned function is declared in a sibling
- **THEN** the writer creates the target with the generated marker, the package clause, and the remaining functions
- **AND** reports the target as added

#### Scenario: All functions declared elsewhere writes no file

- **WHEN** the target file is missing and every planned function is declared in sibling files
- **THEN** the writer writes nothing and reports no addition for that path
- **AND** emits one warning per function

#### Scenario: Unparseable sibling warns and does not abort

- **WHEN** a sibling file of the target directory has a Go syntax error
- **THEN** the run emits a warning naming that file and merges the plan without reading that file
