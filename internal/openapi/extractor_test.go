package openapi

import (
	"os"
	"testing"

	"github.com/pb33f/libopenapi/datamodel/high/base"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/victorzhuk/hz-openapi-gen/internal/diag"
)

func TestHertzPath(t *testing.T) {
	assert.Equal(t, "/health", hertzPath("/health"))
	assert.Equal(t, "/users/:id", hertzPath("/users/{id}"))
	assert.Equal(t, "/orgs/:orgId/users/:userId", hertzPath("/orgs/{orgId}/users/{userId}"))
}

func extract(t *testing.T, spec string, strict bool) (SpecModel, *diag.Set) {
	t.Helper()
	doc, err := Load([]byte(spec))
	require.NoError(t, err)
	var d diag.Set
	return Extract(doc, ExtractOptions{Strict: strict}, &d), &d
}

func TestExtractMinimalFixture(t *testing.T) {
	data, err := os.ReadFile("../../testdata/minimal.yaml")
	require.NoError(t, err)
	spec, d := extract(t, string(data), true)
	require.False(t, d.HasErrors())

	require.Len(t, spec.Operations, 4)
	byFunc := map[string]OpDef{}
	for _, op := range spec.Operations {
		byFunc[op.FuncName] = op
	}

	cu, ok := byFunc["CreateUser"]
	require.True(t, ok)
	assert.Equal(t, "POST", cu.Method)
	assert.Equal(t, "/users", cu.HertzPath)
	assert.Equal(t, "CreateUserRequest", cu.RequestModel)
	assert.Equal(t, "users.go", cu.HandlerFile)

	gid, ok := byFunc["GetUserByID"]
	require.True(t, ok)
	assert.Equal(t, "/users/:id", gid.HertzPath)
	assert.Equal(t, "users.go", gid.HandlerFile)

	gh, ok := byFunc["GetHealth"]
	require.True(t, ok)
	assert.Equal(t, "health.go", gh.HandlerFile)

	require.Len(t, spec.Models, 4)
	var user ModelDef
	for _, m := range spec.Models {
		if m.Name == "User" {
			user = m
		}
	}
	require.Equal(t, "User", user.Name)
	fields := map[string]FieldDef{}
	for _, f := range user.Fields {
		fields[f.JSONName] = f
	}
	assert.Equal(t, "time.Time", fields["createdAt"].GoType)
	assert.True(t, fields["createdAt"].Required)
	assert.True(t, fields["id"].Required)
	assert.False(t, fields["name"].Required)
	assert.True(t, user.UsesTime())
}

func TestSchemaTypeMapping(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    M:
      type: object
      required: [s]
      properties:
        s: {type: string}
        dt: {type: string, format: date-time}
        by: {type: string, format: byte}
        i32: {type: integer, format: int32}
        i64: {type: integer, format: int64}
        i: {type: integer}
        f: {type: number, format: float}
        d: {type: number}
        bo: {type: boolean}
        arr: {type: array, items: {type: string}}
        mp: {type: object, additionalProperties: {type: integer}}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	require.Len(t, sm.Models, 1)

	got := map[string]string{}
	for _, f := range sm.Models[0].Fields {
		got[f.JSONName] = f.GoType
	}
	want := map[string]string{
		"s": "string", "dt": "time.Time", "by": "[]byte",
		"i32": "int32", "i64": "int64", "i": "int",
		"f": "float32", "d": "float64", "bo": "bool",
		"arr": "[]string", "mp": "map[string]int",
	}
	for k, v := range want {
		assert.Equal(t, v, got[k], "field %q", k)
	}
}

