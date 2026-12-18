package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/victorzhuk/hz-openapi-gen/internal/diag"
	"github.com/victorzhuk/hz-openapi-gen/internal/openapi"
)

func generateMinimal(t *testing.T) []GeneratedFile {
	t.Helper()
	data, err := os.ReadFile("../../testdata/minimal.yaml")
	require.NoError(t, err)
	doc, err := openapi.Load(data)
	require.NoError(t, err)
	var d diag.Set
	spec := openapi.Extract(doc, openapi.ExtractOptions{Strict: true}, &d)
	require.False(t, d.HasErrors())
	files, err := Generate(spec, Options{
		Module:             "example.com/service",
		PackageBase:        "biz",
		SpecPath:           "testdata/minimal.yaml",
		GenerateMain:       true,
		GenerateGoGenerate: true,
	})
	require.NoError(t, err)
	return files
}

// TestGenerateGolden compares generated output to committed snapshots.
// Regenerate with: UPDATE_GOLDEN=1 go test ./internal/generator/...
func TestGenerateGolden(t *testing.T) {
	files := generateMinimal(t)
	require.Len(t, files, 9)

	const goldenDir = "../../testdata/golden"
	update := os.Getenv("UPDATE_GOLDEN") == "1"
	for _, f := range files {
		gp := filepath.Join(goldenDir, filepath.FromSlash(f.Path))
		if update {
			require.NoError(t, os.MkdirAll(filepath.Dir(gp), 0o755))
			require.NoError(t, os.WriteFile(gp, f.Content, 0o644))
			continue
		}
		want, err := os.ReadFile(gp)
		require.NoError(t, err, "missing golden for %s (run with UPDATE_GOLDEN=1)", f.Path)
		assert.Equal(t, string(want), string(f.Content), "golden mismatch for %s", f.Path)
	}
}

func TestGeneratedFilesAreMarkedAndValid(t *testing.T) {
	files := generateMinimal(t)
	byPath := map[string]string{}
	for _, f := range files {
		byPath[f.Path] = string(f.Content)
	}

	router := byPath["biz/router/register.go"]
	assert.True(t, strings.HasPrefix(router, DoNotEditMarker), "router file must start with DoNotEditMarker")
	assert.Contains(t, router, "func GeneratedRegister")
	assert.Contains(t, router, `h.GET("/users/:id", handler.GetUserByID)`)
	assert.Contains(t, router, `h.POST("/users", handler.CreateUser)`)

	handlerHealth := byPath["biz/handler/health.go"]
	assert.True(t, strings.HasPrefix(handlerHealth, GeneratedMarker), "handler file must start with GeneratedMarker")
	assert.NotContains(t, handlerHealth, "DO NOT EDIT")
	assert.NotContains(t, handlerHealth, "/biz/model")

	handlerUsers := byPath["biz/handler/users.go"]
	assert.True(t, strings.HasPrefix(handlerUsers, GeneratedMarker), "handler file must start with GeneratedMarker")
	assert.NotContains(t, handlerUsers, "DO NOT EDIT")
	assert.Contains(t, handlerUsers, "/biz/model")
	assert.Contains(t, handlerUsers, "consts.StatusBadRequest")
	assert.Contains(t, handlerUsers, "consts.StatusNotImplemented")
}

func generateDelegateMinimal(t *testing.T) []GeneratedFile {
	t.Helper()
	data, err := os.ReadFile("../../testdata/minimal.yaml")
	require.NoError(t, err)
	doc, err := openapi.Load(data)
	require.NoError(t, err)
	var d diag.Set
	spec := openapi.Extract(doc, openapi.ExtractOptions{Strict: true}, &d)
	require.False(t, d.HasErrors())
	files, err := Generate(spec, Options{
		Module:             "example.com/service",
		PackageBase:        "biz",
		SpecPath:           "testdata/minimal.yaml",
		GenerateMain:       true,
		GenerateGoGenerate: true,
		HandlerMode:        HandlerModeDelegate,
		DelegateImport:     "example.com/service/internal/public",
		DelegatePackage:    "public",
		DelegateFunc:       "Serve",
	})
	require.NoError(t, err)
	return files
}

