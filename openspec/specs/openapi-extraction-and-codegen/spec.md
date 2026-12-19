# openapi-extraction-and-codegen Specification

## Purpose

Defines OpenAPI 3.x extraction and Go code-generation invariants for supported inputs, invalid or unsupported constructs emit deterministic diagnostics, and generated code follows modern Go conventions.

## Requirements

### Requirement: Handler and model file stems are always valid Go filenames

The extractor SHALL trim whitespace from operation tags before falling back to `"default"`, and `FileStem` SHALL return a non-empty Go-safe file stem (falling back to `"generated"` when no alphanumeric characters remain) so hidden `.go` files are never generated.

#### Scenario: Non-alphanumeric tag falls back to a valid Go filename

- **WHEN** an operation carries tag `"---"` or `"   "`
- **THEN** the extracted `HandlerFile` is a valid non-hidden `.go` filename such as `generated.go` or `default.go`
- **AND** never `.go`

### Requirement: Non-object component schemas generate matching Go types or diagnostics

For component schemas under `components.schemas`, the extractor and generator SHALL emit Go defined types for primitive, array, and map-only schemas instead of empty structs, and SHALL emit `type <Name> any` with a warning diagnostic for `oneOf`, `anyOf`, or `allOf` component schemas.

#### Scenario: Primitive enum schema emits a defined Go type

- **WHEN** `components.schemas` declares `Status: { type: string, enum: [active, inactive] }`
- **THEN** the generated `biz/model/status.go` declares `type Status string`
- **AND** does not emit an empty `type Status struct{}`

#### Scenario: Array component schema emits a defined container type

- **WHEN** `components.schemas` declares `PetList: { type: array, items: { $ref: '#/components/schemas/Pet' } }`
- **THEN** the generated `biz/model/pet_list.go` declares `type PetList []Pet`

#### Scenario: Map values retain the schema type

- **WHEN** a property-free object specifies date-time strings as `additionalProperties`
- **THEN** its defined type uses `map[string]time.Time` and imports `time`
- **AND** boolean true yields `map[string]any` while false leaves the closed object a struct

#### Scenario: Union or composition component schema warns and uses any

- **WHEN** `components.schemas` declares a schema with `oneOf`, `anyOf`, or `allOf`
- **THEN** extraction records `SCHEMA_ONE_OF_UNSUPPORTED` or `SCHEMA_ALLOF_UNSUPPORTED`
- **AND** the generated model declares `type <Name> any`

### Requirement: Schema references are validated against local component schemas

The extractor SHALL emit a typed model reference for `$ref` only when the reference targets an existing top-level schema under `#/components/schemas/<name>`. Unsupported or unresolved references that reach extraction SHALL record a warning diagnostic and fall back safely without emitting broken Go references.

#### Scenario: Deep property pointer in field falls back to any with warning

- **WHEN** a schema property uses `$ref: '#/components/schemas/User/properties/id'`
- **THEN** extraction records `SCHEMA_REF_UNSUPPORTED`
- **AND** the field type falls back to `any` instead of referencing a nonexistent `ID` type

#### Scenario: Loader rejects a missing target

- **WHEN** the document loader rejects an unresolved reference
- **THEN** the CLI reports the load failure, exits 1 and writes nothing

#### Scenario: Unresolved request body ref stays untyped with warning

- **WHEN** a loaded operation's JSON request body schema uses a `$ref` that does not resolve to a generated component schema
- **THEN** extraction records `REQUEST_BODY_REF_UNSUPPORTED`
- **AND** the generated handler omits typed model binding instead of referencing a nonexistent model

### Requirement: Path-item parameters are inherited by child operations

The extractor SHALL inherit parameters declared on an OpenAPI PathItem into each operation under that path, with operation-level parameters overriding inherited parameters that share the same `(name, in)` pair.

#### Scenario: Path-level parameter is inherited and overridable