func TestUsesTimeContainerShapes(t *testing.T) {
	cases := map[string]struct {
		property string
		wantType string
	}{
		"map": {
			property: "mpdt: {type: object, additionalProperties: {type: string, format: date-time}}",
			wantType: "map[string]time.Time",
		},
		"nested array": {
			property: "grid: {type: array, items: {type: array, items: {type: string, format: date-time}}}",
			wantType: "[][]time.Time",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    M:
      type: object
      properties:
        ` + tc.property + `
`
			sm, d := extract(t, spec, true)
			require.False(t, d.HasErrors())
			require.Len(t, sm.Models, 1)

			m := sm.Models[0]
			require.Len(t, m.Fields, 1)
			assert.Equal(t, tc.wantType, m.Fields[0].GoType)
			assert.True(t, m.UsesTime(), "container time field must still require the time import")
		})
	}
}

func TestDuplicateModelFile(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    user_id_url:
      type: object
      properties:
        x: {type: string}
    userIdurl:
      type: object
      properties:
        y: {type: string}
`
	_, d := extract(t, spec, true)
	require.Len(t, d.Errors(), 1, "schemas mapping to the same model file must be rejected once")
	err := d.Errors()[0]
	assert.Equal(t, "DUPLICATE_MODEL_FILE", err.Code)
	assert.Equal(t, "userIdurl", err.Location)
	assert.Contains(t, err.Message, "user_id_url")
	assert.Contains(t, err.Message, "userIdurl")
	assert.Contains(t, err.Message, "user_idurl")
}

func TestDuplicateFieldName(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    M:
      type: object
      properties:
        id: {type: string}
        _id: {type: string}
`
	_, d := extract(t, spec, true)
	require.Len(t, d.Errors(), 1, "properties sanitizing to the same Go field name must be rejected once")
	assert.Equal(t, "DUPLICATE_FIELD_NAME", d.Errors()[0].Code)
	assert.Equal(t, "M._id", d.Errors()[0].Location)
}

func TestExtractPetstoreFixture(t *testing.T) {
	data, err := os.ReadFile("../../testdata/petstore.yaml")
	require.NoError(t, err)
	spec, d := extract(t, string(data), true)
	require.False(t, d.HasErrors())

	require.Len(t, spec.Operations, 4)
	files := map[string]bool{}
	for _, op := range spec.Operations {
		files[op.HandlerFile] = true
	}
	assert.True(t, files["pets.go"])
	assert.True(t, files["store.go"])

	models := map[string]ModelDef{}
	for _, m := range spec.Models {
		models[m.Name] = m
	}
	fieldType := func(model, json string) string {
		for _, f := range models[model].Fields {
			if f.JSONName == json {
				return f.GoType
			}
		}
		return ""
	}
	assert.Equal(t, "int64", fieldType("Pet", "id"))
	assert.Equal(t, "float64", fieldType("Pet", "price"))
	assert.Equal(t, "[]Pet", fieldType("PetList", "items"))
	assert.Equal(t, "map[string]int32", fieldType("Inventory", "counts"))
}

func TestStrictMissingOperationID(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /x:
    get:
      responses: {'200': {description: ok}}
`
	_, d := extract(t, spec, true)
	assert.True(t, d.HasErrors(), "strict mode must reject a missing operationId")

	sm, d2 := extract(t, spec, false)
	assert.False(t, d2.HasErrors())
	require.Len(t, sm.Operations, 1)
	assert.Equal(t, "GetX", sm.Operations[0].FuncName)
	assert.NotEmpty(t, d2.Warnings())
}

func TestDuplicateHandlerName(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /a:
    get: {operationId: doThing, responses: {'200': {description: ok}}}
  /b:
    get: {operationId: doThing, responses: {'200': {description: ok}}}
`
	_, d := extract(t, spec, true)
	assert.True(t, d.HasErrors(), "duplicate operationId must be rejected")
}

func extractCodes(d *diag.Set) map[string]int {
	codes := map[string]int{}
	for _, item := range d.Errors() {
		codes[item.Code]++
	}
	for _, item := range d.Warnings() {
		codes[item.Code]++
	}
	return codes
}

func TestHandlerFileFromTag(t *testing.T) {
	cases := map[string]string{
		"---":      "generated.go",
		"   ":      "default.go",
		" pets ":   "pets.go",
		"shop-ops": "shop_ops.go",
	}
	for tag, want := range cases {
		t.Run(tag, func(t *testing.T) {
			spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /x:
    get: {operationId: getX, tags: ['` + tag + `'], responses: {'200': {description: ok}}}
`
			sm, d := extract(t, spec, true)
			require.False(t, d.HasErrors())
			require.Len(t, sm.Operations, 1)
			assert.Equal(t, want, sm.Operations[0].HandlerFile)
		})
	}
}

