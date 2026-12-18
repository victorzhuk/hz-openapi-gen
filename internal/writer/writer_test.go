package writer

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/victorzhuk/hz-openapi-gen/internal/generator"
)

func marked(path, body string) generator.GeneratedFile {
	return generator.GeneratedFile{
		Path:    path,
		Content: []byte(generator.DoNotEditMarker + "\n\n" + body),
		Mode:    generator.WriteCover,
	}
}

func TestWriteCreatesFiles(t *testing.T) {
	dir := t.TempDir()
	res, err := Write([]generator.GeneratedFile{marked("biz/x.go", "package biz\n")}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/x.go"}, res.Added)

	b, err := os.ReadFile(filepath.Join(dir, "biz", "x.go"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "package biz")
}

func TestDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	res, err := Write([]generator.GeneratedFile{marked("a.go", "package a\n")}, Options{OutDir: dir, DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, res.Added)

	_, statErr := os.Stat(filepath.Join(dir, "a.go"))
	assert.True(t, os.IsNotExist(statErr), "dry-run must not write files")
}

func TestRefusesUnmarkedOverwrite(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a // hand written"), 0o644))

	files := []generator.GeneratedFile{marked("a.go", "package a\n")}
	_, err := Write(files, Options{OutDir: dir})
	require.Error(t, err)
	require.ErrorIs(t, err, ErrUnsafeOverwrite)

	// the file must be untouched after a refused write
	b, err := os.ReadFile(filepath.Join(dir, "a.go"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "hand written")

	// -force overrides
	_, err = Write(files, Options{OutDir: dir, Force: true})
	require.NoError(t, err)
}

func TestOverwritesMarkedFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte(generator.DoNotEditMarker+"\npackage a // old\n"), 0o644))

	res, err := Write([]generator.GeneratedFile{marked("a.go", "package a // new\n")}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, res.Changed)
}

func TestNoOpWhenUnchanged(t *testing.T) {
	dir := t.TempDir()
	f := marked("a.go", "package a\n")
	_, err := Write([]generator.GeneratedFile{f}, Options{OutDir: dir})
	require.NoError(t, err)

	res, err := Write([]generator.GeneratedFile{f}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, res.Unchanged)
}

func TestOnceFileSkippedWhenExists(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main(){}\n"), 0o644))

	once := generator.GeneratedFile{Path: "main.go", Content: []byte("package main // generated\n"), Mode: generator.WriteCreate}
	res, err := Write([]generator.GeneratedFile{once}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"main.go"}, res.Skipped)

	b, err := os.ReadFile(filepath.Join(dir, "main.go"))
	require.NoError(t, err)
	assert.Contains(t, string(b), "func main(){}", "a once-file must not clobber an existing file")
}