func TestGenerateDelegateGolden(t *testing.T) {
	files := generateDelegateMinimal(t)
	require.Len(t, files, 10)

	const goldenDir = "../../testdata/golden-delegate"
	update := os.Getenv("UPDATE_GOLDEN") == "1"
	for _, f := range files {
		gp := filepath.Join(goldenDir, filepath.FromSlash(f.Path))
		if update {
			require.NoError(t, os.MkdirAll(filepath.Dir(gp), 0o755))
			require.NoError(t, os.WriteFile(gp, f.Content, 0o644))
			continue
		}
		want, err := os.ReadFile(gp)
		require.NoError(t, err, "missing golden for %s (run with UPDATE_GOLDEN=1)", f.Path)
		assert.Equal(t, string(want), string(f.Content), "golden mismatch for %s", f.Path)
	}
}

func TestDelegateHandlersReferenceConstants(t *testing.T) {
	files := generateDelegateMinimal(t)

	var opidContent string
	opidFound := false
	handlerFiles := map[string]string{}
	for _, f := range files {
		if f.Kind == "opid" {
			opidContent = string(f.Content)
			opidFound = true
		}
		if f.Kind == "handler" {
			assert.Equal(t, WriteCover, f.Mode, "handler %s must use WriteCover mode", f.Path)
			handlerFiles[f.Path] = string(f.Content)
		}
	}

	require.True(t, opidFound, "opid constants file must be generated")
	assert.Regexp(t, `GetHealth\s*=\s*"getHealth"`, opidContent)
	assert.Regexp(t, `ListUsers\s*=\s*"listUsers"`, opidContent)
	assert.Regexp(t, `CreateUser\s*=\s*"createUser"`, opidContent)
	assert.Regexp(t, `GetUserByID\s*=\s*"getUserById"`, opidContent)

	operationIDs := []string{"getHealth", "listUsers", "createUser", "getUserById"}
	require.NotEmpty(t, handlerFiles)
	funcNameRe := regexp.MustCompile(`func\s+([A-Za-z_]\w*)\s*\(`)
	for path, content := range handlerFiles {
		assert.True(t, strings.HasPrefix(content, DoNotEditMarker), "handler %s must start with DoNotEditMarker", path)
		assert.NotContains(t, content, "StatusNotImplemented", "handler %s must not contain StatusNotImplemented", path)
		assert.NotContains(t, content, "BindAndValidate", "handler %s must not contain BindAndValidate", path)
		for _, oid := range operationIDs {
			assert.NotContains(t, content, `"`+oid+`"`, "handler %s must not contain raw operationId %q", path, oid)
		}
		assert.Contains(t, content, "public.Serve(ctx, c, opid.", "handler %s must delegate via public.Serve", path)

		funcNames := funcNameRe.FindAllStringSubmatch(content, -1)
		require.NotEmpty(t, funcNames, "handler %s must define at least one function", path)
		for _, m := range funcNames {
			assert.Contains(t, content, "opid."+m[1], "handler %s must reference opid constant for function %s", path, m[1])
		}
	}
}

// TestHandlerStubBodiesMatchMergePlan pins the single-source invariant between
// the fresh-file handler render and the merge plan: both come from the shared
// "handlerFunc" template, so every merged function body must appear verbatim in
// the freshly generated file, and every import the plan needs must be present
// in the fresh file's import block.
func TestHandlerStubBodiesMatchMergePlan(t *testing.T) {
	files := generateMinimal(t)

	fresh := map[string]string{}
	mergePlans := map[string]*GoMergePlan{}
	for _, f := range files {
		fresh[f.Path] = string(f.Content)
		if f.Mode == WriteMerge {
			mergePlans[f.Path] = f.Merge
		}
	}
	require.NotEmpty(t, mergePlans)

	for path, plan := range mergePlans {
		require.NotNil(t, plan, "merge file %s must carry a plan", path)
		for _, fn := range plan.Functions {
			assert.Contains(t, fresh[path], string(fn.Content),
				"merged body of %s must match the fresh render of %s", fn.Name, path)
			for _, imp := range fn.Imports {
				assert.Contains(t, fresh[path], fmt.Sprintf("%q", imp.Path),
					"import %q needed by %s must be present in the fresh render of %s", imp.Path, fn.Name, path)
				if strings.HasSuffix(imp.Path, "/model") {
					assert.Empty(t, imp.Alias, "model import %q must not carry an alias", imp.Path)
				}
			}
		}
	}
}

