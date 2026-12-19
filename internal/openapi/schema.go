package openapi

import (
	"strings"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	"github.com/pb33f/libopenapi/orderedmap"

	"github.com/victorzhuk/hz-openapi-gen/internal/diag"
)

const (
	codeOneOfUnsupported     = "SCHEMA_ONE_OF_UNSUPPORTED"
	codeAllOfUnsupported     = "SCHEMA_ALLOF_UNSUPPORTED"
	codeInlineObject         = "SCHEMA_INLINE_OBJECT_UNSUPPORTED"
	codeSchemaBuild          = "SCHEMA_BUILD_ERROR"
	codeSchemaRef            = "SCHEMA_REF_UNSUPPORTED"
	codeDuplicateField       = "DUPLICATE_FIELD_NAME"
	codeDuplicateModel       = "DUPLICATE_MODEL_FILE"
	codeRequestBodyRef       = "REQUEST_BODY_REF_UNSUPPORTED"
	codeRequestBodyInline    = "REQUEST_BODY_INLINE_UNSUPPORTED"
	codeRequestBodyMediaType = "REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED"
	codeHertzPath            = "HERTZ_PATH_UNSUPPORTED"
	codeDuplicateRoute       = "DUPLICATE_ROUTE"
)

const componentSchemasRef = "#/components/schemas/"

// schemaRefName resolves a $ref to a component schema name. Only an exact
// top-level reference to a known schema matches; the loader may resolve deeper
// or foreign pointers, but no generated type corresponds to them.
func schemaRefName(ref string, known map[string]bool) (string, bool) {
	name, ok := strings.CutPrefix(ref, componentSchemasRef)
	if !ok || name == "" || strings.Contains(name, "/") || !known[name] {
		return "", false
	}
	return name, true
}

// goTypeForProxy maps a schema reference into a Go type. A $ref becomes the
// referenced model's name; everything else resolves through goTypeForSchema.
func goTypeForProxy(sp *base.SchemaProxy, loc string, d *diag.Set, known map[string]bool) string {
	if sp == nil {
		return "any"
	}
	if sp.IsReference() {
		ref := sp.GetReference()
		name, ok := schemaRefName(ref, known)
		if !ok {
			d.Warnf(codeSchemaRef, loc, "$ref %q is not a component schema; using any", ref)
			return "any"
		}
		return Exported(name)
	}
	sch := sp.Schema()
	if sch == nil {
		d.Warnf(codeSchemaBuild, loc, "could not resolve schema (%v); using any", sp.GetBuildError())
		return "any"
	}
	return goTypeForSchema(sch, loc, d, known)
}

// goTypeForSchema applies the spec's OpenAPI-schema -> Go-type mapping table.
func goTypeForSchema(sch *base.Schema, loc string, d *diag.Set, known map[string]bool) string {
	switch {
	case len(sch.OneOf) > 0 || len(sch.AnyOf) > 0:
		d.Warnf(codeOneOfUnsupported, loc, "oneOf/anyOf is not supported in this prototype; using any")
		return "any"
	case len(sch.AllOf) > 0:
		d.Warnf(codeAllOfUnsupported, loc, "inline allOf is not supported as a field type; using any")
		return "any"
	}

	switch firstType(sch.Type) {
	case "string":
		switch sch.Format {
		case "date-time":
			return "time.Time"
		case "byte":
			return "[]byte"
		default:
			return "string"
		}
	case "integer":
		switch sch.Format {
		case "int32":
			return "int32"
		case "int64":
			return "int64"
		default:
			return "int"
		}
	case "number":
		if sch.Format == "float" {
			return "float32"
		}
		return "float64"
	case "boolean":
		return "bool"
	case "array":
		elem := "any"
		if sch.Items != nil && sch.Items.IsA() {
			elem = goTypeForProxy(sch.Items.A, loc, d, known)
		}
		return "[]" + elem
	case "object", "":
		if sch.AdditionalProperties != nil && sch.AdditionalProperties.IsA() {
			return "map[string]" + goTypeForProxy(sch.AdditionalProperties.A, loc, d, known)
		}
		if hasEntries(sch.Properties) {
			d.Warnf(codeInlineObject, loc, "inline object schema is not supported; using map[string]any")
			return "map[string]any"
		}
		return "any"
	default:
		return "any"
	}
}

// firstType returns the first non-null entry of an OpenAPI 3.1 type list.
func firstType(types []string) string {
	for _, t := range types {
		if t != "null" {
			return t
		}
	}
	return ""
}

func hasEntries[K comparable, V any](m *orderedmap.Map[K, V]) bool {
	if m == nil {
		return false
	}
	for range m.FromOldest() {
		return true
	}
	return false
}