func TestWriteMergesGeneratedHandler(t *testing.T) {
	dir := t.TempDir()

	handlerContent := generator.GeneratedMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

func GetHealth(ctx context.Context, c *app.RequestContext) {
	c.JSON(consts.StatusNotImplemented, map[string]string{"error": "not implemented"})
}

func customKeep() string {
	return "keep"
}
`
	handlerPath := filepath.Join(dir, "biz", "handler", "health.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(handlerPath), 0o755))
	require.NoError(t, os.WriteFile(handlerPath, []byte(handlerContent), 0o644))

	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/health.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{
					Name:    "GetHealth",
					Content: []byte("func GetHealth(ctx context.Context, c *app.RequestContext) {\n\tc.JSON(consts.StatusNotImplemented, map[string]string{\"error\": \"not implemented\"})\n}\n"),
					Imports: []generator.GoImport{
						{Alias: "", Path: "context"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/app"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/protocol/consts"},
					},
				},
				{
					Name:    "CreateUser",
					Content: []byte("func CreateUser(ctx context.Context, c *app.RequestContext) {\n\tvar req model.CreateUserRequest\n\tif err := c.BindAndValidate(&req); err != nil {\n\t\tc.JSON(consts.StatusBadRequest, map[string]string{\"error\": err.Error()})\n\t\treturn\n\t}\n\tc.JSON(consts.StatusNotImplemented, map[string]string{\"error\": \"not implemented\"})\n}\n"),
					Imports: []generator.GoImport{
						{Alias: "", Path: "context"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/app"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/protocol/consts"},
						{Alias: "model", Path: "example.com/biz/model"},
					},
				},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/health.go"}, res.Changed)

	b, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	content := string(b)
	assert.Contains(t, content, "func customKeep()", "custom helper must survive merge")
	assert.Contains(t, content, "func CreateUser(", "missing handler must be appended")
	assert.Contains(t, content, `"example.com/biz/model"`, "model import must be added")
	assert.Equal(t, 1, countFunc(content, "GetHealth"), "existing handler must not be duplicated")
	assert.Equal(t, 1, countFunc(content, "CreateUser"), "new handler must appear exactly once")

	// second write must report Unchanged
	res2, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/health.go"}, res2.Unchanged)
}

func TestWriteRefusesUnmarkedMerge(t *testing.T) {
	dir := t.TempDir()

	handlerContent := `package handler

import "context"

func GetHealth(ctx context.Context, c *app.RequestContext) {}
`
	handlerPath := filepath.Join(dir, "biz", "handler", "users.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(handlerPath), 0o755))
	require.NoError(t, os.WriteFile(handlerPath, []byte(handlerContent), 0o644))

	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/users.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{
					Name:    "CreateUser",
					Content: []byte("func CreateUser(ctx context.Context, c *app.RequestContext) {}\n"),
					Imports: []generator.GoImport{
						{Alias: "", Path: "context"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/app"},
					},
				},
			},
		},
	}

	_, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.Error(t, err)
	require.ErrorIs(t, err, ErrUnsafeOverwrite)

	// file must be untouched
	b, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	assert.Equal(t, handlerContent, string(b))
}

func TestWriteRejectsUnknownMode(t *testing.T) {
	dir := t.TempDir()
	f := generator.GeneratedFile{Path: "a.go", Content: []byte("package a\n"), Mode: generator.WriteMode("")}
	_, err := Write([]generator.GeneratedFile{f}, Options{OutDir: dir})
	require.Error(t, err, "a zero-value write mode must fail loudly, not silently drop the file")
	assert.Contains(t, err.Error(), "unknown write mode")
}

func TestWriteReadErrorIsNotTreatedAsMissing(t *testing.T) {
	dir := t.TempDir()
	// a directory where a file is expected makes os.ReadFile fail with a
	// non-NotExist error
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "biz", "a.go"), 0o755))

	_, err := Write([]generator.GeneratedFile{marked("biz/a.go", "package a\n")}, Options{OutDir: dir})
	require.Error(t, err, "an unreadable target must fail instead of being treated as absent")
	assert.Contains(t, err.Error(), "read biz/a.go")
}

func countFunc(src, name string) int {
	n := 0
	for i := 0; i < len(src); {
		idx := strings.Index(src[i:], "func "+name+"(")
		if idx < 0 {
			break
		}
		n++
		i += idx + 5
	}
	return n
}

func TestWriteCoverAcceptsGeneratedMarker(t *testing.T) {
	dir := t.TempDir()
	handlerPath := filepath.Join(dir, "biz", "handler", "health.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(handlerPath), 0o755))
	require.NoError(t, os.WriteFile(handlerPath, []byte(generator.GeneratedMarker+"\n\npackage handler\n"), 0o644))

	coverFile := generator.GeneratedFile{
		Path:    "biz/handler/health.go",
		Content: []byte(generator.DoNotEditMarker + "\n\npackage handler\n"),
		Mode:    generator.WriteCover,
	}
	res, err := Write([]generator.GeneratedFile{coverFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/health.go"}, res.Changed)

	b, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	assert.Contains(t, string(b), generator.DoNotEditMarker)
}

func TestWriteDelegateToStubEmitsWarning(t *testing.T) {
	dir := t.TempDir()

	handlerContent := generator.DoNotEditMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func GetHealth(ctx context.Context, c *app.RequestContext) {
	// delegated
	public.Serve(ctx, c, opid.GetHealth)
}
`
	handlerPath := filepath.Join(dir, "biz", "handler", "health.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(handlerPath), 0o755))
	require.NoError(t, os.WriteFile(handlerPath, []byte(handlerContent), 0o644))

	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/health.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{
					Name:    "GetHealth",
					Content: []byte("func GetHealth(ctx context.Context, c *app.RequestContext) {\n\tc.JSON(consts.StatusNotImplemented, map[string]string{\"error\": \"not implemented\"})\n}\n"),
					Imports: []generator.GoImport{
						{Alias: "", Path: "context"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/app"},
						{Alias: "", Path: "github.com/cloudwego/hertz/pkg/protocol/consts"},
					},
				},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "GetHealth")
	assert.Contains(t, res.Warnings[0], "biz/handler/health.go")

	b, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	content := string(b)
	assert.Contains(t, content, "// delegated", "delegate body must be preserved")
	assert.Contains(t, content, "public.Serve(ctx, c, opid.GetHealth)", "delegate call must remain")
}

func TestWriteStubToDelegateReplacesWithoutForce(t *testing.T) {
	dir := t.TempDir()

	stubContent := generator.GeneratedMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

func GetHealth(ctx context.Context, c *app.RequestContext) {
	c.JSON(consts.StatusNotImplemented, map[string]string{"error": "not implemented"})
}
`
	handlerPath := filepath.Join(dir, "biz", "handler", "health.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(handlerPath), 0o755))
	require.NoError(t, os.WriteFile(handlerPath, []byte(stubContent), 0o644))

	delegateContent := generator.DoNotEditMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func GetHealth(ctx context.Context, c *app.RequestContext) {
	// delegated
	public.Serve(ctx, c, opid.GetHealth)
}
`
	coverFile := generator.GeneratedFile{
		Path:    "biz/handler/health.go",
		Content: []byte(delegateContent),
		Mode:    generator.WriteCover,
	}
	res, err := Write([]generator.GeneratedFile{coverFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/health.go"}, res.Changed)

	b, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	content := string(b)
	assert.Contains(t, content, "// delegated", "file must be replaced with delegate content")
	assert.Contains(t, content, "public.Serve(ctx, c, opid.GetHealth)")
	assert.NotContains(t, content, "StatusNotImplemented", "stub body must be gone")
}

func TestWriteMergeDedupesExistingModelImport(t *testing.T) {
	const modelPath = "example.com/svc/biz/model"
	const handlerPath = "biz/handler/users.go"

	cases := []struct {
		name         string
		importLine   string
		modelAliased bool
	}{
		{
			name:       "existing plain import",
			importLine: `"` + modelPath + `"`,
		},
		{
			name:         "existing legacy alias",
			importLine:   `model "` + modelPath + `"`,
			modelAliased: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			existing := generator.GeneratedMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
	` + tc.importLine + `
)

func ListUsers(ctx context.Context, c *app.RequestContext) {}
`
			abs := filepath.Join(dir, filepath.FromSlash(handlerPath))
			require.NoError(t, os.MkdirAll(filepath.Dir(abs), 0o755))
			require.NoError(t, os.WriteFile(abs, []byte(existing), 0o644))

			mergeFile := generator.GeneratedFile{
				Path: handlerPath,
				Kind: "handler",
				Mode: generator.WriteMerge,
				Merge: &generator.GoMergePlan{
					Functions: []generator.GoFunction{
						{
							Name:    "CreateUser",
							Content: []byte("func CreateUser(ctx context.Context, c *app.RequestContext) {\n\tvar req model.CreateUserRequest\n\t_ = req\n}\n"),
							Imports: []generator.GoImport{
								{Alias: "", Path: "context"},
								{Alias: "", Path: "github.com/cloudwego/hertz/pkg/app"},
								{Path: modelPath},
							},
						},
					},
				},
			}

			res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
			require.NoError(t, err)
			assert.Equal(t, []string{handlerPath}, res.Changed)

			out, err := os.ReadFile(abs)
			require.NoError(t, err)

			fset := token.NewFileSet()
			parsed, err := parser.ParseFile(fset, "", out, parser.ParseComments)
			require.NoError(t, err, "merged handler must parse")

			var count int
			var alias string
			for _, imp := range parsed.Imports {
				p, unquoteErr := strconv.Unquote(imp.Path.Value)
				require.NoError(t, unquoteErr)
				if p != modelPath {
					continue
				}
				count++
				if imp.Name != nil {
					alias = imp.Name.Name
				}
			}
			assert.Equal(t, 1, count, "the model import must appear once")
			if tc.modelAliased {
				assert.Equal(t, "model", alias, "legacy alias must keep working")
				assert.Equal(t, 1, strings.Count(string(out), `model "`), "no second aliased import may be added")
			} else {
				assert.Empty(t, alias, "new model import must be unnamed")
				assert.NotContains(t, string(out), `model "`, "no aliased model import may be introduced")
			}
		})
	}
}
