# openapi-extraction-and-codegen Specification Delta

## ADDED Requirements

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