func TestPathItemParametersInherited(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /users/{id}:
    parameters:
      - name: id
        in: path
        required: true
        schema: {type: string}
    get:
      operationId: getUser
      parameters:
        - name: limit
          in: query
          schema: {type: integer}
        - name: id
          in: query
          schema: {type: integer}
        - name: cursor
          in: query
          schema: {type: string}
      responses: {'200': {description: ok}}
    delete:
      operationId: deleteUser
      parameters:
        - name: id
          in: path
          required: true
          schema: {type: integer, format: int64}
      responses: {'200': {description: ok}}
    patch:
      operationId: putUser
      responses: {'200': {description: ok}}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	require.Len(t, sm.Operations, 3)

	params := func(funcName string) [][3]string {
		for _, op := range sm.Operations {
			if op.FuncName == funcName {
				out := make([][3]string, 0, len(op.Parameters))
				for _, p := range op.Parameters {
					out = append(out, [3]string{p.Name, p.In, p.GoType})
				}
				return out
			}
		}
		return nil
	}

	assert.Equal(t, [][3]string{{"id", "path", "string"}}, params("PutUser"), "operation without parameters inherits the PathItem parameter")
	assert.Equal(t, [][3]string{{"id", "path", "int64"}}, params("DeleteUser"), "operation parameter overrides the inherited pair")
	assert.Equal(t, [][3]string{{"id", "path", "string"}, {"limit", "query", "int"}, {"id", "query", "int"}, {"cursor", "query", "string"}},
		params("GetUser"), "the inherited parameter leads, new pairs keep declaration order")
}

func TestDuplicateRoute(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /users/{id}:
    get: {operationId: getUserA, responses: {'200': {description: ok}}}
  /users/{userId}:
    get: {operationId: getUserB, responses: {'200': {description: ok}}}
`
	_, strict := extract(t, spec, true)
	errs := strict.Errors()
	require.Len(t, errs, 1)
	assert.Equal(t, "DUPLICATE_ROUTE", errs[0].Code)
	assert.Equal(t, "GET /users/{userId}", errs[0].Location)

	_, relaxed := extract(t, spec, false)
	assert.Equal(t, 1, extractCodes(relaxed)["DUPLICATE_ROUTE"], "a relaxed run still blocks the collision")
}

func TestDistinctRoutesOnSameShape(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /users/{id}:
    get: {operationId: getUser, responses: {'200': {description: ok}}}
    delete: {operationId: deleteUser, responses: {'200': {description: ok}}}
  /users/{id}/items/{itemId}:
    get: {operationId: listItems, responses: {'200': {description: ok}}}
  /users/{id}/items/{other}:
    post: {operationId: addItem, responses: {'200': {description: ok}}}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	assert.NotContains(t, extractCodes(d), "DUPLICATE_ROUTE")
	assert.Len(t, sm.Operations, 4)
}

func TestUnsupportedHertzPath(t *testing.T) {
	cases := map[string]string{
		"partial segment": "/files/{name}.{ext}",
		"literal colon":   "/archive/{id}:meta",
		"adjacent params": "/a/{x}{y}",
	}
	for name, path := range cases {
		t.Run(name, func(t *testing.T) {
			spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  '` + path + `':
    get: {operationId: getX, responses: {'200': {description: ok}}}
`
			sm, d := extract(t, spec, true)
			require.False(t, d.HasErrors())
			assert.Equal(t, 1, extractCodes(d)["HERTZ_PATH_UNSUPPORTED"])
			require.Len(t, sm.Operations, 1, "the warning does not drop the operation")
		})
	}
	t.Run("plain template is clean", func(t *testing.T) {
		_, d := extract(t, `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /a/{x}/b/{y}:
    get: {operationId: getX, responses: {'200': {description: ok}}}
`, true)
		assert.Empty(t, d.Warnings())
	})
}

func TestComponentDefinedTypes(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    Pet:
      type: object
      properties:
        id: {type: integer}
    Status:
      type: string
      enum: [active, inactive]
    PetList:
      type: array
      items: {$ref: '#/components/schemas/Pet'}
    Counts:
      type: object
      additionalProperties: {type: integer, format: int32}
    Seen:
      additionalProperties: {type: string, format: date-time}
    Loose:
      type: object
      additionalProperties: true
    Closed:
      type: object
      additionalProperties: false
      properties:
        a: {type: string}
    Sealed: {type: object, additionalProperties: false}
    Score:
      type: number
      format: float
    Flag:
      type: boolean
    Empty: {}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	assert.Empty(t, d.Warnings())

	got := map[string]ModelDef{}
	for _, m := range sm.Models {
		got[m.Name] = m
	}
	want := map[string]string{
		"Status": "string", "PetList": "[]Pet", "Counts": "map[string]int32",
		"Seen": "map[string]time.Time", "Loose": "map[string]any", "Score": "float32", "Flag": "bool",
	}
	for name, underlying := range want {
		assert.Equal(t, underlying, got[name].UnderlyingType, "schema %s", name)
		assert.Empty(t, got[name].Fields, "schema %s must not carry struct fields", name)
	}
	for _, name := range []string{"Pet", "Closed", "Sealed", "Empty"} {
		assert.Empty(t, got[name].UnderlyingType, "schema %s stays a struct", name)
	}
	assert.Len(t, got["Closed"].Fields, 1)
	assert.Len(t, got["Pet"].Fields, 1)
	assert.Empty(t, got["Sealed"].Fields, "a closed object without properties is an empty struct")
	assert.True(t, got["Seen"].UsesTime(), "a defined map of date-time strings needs the time import")
	assert.False(t, got["Counts"].UsesTime())
}

