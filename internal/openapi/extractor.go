package openapi

import (
	"mime"
	"regexp"
	"strings"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"

	"github.com/victorzhuk/hz-openapi-gen/internal/diag"
)

// ExtractOptions controls how strictly the spec is interpreted.
type ExtractOptions struct {
	Strict bool
}

const jsonMedia = "application/json"

// Extract walks a resolved OpenAPI 3.x model in source order and returns a
// generator-ready SpecModel, recording any problems in d.
func Extract(doc *v3.Document, opts ExtractOptions, d *diag.Set) SpecModel {
	known := knownSchemas(doc)
	return SpecModel{
		Operations: extractOperations(doc, opts, d, known),
		Models:     extractModels(doc, d, known),
	}
}

func knownSchemas(doc *v3.Document) map[string]bool {
	known := map[string]bool{}
	if doc.Components == nil || doc.Components.Schemas == nil {
		return known
	}
	for name := range doc.Components.Schemas.FromOldest() {
		known[name] = true
	}
	return known
}

func extractOperations(doc *v3.Document, opts ExtractOptions, d *diag.Set, known map[string]bool) []OpDef {
	var ops []OpDef
	if doc.Paths == nil || doc.Paths.PathItems == nil {
		return ops
	}
	seenFunc := map[string]string{}
	seenRoute := map[string]string{}
	for path, item := range doc.Paths.PathItems.FromOldest() {
		for methodLabel, op := range item.GetOperations().FromOldest() {
			method := strings.ToUpper(methodLabel)
			loc := method + " " + path

			funcName, ok := handlerFuncName(op, method, path, opts, d, loc)
			if !ok {
				continue
			}
			if prev, dup := seenFunc[funcName]; dup {
				d.Errorf("DUPLICATE_HANDLER_NAME", loc, "handler %q already generated for %s; give this operation a unique operationId", funcName, prev)
				continue
			}
			seenFunc[funcName] = loc

			checkRoute(method, path, loc, d, seenRoute)

			tag := "default"
			if len(op.Tags) > 0 && strings.TrimSpace(op.Tags[0]) != "" {
				tag = strings.TrimSpace(op.Tags[0])
			}

			ops = append(ops, OpDef{
				OperationID:  op.OperationId,
				FuncName:     funcName,
				Method:       method,
				OpenAPIPath:  path,
				HertzPath:    hertzPath(path),
				Summary:      op.Summary,
				HandlerFile:  FileStem(tag) + ".go",
				RequestModel: requestModel(op, loc, d, known),
				Parameters:   mergeParams(item, op, loc, d, known),
			})
		}
	}
	return ops
}

func handlerFuncName(op *v3.Operation, method, path string, opts ExtractOptions, d *diag.Set, loc string) (string, bool) {
	if op.OperationId != "" {
		return Exported(op.OperationId), true
	}
	if opts.Strict {
		d.Errorf("OPENAPI_OPERATION_ID_MISSING", loc, "operation has no operationId; add one or run with -strict=false to synthesize a name")
		return "", false
	}
	name := Exported(strings.ToLower(method) + "_" + path)
	d.Warnf("OPENAPI_OPERATION_ID_SYNTHESIZED", loc, "no operationId; synthesized handler name %q", name)
	return name, true
}

var (
	pathParamRe = regexp.MustCompile(`\{([^/}]+)\}`)
	// A complete segment "{name}" is the only template Hertz can express.
	fullPathParamRe = regexp.MustCompile(`^\{[^/}]+\}$`)
	hertzParamRe    = regexp.MustCompile(`:[^/]+`)
)

// hertzPath rewrites OpenAPI path templates to Hertz syntax: {id} -> :id.
func hertzPath(p string) string {
	return pathParamRe.ReplaceAllString(p, ":$1")
}

