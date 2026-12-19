package openapi

import "strings"

// SpecModel is the fully resolved, generator-ready view of an OpenAPI document.
// Every Go type, name, and Hertz path is computed during extraction, so the
// generator package renders templates without touching libopenapi.
type SpecModel struct {
	Operations []OpDef
	Models     []ModelDef
}

// OpDef is one HTTP operation mapped onto a Hertz route + handler.
type OpDef struct {
	OperationID  string
	FuncName     string
	Method       string
	OpenAPIPath  string
	HertzPath    string
	Summary      string
	HandlerFile  string
	RequestModel string
	Parameters   []ParamDef
}

// ParamDef is a path/query/header/cookie parameter.
type ParamDef struct {
	Name       string
	GoName     string
	In         string
	Required   bool
	SchemaType string
	GoType     string
	BindTag    string
}

// ModelDef is a Go type generated from a schema: a struct, or a defined type
// with UnderlyingType when the schema is not an object with properties.
type ModelDef struct {
	Name           string
	Fields         []FieldDef
	UnderlyingType string
	Description    string
}

// FieldDef is one struct field.
type FieldDef struct {
	Name        string
	JSONName    string
	GoType      string
	Required    bool
	Description string
}

// UsesTime reports whether any field or underlying type renders a time.Time, so
// the model file can import "time" only when needed. The schema mapping
// composes container types by string concatenation, so the check matches any
// shape that embeds the type.
func (m ModelDef) UsesTime() bool {
	if strings.Contains(m.UnderlyingType, "time.Time") {
		return true
	}
	for _, f := range m.Fields {
		if strings.Contains(f.GoType, "time.Time") {
			return true
		}
	}
	return false
}