func TestComponentUnionWarnsAndUsesAny(t *testing.T) {
	cases := map[string]struct {
		body string
		code string
	}{
		"oneOf": {"oneOf: [{type: string}, {type: integer}]", codeOneOfUnsupported},
		"anyOf": {"anyOf: [{type: string}, {type: integer}]", codeOneOfUnsupported},
		"allOf": {"allOf: [{type: object, properties: {a: {type: string}}}]", codeAllOfUnsupported},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    Choice:
      ` + tc.body + `
`
			sm, d := extract(t, spec, true)
			require.False(t, d.HasErrors())
			codes := extractCodes(d)
			assert.Equal(t, 1, codes[tc.code], "codes %v", codes)
			assert.Len(t, codes, 1, "one warning per component schema")
			require.Len(t, sm.Models, 1)
			assert.Equal(t, "any", sm.Models[0].UnderlyingType)
			assert.Empty(t, sm.Models[0].Fields)
		})
	}
}

func refProxy(ref string) *base.SchemaProxy {
	return base.CreateSchemaProxyRef(ref)
}

func refDocument() (*v3.Document, *v3.Operation, *base.Schema) {
	doc := &v3.Document{
		Components: &v3.Components{Schemas: orderedmap.New[string, *base.SchemaProxy]()},
	}
	user := &base.Schema{Type: []string{"object"}}
	user.Properties = orderedmap.New[string, *base.SchemaProxy]()
	doc.Components.Schemas.Set("User", base.CreateSchemaProxy(user))
	doc.Paths = &v3.Paths{PathItems: orderedmap.New[string, *v3.PathItem]()}
	op := &v3.Operation{OperationId: "createUser"}
	item := &v3.PathItem{Get: op}
	doc.Paths.PathItems.Set("/users", item)
	return doc, op, user
}

func refJSONBody(ref string) *v3.RequestBody {
	media := &v3.MediaType{Schema: refProxy(ref)}
	content := orderedmap.New[string, *v3.MediaType]()
	content.Set(jsonMedia, media)
	return &v3.RequestBody{Content: content}
}

// The loader rejects unresolved references before extraction, so these cases
// build the document model directly.
func TestUnsupportedRefReachingExtraction(t *testing.T) {
	cases := map[string]struct {
		ref  string
		code string
	}{
		"deep property pointer": {"#/components/schemas/User/properties/id", codeSchemaRef},
		"foreign component":     {"#/components/parameters/Other", codeSchemaRef},
		"missing schema":        {"#/components/schemas/Ghost", codeSchemaRef},
		"nested schema key":     {"#/components/schemas/nested/User", codeSchemaRef},
		"empty schema key":      {"#/components/schemas/", codeSchemaRef},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, op, user := refDocument()
			user.Properties.Set("r", refProxy(tc.ref))
			op.RequestBody = refJSONBody(tc.ref)

			var d diag.Set
			sm := Extract(doc, ExtractOptions{Strict: true}, &d)
			require.False(t, d.HasErrors())
			codes := extractCodes(&d)
			assert.Equal(t, 1, codes[codeSchemaRef], "codes %v", codes)
			assert.Equal(t, 1, codes[codeRequestBodyRef], "codes %v", codes)
			assert.Equal(t, "any", sm.Models[0].Fields[0].GoType)
			assert.Empty(t, sm.Operations[0].RequestModel)
		})
	}

	t.Run("top-level component schema binds", func(t *testing.T) {
		doc, op, user := refDocument()
		user.Properties.Set("r", refProxy("#/components/schemas/User"))
		op.RequestBody = refJSONBody("#/components/schemas/User")

		var d diag.Set
		sm := Extract(doc, ExtractOptions{Strict: true}, &d)
		assert.Empty(t, d.Warnings())
		assert.Equal(t, "User", sm.Models[0].Fields[0].GoType)
		assert.Equal(t, "User", sm.Operations[0].RequestModel)
	})
}

func TestInlineRequestBodyStaysUntyped(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /users:
    post:
      operationId: createUser
      requestBody:
        content:
          application/json:
            schema: {type: object}
      responses: {'200': {description: ok}}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	assert.Equal(t, 1, extractCodes(d)[codeRequestBodyInline])
	assert.Empty(t, sm.Operations[0].RequestModel)
}

// Risk not covered elsewhere: a non-object inline body must warn once at the
// operation location as a warning, not an error, and bind no request model.
func TestExtractInlineRequestBodyWarnsAtOperation(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /items:
    post:
      operationId: createItems
      requestBody:
        content:
          application/json:
            schema: {type: array, items: {type: string}}
      responses: {'200': {description: ok}}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	warnings := d.Warnings()
	require.Len(t, warnings, 1)
	assert.Equal(t, codeRequestBodyInline, warnings[0].Code)
	assert.Equal(t, "POST /items", warnings[0].Location)
	assert.Empty(t, d.Errors())
	require.Len(t, sm.Operations, 1)
	assert.Empty(t, sm.Operations[0].RequestModel)
}

func TestRequestBodyMatchesNormalizedJSONMediaType(t *testing.T) {
	type mediaEntry struct {
		mediaType string
		ref       string
	}
	content := func(entries ...mediaEntry) *orderedmap.Map[string, *v3.MediaType] {
		m := orderedmap.New[string, *v3.MediaType]()
		for _, e := range entries {
			m.Set(e.mediaType, &v3.MediaType{Schema: refProxy(e.ref)})
		}
		return m
	}
	cases := map[string]struct {
		entries     []mediaEntry
		wantModel   string
		wantWarning string
	}{
		"charset parameter": {
			entries:   []mediaEntry{{"application/json; charset=utf-8", "#/components/schemas/Pet"}},
			wantModel: "Pet",
		},
		"uppercase media type": {
			entries:   []mediaEntry{{"APPLICATION/JSON", "#/components/schemas/Pet"}},
			wantModel: "Pet",
		},
		"vendor plus json": {
			entries:   []mediaEntry{{"application/vnd.acme+json", "#/components/schemas/Pet"}},
			wantModel: "Pet",
		},
		"exact json preferred over vendor plus json": {
			entries: []mediaEntry{
				{"application/vnd.acme+json", "#/components/schemas/Other"},
				{"application/json", "#/components/schemas/Pet"},
			},
			wantModel: "Pet",
		},
		"non-json only": {
			entries:     []mediaEntry{{"text/plain", "#/components/schemas/Pet"}},
			wantWarning: codeRequestBodyMediaType,
		},
		"malformed parameter": {
			entries:     []mediaEntry{{"application/json; charset=", "#/components/schemas/Pet"}},
			wantWarning: codeRequestBodyMediaType,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			doc, op, _ := refDocument()
			doc.Components.Schemas.Set("Pet", base.CreateSchemaProxy(&base.Schema{Type: []string{"object"}}))
			doc.Components.Schemas.Set("Other", base.CreateSchemaProxy(&base.Schema{Type: []string{"object"}}))
			op.RequestBody = &v3.RequestBody{Content: content(tc.entries...)}

			var d diag.Set
			sm := Extract(doc, ExtractOptions{Strict: true}, &d)
			require.False(t, d.HasErrors())
			require.Len(t, sm.Operations, 1)
			assert.Equal(t, tc.wantModel, sm.Operations[0].RequestModel)
			if tc.wantWarning != "" {
				codes := extractCodes(&d)
				assert.Equal(t, 1, codes[tc.wantWarning], "codes %v", codes)
				assert.Len(t, d.Warnings(), 1)
			} else {
				assert.Empty(t, d.Warnings())
			}
		})
	}
}

func TestLoadRejectsUnresolvedReference(t *testing.T) {
	_, err := Load([]byte(`openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /x:
    get:
      responses:
        '200':
          $ref: '#/components/responses/Missing'
`))
	require.Error(t, err, "a reference the loader cannot resolve fails before extraction")
}

// Risk not covered elsewhere: the loader must fail on its own for documents
// that are not OpenAPI 3.x or not YAML at all, before any diagnostic report.
func TestLoadRejectsNonOpenAPI3Documents(t *testing.T) {
	cases := map[string]struct {
		spec    string
		wantErr string
	}{
		"swagger 2.0": {
			spec:    "swagger: \"2.0\"\ninfo: {title: t, version: \"1.0\"}\npaths: {}\n",
			wantErr: "build openapi 3.x model",
		},
		"malformed yaml": {
			spec:    "openapi: [unclosed",
			wantErr: "parse openapi document",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load([]byte(tc.spec))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// Risk not covered elsewhere: schema diagnostics raised inside a component
// property must fire with the property location and fall back to the
// documented Go type, while the same body as a component type must follow the
// component rules: an inline object there becomes a struct without a warning.
func TestExtractSchemaDiagnostics(t *testing.T) {
	cases := map[string]struct {
		body          string
		code          string
		goType        string
		componentType string
	}{
		"inline oneOf":      {"oneOf: [{type: string}, {type: integer}]", codeOneOfUnsupported, "any", "any"},
		"inline allOf":      {"allOf: [{type: object, properties: {a: {type: string}}}]", codeAllOfUnsupported, "any", "any"},
		"inline object":     {"{type: object, properties: {city: {type: string}}}", codeInlineObject, "map[string]any", ""},
		"nullable 3.1 type": {"type: [string, 'null']", "", "string", "string"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			spec := `
openapi: 3.1.0
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    M:
      type: object
      properties:
        p:
          ` + tc.body + `
    Nick:
      ` + tc.body + `
`
			sm, d := extract(t, spec, true)
			require.False(t, d.HasErrors())
			codes := extractCodes(d)
			if tc.code == "" {
				assert.Empty(t, codes, "a nullable type list needs no diagnostic")
			} else {
				componentWarnings := 0
				if tc.componentType == "any" {
					componentWarnings = 1
					assert.Equal(t, "Nick", d.Warnings()[1].Location)
				}
				assert.Equal(t, 1+componentWarnings, codes[tc.code], "codes %v", codes)
				assert.Len(t, codes, 1, "no other diagnostic")
				assert.Equal(t, "M.p", d.Warnings()[0].Location)
			}
			require.Len(t, sm.Models, 2)
			m, nick := sm.Models[0], sm.Models[1]
			require.Len(t, m.Fields, 1)
			assert.Equal(t, tc.goType, m.Fields[0].GoType)
			assert.Equal(t, tc.componentType, nick.UnderlyingType)
			if tc.componentType != "" {
				assert.Empty(t, nick.Fields)
			} else {
				require.Len(t, nick.Fields, 1)
				assert.Equal(t, "City", nick.Fields[0].Name)
				assert.Equal(t, "string", nick.Fields[0].GoType)
			}
		})
	}

	t.Run("duplicate model name", func(t *testing.T) {
		spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    user:
      type: object
      properties:
        x: {type: string}
    User:
      type: object
      properties:
        y: {type: string}
`
		sm, d := extract(t, spec, true)
		errs := d.Errors()
		require.Len(t, errs, 1)
		assert.Equal(t, "DUPLICATE_MODEL_NAME", errs[0].Code)
		assert.Equal(t, "User", errs[0].Location)
		assert.Contains(t, errs[0].Message, `collides with schema "user"`)
		assert.Empty(t, d.Warnings())
		require.Len(t, sm.Models, 1)
		assert.Equal(t, "User", sm.Models[0].Name)
	})
}

// Risk not covered elsewhere: a method outside the fixed verb table must keep
// its upper-case name and its operationId-derived handler function.
func TestExtractCustomMethodKeepsOperation(t *testing.T) {
	spec := `
openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /audit/{id}:
    trace:
      operationId: traceAudit
      tags: [audit]
      responses: {'200': {description: ok}}
`
	sm, d := extract(t, spec, true)
	require.False(t, d.HasErrors())
	require.Len(t, sm.Operations, 1)
	op := sm.Operations[0]
	assert.Equal(t, "TRACE", op.Method)
	assert.Equal(t, "TraceAudit", op.FuncName)
	assert.Equal(t, "/audit/:id", op.HertzPath)
	assert.Equal(t, "audit.go", op.HandlerFile)
}