// checkRoute rejects two operations that register the same Hertz route. Hertz
// matches a ":param" segment by position, so "/users/{id}" and "/users/{userId}"
// are one route and the second registration panics at runtime.
func checkRoute(method, path, loc string, d *diag.Set, seen map[string]string) {
	unsupported := false
	for seg := range strings.SplitSeq(path, "/") {
		if strings.Contains(seg, ":") || (strings.ContainsAny(seg, "{}") && !fullPathParamRe.MatchString(seg)) {
			unsupported = true
		}
	}
	if unsupported {
		d.Warnf(codeHertzPath, loc, "path has a partial-segment parameter or a literal colon; Hertz cannot route it as written")
	}

	key := method + " " + hertzParamRe.ReplaceAllString(hertzPath(path), ":")
	if prev, dup := seen[key]; dup {
		d.Errorf(codeDuplicateRoute, loc, "routes %s and %s are the same Hertz route; use one path parameter name", prev, loc)
		return
	}
	seen[key] = loc
}

// mergeParams layers operation parameters over the parameters declared on their
// PathItem. An operation parameter replaces an inherited one with the same
// name and location; new pairs follow in declaration order. The PathItem is
// never mutated, so sibling operations keep their own view.
func mergeParams(item *v3.PathItem, op *v3.Operation, loc string, d *diag.Set, known map[string]bool) []ParamDef {
	if item == nil || len(item.Parameters) == 0 {
		return extractParams(op.Parameters, loc, d, known)
	}
	merged := make([]*v3.Parameter, 0, len(item.Parameters)+len(op.Parameters))
	for _, p := range item.Parameters {
		if p != nil {
			merged = append(merged, p)
		}
	}
	inheritedCount := len(merged)
	for _, p := range op.Parameters {
		if p == nil {
			continue
		}
		replaced := false
		for i, inherited := range merged[:inheritedCount] {
			if inherited.Name == p.Name && inherited.In == p.In {
				merged[i] = p
				replaced = true
				break
			}
		}
		if !replaced {
			merged = append(merged, p)
		}
	}
	return extractParams(merged, loc, d, known)
}

func extractParams(params []*v3.Parameter, loc string, d *diag.Set, known map[string]bool) []ParamDef {
	var out []ParamDef
	for _, p := range params {
		if p == nil {
			continue
		}
		goType := "string"
		schemaType := ""
		if p.Schema != nil {
			goType = goTypeForProxy(p.Schema, loc, d, known)
			if !p.Schema.IsReference() {
				if s := p.Schema.Schema(); s != nil {
					schemaType = firstType(s.Type)
				}
			}
		}
		out = append(out, ParamDef{
			Name:       p.Name,
			GoName:     Exported(p.Name),
			In:         p.In,
			Required:   p.Required != nil && *p.Required,
			SchemaType: schemaType,
			GoType:     goType,
			BindTag:    bindTag(p),
		})
	}
	return out
}

func bindTag(p *v3.Parameter) string {
	switch p.In {
	case "path":
		return `path:"` + p.Name + `"`
	case "query":
		return `query:"` + p.Name + `"`
	case "header":
		return `header:"` + p.Name + `"`
	case "cookie":
		return `cookie:"` + p.Name + `"`
	default:
		return ""
	}
}

// jsonMediaType returns the exact JSON media type entry, or the first
// application/*+json entry when the exact type is absent. Keys match after
// normalization, so parameters and case do not matter.
func jsonMediaType(content *orderedmap.Map[string, *v3.MediaType]) *v3.MediaType {
	var plusJSON *v3.MediaType
	for key, mt := range content.FromOldest() {
		typ, _, err := mime.ParseMediaType(key)
		if err != nil {
			continue
		}
		if typ == jsonMedia {
			return mt
		}
		if plusJSON == nil && strings.HasPrefix(typ, "application/") && strings.HasSuffix(typ, "+json") {
			plusJSON = mt
		}
	}
	return plusJSON
}

// requestModel returns the Go model name bound from a JSON request body, or ""
// when there is no JSON body. Inline (non-$ref) bodies are not modeled here.
func requestModel(op *v3.Operation, loc string, d *diag.Set, known map[string]bool) string {
	if op.RequestBody == nil || op.RequestBody.Content == nil {
		return ""
	}
	mt := jsonMediaType(op.RequestBody.Content)
	if mt == nil {
		if hasEntries(op.RequestBody.Content) {
			d.Warnf(codeRequestBodyMediaType, loc, "request body has no application/json media type; handler will not bind a typed request")
		}
		return ""
	}
	if mt.Schema == nil {
		return ""
	}
	if mt.Schema.IsReference() {
		ref := mt.Schema.GetReference()
		name, ok := schemaRefName(ref, known)
		if !ok {
			d.Warnf(codeRequestBodyRef, loc, "request body $ref %q is not a component schema; handler will not bind a typed request", ref)
			return ""
		}
		return Exported(name)
	}
	d.Warnf(codeRequestBodyInline, loc, "inline request body schema is not supported; handler will not bind a typed request")
	return ""
}