func TestGenerateRejectsUnknownHandlerMode(t *testing.T) {
	data, err := os.ReadFile("../../testdata/minimal.yaml")
	require.NoError(t, err)
	doc, err := openapi.Load(data)
	require.NoError(t, err)
	var d diag.Set
	spec := openapi.Extract(doc, openapi.ExtractOptions{Strict: true}, &d)
	require.False(t, d.HasErrors())

	_, err = Generate(spec, Options{Module: "example.com/service", HandlerMode: HandlerMode("proxy")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown handler mode")
}

func TestCommentsFoldLineBreaks(t *testing.T) {
	spec := openapi.SpecModel{
		Operations: []openapi.OpDef{{
			OperationID: "getItem",
			FuncName:    "GetItem",
			Method:      "GET",
			OpenAPIPath: "/items",
			HertzPath:   "/items",
			Summary:     "first line\nsecond   line\n\tthird",
			Tag:         "items",
			HandlerFile: "items.go",
		}},
		Models: []openapi.ModelDef{{
			Name:        "Item",
			Description: "model line one\nmodel line two",
			Fields:      []openapi.FieldDef{{Name: "ID", JSONName: "id", GoType: "string", Required: true}},
		}},
	}

	byPath := func(files []GeneratedFile) map[string]string {
		m := map[string]string{}
		for _, f := range files {
			m[f.Path] = string(f.Content)
		}
		return m
	}

	stubFiles, err := Generate(spec, Options{Module: "example.com/service"})
	require.NoError(t, err)
	stub := byPath(stubFiles)

	handler := stub["biz/handler/items.go"]
	assert.Contains(t, handler, "// first line second line third\n")
	assert.NotContains(t, handler, "first line\nsecond")

	var model string
	for _, f := range stubFiles {
		if f.Kind == "model" {
			model = string(f.Content)
		}
	}
	assert.Contains(t, model, "// Item model line one model line two\n")
	assert.NotContains(t, model, "model line one\n")

	delegateFiles, err := Generate(spec, Options{
		Module:          "example.com/service",
		HandlerMode:     HandlerModeDelegate,
		DelegateImport:  "example.com/service/internal/public",
		DelegatePackage: "public",
		DelegateFunc:    "Serve",
	})
	require.NoError(t, err)
	delegate := byPath(delegateFiles)["biz/handler/items.go"]
	assert.Contains(t, delegate, "// first line second line third\n")
	assert.NotContains(t, delegate, "first line\nsecond")
}

func TestGenerateDirectiveFlags(t *testing.T) {
	spec := openapi.SpecModel{
		Operations: []openapi.OpDef{{
			OperationID: "getItem",
			FuncName:    "GetItem",
			Method:      "GET",
			OpenAPIPath: "/items",
			HertzPath:   "/items",
			Tag:         "items",
			HandlerFile: "items.go",
		}},
	}

	defaultFiles, err := Generate(spec, Options{
		Module:             "example.com/service",
		SpecPath:           "api/openapi.yaml",
		GenerateGoGenerate: true,
	})
	require.NoError(t, err)
	defaultDirective := generateFileContent(t, defaultFiles)
	assert.Contains(t, defaultDirective,
		"//go:generate go run github.com/victorzhuk/hz-openapi-gen -spec=api/openapi.yaml -out=. -module=example.com/service\n")
	assert.NotContains(t, defaultDirective, "-package-base")
	assert.NotContains(t, defaultDirective, "-strict")
	assert.NotContains(t, defaultDirective, "func main")

	delegateFiles, err := Generate(spec, Options{
		Module:                  "example.com/service",
		PackageBase:             "api",
		SpecPath:                "api/openapi.yaml",
		GenerateGoGenerate:      true,
		HandlerMode:             HandlerModeDelegate,
		DelegateImport:          "example.com/service/internal/public",
		DelegatePackage:         "public",
		DelegateFunc:            "Serve",
		AllowMissingOperationID: true,
	})
	require.NoError(t, err)
	delegateDirective := generateFileContent(t, delegateFiles)
	assert.Contains(t, delegateDirective,
		"//go:generate go run github.com/victorzhuk/hz-openapi-gen -spec=api/openapi.yaml -out=. -module=example.com/service -package-base=api -handler-mode=delegate -delegate-import=example.com/service/internal/public -delegate-package=public -delegate-func=Serve -strict=false\n")
	assert.NotContains(t, delegateDirective, "func main")
}

func generateFileContent(t *testing.T, files []GeneratedFile) string {
	t.Helper()
	for _, f := range files {
		if f.Kind == "generate" {
			return string(f.Content)
		}
	}
	t.Fatal("no generate file rendered")
	return ""
}