- **WHEN** a PathItem declares path parameter `id` and its `GET` operation declares no parameters while its `DELETE` operation overrides `id`
- **THEN** the `GET` operation inherits `id` from the PathItem
- **AND** the `DELETE` operation uses its own overriding `id` definition

#### Scenario: Matching names in different locations remain distinct

- **WHEN** an operation adds a query parameter named `id` to an inherited path parameter named `id`
- **THEN** both survive exactly once and sibling operations remain unchanged

### Requirement: Hertz route collisions and unsupported path templates are diagnosed

The extractor SHALL report a blocking `DUPLICATE_ROUTE` error when two operations share the same HTTP method and normalized Hertz route pattern, and SHALL report a `HERTZ_PATH_UNSUPPORTED` warning for partial-segment template parameters or literal colons in path segments.

#### Scenario: Conflicting path parameter names on same route fail extraction

- **WHEN** a spec declares `GET /users/{id}` and `GET /users/{userId}`
- **THEN** extraction records a blocking `DUPLICATE_ROUTE` error
- **AND** validation and generation exit 1 without writes even with `-strict=false`

#### Scenario: Different methods remain independent

- **WHEN** GET and DELETE share a normalized route with distinct operation identifiers
- **THEN** both routes register without a duplicate diagnostic

#### Scenario: Partial-segment parameter emits warning

- **WHEN** a spec declares `GET /files/{name}.{ext}`
- **THEN** extraction records a `HERTZ_PATH_UNSUPPORTED` warning

### Requirement: Zero-operation specs generate compilable packages

When an OpenAPI document declares zero operations, the generator SHALL emit a valid `biz/router/register.go` without importing the nonexistent `handler` package so `go build ./...` succeeds.

#### Scenario: Schema-only spec compiles cleanly

- **WHEN** the generator runs on a spec with `paths: {}` and one component schema
- **THEN** `biz/router/register.go` does not import `<module>/<base>/handler`
- **AND** all generated files format and compile cleanly

### Requirement: Generated models use idiomatic any, safe struct tags, and field doc comments

Generated Go models SHALL use `any` instead of `interface{}` for dynamic types, escape JSON property names containing backticks without breaking Go syntax, and emit folded doc comments for fields carrying a description.

#### Scenario: Dynamic schema field uses any

- **WHEN** a schema contains an untyped property or `oneOf` field
- **THEN** the generated model field uses `any` (or `map[string]any` for inline objects) instead of `interface{}`

#### Scenario: Backtick in JSON property name produces valid Go syntax

- **WHEN** a schema property is named ``a`b``
- **THEN** the generated struct tag uses an interpreted Go string literal rather than broken backticks
- **AND** `go/format.Source` succeeds

#### Scenario: Multiline descriptions remain comments

- **WHEN** a field description contains newlines and directive-like text
- **THEN** the generator emits one folded field comment without introducing another source line

### Requirement: Request body JSON media types are matched by normalized type

The extractor SHALL select the request body media type by its normalized type, as `mime.ParseMediaType` reports it: lowercased and without parameters. An entry whose type equals `application/json` SHALL win over any `application/*+json` entry. A request body with content entries and no JSON media type SHALL record a `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED` warning and bind no typed request.

#### Scenario: Parameters and letter case do not hide a JSON body

- **WHEN** a request body declares `application/json; charset=utf-8` or `APPLICATION/JSON` with a component schema reference
- **THEN** the operation binds the typed request model
- **AND** records no `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED` warning

#### Scenario: A structured syntax suffix is JSON

- **WHEN** a request body declares only `application/vnd.acme+json` with a component schema reference
- **THEN** the operation binds the typed request model

#### Scenario: The exact JSON type is preferred

- **WHEN** a request body lists `application/vnd.acme+json` before `application/json` and the two entries reference different schemas
- **THEN** the operation binds the model of the `application/json` entry

#### Scenario: A non-JSON body warns

- **WHEN** a request body declares only a non-JSON media type or a media type string that does not parse
- **THEN** the operation binds no typed request
- **AND** the extractor records one `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED` warning at the operation location