func extractModels(doc *v3.Document, d *diag.Set, known map[string]bool) []ModelDef {
	var out []ModelDef
	if doc.Components == nil || doc.Components.Schemas == nil {
		return out
	}
	seen := map[string]string{}
	seenStem := map[string]string{}
	for name, sp := range doc.Components.Schemas.FromOldest() {
		goName := Exported(name)
		if prev, dup := seen[goName]; dup {
			d.Errorf("DUPLICATE_MODEL_NAME", name, "model %q collides with schema %q after sanitization", goName, prev)
			continue
		}
		seen[goName] = name
		stem := FileStem(goName)
		if prev, dup := seenStem[stem]; dup {
			d.Errorf(codeDuplicateModel, name, "model %q collides with %q on file stem %q", name, prev, stem)
			continue
		}
		seenStem[stem] = name

		md := ModelDef{Name: goName}
		sch := sp.Schema()
		if sch == nil {
			d.Warnf(codeSchemaBuild, name, "could not resolve schema (%v); generating empty struct", sp.GetBuildError())
			out = append(out, md)
			continue
		}
		md.Description = sch.Description
		md.UnderlyingType = componentUnderlyingType(sch, name, d, known)
		if md.UnderlyingType == "" {
			md.Fields = extractFields(sch, name, d, known)
		}
		out = append(out, md)
	}
	return out
}

// componentUnderlyingType returns the Go type a component schema defines, or
// "" when the schema is an object that becomes a struct.
func componentUnderlyingType(sch *base.Schema, name string, d *diag.Set, known map[string]bool) string {
	switch {
	case len(sch.OneOf) > 0 || len(sch.AnyOf) > 0:
		d.Warnf(codeOneOfUnsupported, name, "oneOf/anyOf component schema is not supported; generating type %s any", Exported(name))
		return "any"
	case len(sch.AllOf) > 0:
		d.Warnf(codeAllOfUnsupported, name, "allOf component schema is not supported; generating type %s any", Exported(name))
		return "any"
	}
	t := firstType(sch.Type)
	switch t {
	case "string", "integer", "number", "boolean", "array":
		return goTypeForSchema(sch, name, d, known)
	case "object", "":
		if hasEntries(sch.Properties) || sch.AdditionalProperties == nil {
			return ""
		}
		if sch.AdditionalProperties.IsB() {
			// additionalProperties: false closes the object, so it stays a struct.
			if sch.AdditionalProperties.B {
				return "map[string]any"
			}
			return ""
		}
		return goTypeForSchema(sch, name, d, known)
	}
	return ""
}

func extractFields(sch *base.Schema, modelName string, d *diag.Set, known map[string]bool) []FieldDef {
	var fields []FieldDef
	if sch.Properties == nil {
		return fields
	}
	required := map[string]bool{}
	for _, r := range sch.Required {
		required[r] = true
	}
	seen := map[string]string{}
	for propName, propSchema := range sch.Properties.FromOldest() {
		loc := modelName + "." + propName
		goName := Exported(propName)
		if prev, dup := seen[goName]; dup {
			d.Errorf(codeDuplicateField, loc, "field %q collides with %q after sanitization", propName, prev)
			continue
		}
		seen[goName] = propName
		f := FieldDef{
			Name:     goName,
			JSONName: propName,
			GoType:   goTypeForProxy(propSchema, loc, d, known),
			Required: required[propName],
		}
		if propSchema != nil && !propSchema.IsReference() {
			if ps := propSchema.Schema(); ps != nil {
				f.Description = ps.Description
			}
		}
		fields = append(fields, f)
	}
	return fields
}
