package writer

import (
	"errors"
	"go/ast"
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
	"github.com/victorzhuk/hz-openapi-gen/internal/gocode"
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

func writeTestFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(abs), 0o755))
	require.NoError(t, os.WriteFile(abs, []byte(content), 0o644))
}

func TestWriteRejectsPathTraversalBeforeMutation(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "out")
	require.NoError(t, os.MkdirAll(out, 0o755))
	outside := filepath.Join(parent, "outside.go")
	files := []generator.GeneratedFile{
		marked("ok.go", "package ok\n"),
		marked("../outside.go", "package outside\n"),
	}
	options := []Options{
		{OutDir: out},
		{OutDir: out, DryRun: true},
		{OutDir: out, Force: true},
		{OutDir: out, DryRun: true, Force: true},
	}
	for _, opts := range options {
		_, err := Write(files, opts)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "escapes")
	}
	_, err := os.Stat(filepath.Join(out, "ok.go"))
	assert.True(t, os.IsNotExist(err), "valid file must not be written when another path escapes")
	_, err = os.Stat(outside)
	assert.True(t, os.IsNotExist(err))
}

func TestDryRunMissingRootCreatesNothing(t *testing.T) {
	out := filepath.Join(t.TempDir(), "missing")
	res, err := Write([]generator.GeneratedFile{marked("a.go", "package a\n")}, Options{OutDir: out, DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, res.Added)
	_, err = os.Stat(out)
	assert.True(t, os.IsNotExist(err), "dry-run must not create a missing output root")

	_, err = Write([]generator.GeneratedFile{marked("../escape.go", "package a\n")}, Options{OutDir: out, DryRun: true, Force: true})
	require.Error(t, err)
	_, err = os.Stat(out)
	assert.True(t, os.IsNotExist(err))
}

func TestWriteRejectsDuplicatePaths(t *testing.T) {
	dir := t.TempDir()
	files := []generator.GeneratedFile{
		marked("biz/x.go", "package biz\n"),
		marked("biz/./x.go", "package biz\n"),
	}
	_, err := Write(files, Options{OutDir: dir})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "duplicate")
	_, err = os.Stat(filepath.Join(dir, "biz", "x.go"))
	assert.True(t, os.IsNotExist(err))
}

func TestWriteRejectsSymlinkEscape(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "out")
	outside := filepath.Join(parent, "outside")
	require.NoError(t, os.MkdirAll(out, 0o755))
	require.NoError(t, os.MkdirAll(outside, 0o755))
	require.NoError(t, os.Symlink(outside, filepath.Join(out, "link")))

	_, err := Write([]generator.GeneratedFile{marked("link/evil.go", "package evil\n")}, Options{OutDir: out})
	if err == nil {
		t.Fatal("writing through an escaping symlink must fail")
	}
	_, statErr := os.Stat(filepath.Join(outside, "evil.go"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestMarkerHeaderRules(t *testing.T) {
	cases := []struct {
		name      string
		content   string
		writable  bool
		doNotEdit bool
	}{
		{
			name:     "generated marker",
			content:  generator.GeneratedMarker + "\n\npackage a\n",
			writable: true,
		},
		{
			name:      "do not edit marker",
			content:   generator.DoNotEditMarker + "\n\npackage a\n",
			writable:  true,
			doNotEdit: true,
		},
		{
			name:      "marker after build constraint",
			content:   "//go:build linux\n\n" + generator.DoNotEditMarker + "\n\npackage a\n",
			writable:  true,
			doNotEdit: true,
		},
		{
			name:    "mid line marker",
			content: "// Previously " + generator.GeneratedMarker + " Hand-edited.\n\npackage a\n",
		},
		{
			name:    "block comment marker",
			content: "/* " + generator.GeneratedMarker + " */\n\npackage a\n",
		},
		{
			name:    "marker after same-line block comment",
			content: "/* preface */ " + generator.GeneratedMarker + "\n\npackage a\n",
		},
		{
			name:    "marker after package",
			content: "package a\n\n" + generator.GeneratedMarker + "\n",
		},
		{
			name:    "marker with extra suffix",
			content: "// Code generated by hz-openapi-gen. Hand-edited.\n\npackage a\n",
		},
		{
			name:    "do not edit marker in block comment",
			content: "/* " + generator.DoNotEditMarker + " */\n\npackage a\n",
		},
		{
			name:    "do not edit marker after package",
			content: "package a\n\n" + generator.DoNotEditMarker + "\n",
		},
		{
			name:    "do not edit marker with extra suffix",
			content: generator.DoNotEditMarker + " Hand-edited.\n\npackage a\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.doNotEdit, hasMarker([]byte(tc.content), generator.DoNotEditMarker))
			dir := t.TempDir()
			writeTestFile(t, dir, "a.go", tc.content)
			_, err := Write([]generator.GeneratedFile{marked("a.go", "package a\n")}, Options{OutDir: dir})
			if tc.writable {
				require.NoError(t, err)
				b, readErr := os.ReadFile(filepath.Join(dir, "a.go"))
				require.NoError(t, readErr)
				assert.Contains(t, string(b), generator.DoNotEditMarker)
			} else {
				require.ErrorIs(t, err, ErrUnsafeOverwrite)
			}
		})
	}
}

func TestWriteLateRenameFailureKeepsProgressAndCleansTemp(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "a.go", generator.DoNotEditMarker+"\n\npackage a // old\n")
	writeTestFile(t, dir, "b.go", generator.DoNotEditMarker+"\n\npackage a // old\n")
	writeTestFile(t, dir, "model/old.go", generator.DoNotEditMarker+"\n\npackage model\ntype Old struct{}\n")

	files := []generator.GeneratedFile{
		marked("a.go", "package a // new\n"),
		marked("b.go", "package a // new\n"),
	}
	orig := renameRoot
	defer func() { renameRoot = orig }()
	failTarget := filepath.FromSlash("b.go")
	renameRoot = func(root *os.Root, oldname, newname string) error {
		if newname == failTarget {
			return errors.New("injected rename failure")
		}
		return orig(root, oldname, newname)
	}

	_, err := Write(files, Options{OutDir: dir, OwnedCoverDirs: []string{"model"}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "b.go")

	aBytes, err := os.ReadFile(filepath.Join(dir, "a.go"))
	require.NoError(t, err)
	assert.Contains(t, string(aBytes), "package a // new", "first replacement stays complete")

	bBytes, err := os.ReadFile(filepath.Join(dir, "b.go"))
	require.NoError(t, err)
	assert.Contains(t, string(bBytes), "package a // old", "failed destination keeps original bytes")

	oldStale := filepath.Join(dir, "model", "old.go")
	_, err = os.Stat(oldStale)
	require.NoError(t, err, "pruning must be skipped after a failed rename")

	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if strings.Contains(d.Name(), ".hztmp-") {
			t.Fatalf("temporary file left behind: %s", p)
		}
		return nil
	})
	require.NoError(t, err)
}

func TestWriteMergeASTPackageLevel(t *testing.T) {
	dir := t.TempDir()
	existing := generator.GeneratedMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

// func GetUser(ctx context.Context, c *app.RequestContext) {}
type Store struct{}

func (s *Store) GetUser() {}

func ListUsers(ctx context.Context, c *app.RequestContext) {}
`
	writeTestFile(t, dir, "biz/handler/users.go", existing)
	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/users.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{
			Name:    "GetUser",
			Content: []byte("func GetUser(ctx context.Context, c *app.RequestContext) {}\n"),
			Imports: []generator.GoImport{
				{Path: "context"},
				{Path: "github.com/cloudwego/hertz/pkg/app"},
			},
		}}},
	}
	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/users.go"}, res.Changed)

	out, err := os.ReadFile(filepath.Join(dir, "biz", "handler", "users.go"))
	require.NoError(t, err)
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, "", out, parser.ParseComments)
	require.NoError(t, err)
	var packageFuncs, methods int
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "GetUser" {
			continue
		}
		if fn.Recv == nil {
			packageFuncs++
		} else {
			methods++
		}
	}
	assert.Equal(t, 1, packageFuncs, "missing package-level GetUser stub must be appended")
	assert.Equal(t, 1, methods, "existing method must be preserved")
}

func TestWriteMergeBracesInStringAndDelegateMarker(t *testing.T) {
	dir := t.TempDir()
	existing := generator.DoNotEditMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func GetHealth(ctx context.Context, c *app.RequestContext) {
	text := "}"
	_ = text
	// delegated
	public.Serve(ctx, c)
}
`
	writeTestFile(t, dir, "biz/handler/health.go", existing)
	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/health.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{
			Name:    "GetHealth",
			Content: []byte("func GetHealth(ctx context.Context, c *app.RequestContext) {}\n"),
			Imports: []generator.GoImport{
				{Path: "context"},
				{Path: "github.com/cloudwego/hertz/pkg/app"},
			},
		}}},
	}
	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "GetHealth")
}

func TestWriteMergeUnparseableHandlerFailsBatch(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/handler/broken.go", generator.GeneratedMarker+"\n\npackage handler\n\nfunc GetHealth( {\n")
	mergeFile := generator.GeneratedFile{
		Path:  "biz/handler/broken.go",
		Kind:  "handler",
		Mode:  generator.WriteMerge,
		Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{Name: "GetHealth", Content: []byte("func GetHealth() {}\n")}}},
	}
	other := marked("other.go", "package other\n")
	_, err := Write([]generator.GeneratedFile{other, mergeFile}, Options{OutDir: dir})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parse")
	_, statErr := os.Stat(filepath.Join(dir, "other.go"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestWriteMergeImportConflicts(t *testing.T) {
	const modelPath = "example.com/svc/biz/model"
	cases := []struct {
		name       string
		importLine string
		conflict   string
	}{
		{
			name:       "name bound to different path",
			importLine: `model "example.com/other/model"`,
			conflict:   "model",
		},
		{
			name:       "required path bound to incompatible alias",
			importLine: `m "` + modelPath + `"`,
			conflict:   modelPath,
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

func ListUsers(ctx context.Context, c *app.RequestContext) { _ = model.T{} }
`
			if strings.HasPrefix(tc.importLine, `m "`) {
				existing = strings.Replace(existing, "model.T{}", "m.T{}", 1)
			}
			writeTestFile(t, dir, "biz/handler/users.go", existing)
			mergeFile := generator.GeneratedFile{
				Path: "biz/handler/users.go",
				Kind: "handler",
				Mode: generator.WriteMerge,
				Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{
					Name:    "CreateUser",
					Content: []byte("func CreateUser(ctx context.Context, c *app.RequestContext) { var req model.T; _ = req }\n"),
					Imports: []generator.GoImport{
						{Path: "context"},
						{Path: "github.com/cloudwego/hertz/pkg/app"},
						{Path: modelPath},
					},
				}}},
			}
			other := marked("other.go", "package other\n")
			_, err := Write([]generator.GeneratedFile{other, mergeFile}, Options{OutDir: dir})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.conflict)
			got, readErr := os.ReadFile(filepath.Join(dir, "biz", "handler", "users.go"))
			require.NoError(t, readErr)
			assert.Equal(t, existing, string(got))
			_, statErr := os.Stat(filepath.Join(dir, "other.go"))
			assert.True(t, os.IsNotExist(statErr))
		})
	}
}

func TestWritePrunesStaleModelsSafely(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/model/old.go", generator.DoNotEditMarker+"\n\npackage model\n\ntype Old struct{}\n")
	writeTestFile(t, dir, "biz/model/hand.go", "package model\n\ntype Hand struct{}\n")
	writeTestFile(t, dir, "biz/model/stub.go", generator.GeneratedMarker+"\n\npackage model\n")
	writeTestFile(t, dir, "biz/model/nested/deep.go", generator.DoNotEditMarker+"\n\npackage nested\n")
	writeTestFile(t, dir, "biz/model/target.txt", "target\n")
	require.NoError(t, os.Symlink("target.txt", filepath.Join(dir, "biz", "model", "link.go")))

	files := []generator.GeneratedFile{marked("biz/model/new.go", "package model\n")}
	opts := Options{OutDir: dir, OwnedCoverDirs: []string{"biz/model"}, DryRun: true, Force: true}
	res, err := Write(files, opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/model/old.go"}, res.Removed)
	_, err = os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
	require.NoError(t, err, "dry-run must not remove files")

	opts.DryRun = false
	res, err = Write(files, opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/model/old.go"}, res.Removed)
	_, err = os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
	assert.True(t, os.IsNotExist(err), "stale marked model must be removed")
	for _, preserved := range []string{"biz/model/new.go", "biz/model/hand.go", "biz/model/stub.go", "biz/model/nested/deep.go", "biz/model/link.go"} {
		_, err = os.Lstat(filepath.Join(dir, filepath.FromSlash(preserved)))
		require.NoError(t, err, "%s must be preserved", preserved)
	}
}

func TestWritePruneContainmentRejections(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "out")
	require.NoError(t, os.MkdirAll(out, 0o755))
	_, err := Write([]generator.GeneratedFile{marked("a.go", "package a\n")}, Options{OutDir: out, OwnedCoverDirs: []string{"../outside"}})
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(out, "a.go"))
	assert.True(t, os.IsNotExist(statErr))

	outside := filepath.Join(parent, "outside")
	writeTestFile(t, outside, "old.go", generator.DoNotEditMarker+"\n\npackage model\ntype Old struct{}\n")
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/keep.txt", "keep\n")
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "biz", "model")))
	_, err = Write([]generator.GeneratedFile{marked("biz/new.go", "package biz\n")}, Options{OutDir: dir, OwnedCoverDirs: []string{"biz/model"}})
	require.Error(t, err)
	_, err = os.Stat(filepath.Join(dir, "biz", "new.go"))
	assert.True(t, os.IsNotExist(err))
	_, err = os.Stat(filepath.Join(outside, "old.go"))
	require.NoError(t, err, "symlink target outside root must remain untouched")
}

func TestWritePruneRefusesStaleModelReference(t *testing.T) {
	cases := []struct {
		name       string
		handlerRel string
		handlerSrc string
		force      bool
		dryRun     bool
	}{
		{
			name:       "normal import inside plan",
			handlerRel: "biz/handler/users.go",
			handlerSrc: generator.GeneratedMarker + `

package handler

import "example.com/svc/biz/model"

func ListUsers() {
	var req model.CreateUserRequest
	_ = req
}
`,
		},
		{
			name:       "renamed import outside plan with force",
			handlerRel: "biz/handler/legacy.go",
			handlerSrc: generator.GeneratedMarker + `

package handler

import m "example.com/svc/biz/model"

func Legacy() {
	var req m.CreateUserRequest
	_ = req
}
`,
			force: true,
		},
		{
			name:       "dry run refuses",
			handlerRel: "biz/handler/users.go",
			handlerSrc: generator.GeneratedMarker + `

package handler

import "example.com/svc/biz/model"

func ListUsers() {
	var req model.CreateUserRequest
	_ = req
}
`,
			dryRun: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, dir, "biz/model/old.go", generator.DoNotEditMarker+"\n\npackage model\n\ntype CreateUserRequest struct{}\n")
			writeTestFile(t, dir, tc.handlerRel, tc.handlerSrc)
			files := []generator.GeneratedFile{marked("biz/model/new.go", "package model\n")}
			if tc.handlerRel == "biz/handler/users.go" {
				files = append(files, generator.GeneratedFile{
					Path: "biz/handler/users.go",
					Kind: "handler",
					Mode: generator.WriteMerge,
					Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{
						Name:    "ListUsers",
						Content: []byte("func ListUsers() {}\n"),
					}}},
				})
			}
			_, err := Write(files, Options{OutDir: dir, OwnedCoverDirs: []string{"biz/model"}, Force: tc.force, DryRun: tc.dryRun})
			require.ErrorIs(t, err, ErrUnsafeOverwrite)
			assert.Contains(t, err.Error(), tc.handlerRel)
			assert.Contains(t, err.Error(), "CreateUserRequest")
			_, statErr := os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
			require.NoError(t, statErr, "stale model must not be removed on refusal")
		})
	}
}

func TestWriteRejectsSymlinkParentAliasBeforeMutation(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "a"), 0o755))
	require.NoError(t, os.Symlink("a", filepath.Join(dir, "link")))

	files := []generator.GeneratedFile{
		marked("a/x.go", "package a\n"),
		marked("link/x.go", "package a\n"),
	}
	_, err := Write(files, Options{OutDir: dir})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "link/x.go")
	_, statErr := os.Stat(filepath.Join(dir, "a", "x.go"))
	assert.True(t, os.IsNotExist(statErr), "no file may be written before symlink rejection")
}

func TestWriteRemovesUnparseableStaleHandler(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/handler/old.go", generator.DoNotEditMarker+"\n\npackage handler\n\nfunc Broken( {\n")

	res, err := Write([]generator.GeneratedFile{
		marked("biz/handler/new.go", "package handler\n"),
	}, Options{OutDir: dir, OwnedCoverDirs: []string{"biz/handler"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/old.go"}, res.Removed)
	_, statErr := os.Stat(filepath.Join(dir, "biz", "handler", "old.go"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestWriteForceMergeRefusesUnmarkedHandlerStaleModelReference(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/model/old.go", generator.DoNotEditMarker+"\n\npackage model\n\ntype Old struct{}\n")
	writeTestFile(t, dir, "biz/handler/users.go", `package handler

import "example.com/svc/biz/model"

func ListUsers() {
	_ = model.Old{}
}
`)
	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/users.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{
			Name:    "CreateUser",
			Content: []byte("func CreateUser() {}\n"),
		}}},
	}
	_, err := Write([]generator.GeneratedFile{
		marked("biz/model/new.go", "package model\n"),
		mergeFile,
	}, Options{OutDir: dir, OwnedCoverDirs: []string{"biz/model"}, Force: true})
	require.ErrorIs(t, err, ErrUnsafeOverwrite)
	assert.Contains(t, err.Error(), "biz/handler/users.go")
	_, statErr := os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
	require.NoError(t, statErr, "stale model must not be removed on refusal")
}

func TestWritePruneRefusesDotImportStaleModel(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/model/old.go", generator.DoNotEditMarker+"\n\npackage model\n\ntype Old struct{}\n")
	writeTestFile(t, dir, "biz/handler/users.go", generator.GeneratedMarker+`

package handler

import . "example.com/svc/biz/model"

func ListUsers() {
	_ = Old{}
}
`)
	mergeFile := generator.GeneratedFile{
		Path: "biz/handler/users.go",
		Kind: "handler",
		Mode: generator.WriteMerge,
		Merge: &generator.GoMergePlan{Functions: []generator.GoFunction{{
			Name:    "CreateUser",
			Content: []byte("func CreateUser() {}\n"),
		}}},
	}
	_, err := Write([]generator.GeneratedFile{
		marked("biz/model/new.go", "package model\n"),
		mergeFile,
	}, Options{OutDir: dir, OwnedCoverDirs: []string{"biz/model"}})
	require.ErrorIs(t, err, ErrUnsafeOverwrite)
	assert.Contains(t, err.Error(), "biz/handler/users.go")
	assert.Contains(t, err.Error(), "biz/model")
	_, statErr := os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
	require.NoError(t, statErr, "stale model must not be removed on refusal")
}

func TestWriteRejectsAbsolutePlannedPathBeforeMutation(t *testing.T) {
	dir := t.TempDir()
	files := []generator.GeneratedFile{
		marked("ok.go", "package ok\n"),
		marked("/etc/passwd", "package passwd\n"),
	}
	_, err := Write(files, Options{OutDir: dir, Force: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "escapes")
	entries, readErr := os.ReadDir(dir)
	require.NoError(t, readErr)
	assert.Empty(t, entries)
}

func TestWriteRejectsAbsoluteOwnedCoverDirBeforeMutation(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "out")
	require.NoError(t, os.MkdirAll(out, 0o755))
	outside := filepath.Join(parent, "outside")
	writeTestFile(t, outside, "old.go", generator.DoNotEditMarker+"\n\npackage model\ntype Old struct{}\n")

	_, err := Write([]generator.GeneratedFile{marked("ok.go", "package ok\n")}, Options{
		OutDir:         out,
		OwnedCoverDirs: []string{outside},
		Force:          true,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "escapes")
	_, statErr := os.Stat(filepath.Join(out, "ok.go"))
	assert.True(t, os.IsNotExist(statErr), "absolute owned directory must fail before writing")
	_, statErr = os.Stat(filepath.Join(outside, "old.go"))
	require.NoError(t, statErr, "outside directory must remain untouched")
}

func TestWritePrunePreservesForgedMarkerFiles(t *testing.T) {
	dir := t.TempDir()
	forged := map[string]string{
		"biz/model/block.go":         "/* " + generator.DoNotEditMarker + " */\n\npackage model\ntype Block struct{}\n",
		"biz/model/after_package.go": "package model\n\n" + generator.DoNotEditMarker + "\n\ntype AfterPackage struct{}\n",
		"biz/model/suffix.go":        generator.DoNotEditMarker + " Hand-edited.\n\npackage model\ntype Suffix struct{}\n",
	}
	for rel, content := range forged {
		writeTestFile(t, dir, rel, content)
	}

	res, err := Write([]generator.GeneratedFile{marked("biz/model/new.go", "package model\n")}, Options{
		OutDir:         dir,
		OwnedCoverDirs: []string{"biz/model"},
		Force:          true,
	})
	require.NoError(t, err)
	assert.Empty(t, res.Removed)
	for rel := range forged {
		_, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		require.NoError(t, statErr, "%s must be preserved", rel)
	}
}

func TestWriteRefusesStaleModelReferenceFromPreservedStub(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/model/old.go", generator.DoNotEditMarker+"\n\npackage model\n\ntype Old struct{}\n")
	writeTestFile(t, dir, "biz/handler/stub.go", `package handler

import "example.com/svc/biz/model"

var _ = model.Old{}
`)

	_, err := Write([]generator.GeneratedFile{marked("biz/model/new.go", "package model\n")}, Options{
		OutDir:         dir,
		OwnedCoverDirs: []string{"biz/model"},
	})
	require.ErrorIs(t, err, ErrUnsafeOverwrite)
	assert.Contains(t, err.Error(), "biz/handler/stub.go")
	_, statErr := os.Stat(filepath.Join(dir, "biz", "model", "new.go"))
	assert.True(t, os.IsNotExist(statErr), "new file must not be created on refusal")
	_, statErr = os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
	require.NoError(t, statErr, "stale model must survive refusal")
}

func TestWriteRejectsSymlinkFinalComponentWithForce(t *testing.T) {
	parent := t.TempDir()
	out := filepath.Join(parent, "out")
	require.NoError(t, os.MkdirAll(out, 0o755))
	outside := filepath.Join(parent, "outside.go")
	require.NoError(t, os.WriteFile(outside, []byte("outside"), 0o644))
	require.NoError(t, os.Symlink(outside, filepath.Join(out, "link.go")))

	_, err := Write([]generator.GeneratedFile{marked("link.go", "package evil\n")}, Options{OutDir: out, Force: true})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symbolic link")
	b, readErr := os.ReadFile(outside)
	require.NoError(t, readErr)
	assert.Equal(t, "outside", string(b))
}

func TestWritePrunePreservesSymlinkWithParentRelativeTarget(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/keep.go", generator.DoNotEditMarker+"\n\npackage biz\ntype Keep struct{}\n")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "biz", "model"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join("..", "keep.go"), filepath.Join(dir, "biz", "model", "link.go")))

	res, err := Write([]generator.GeneratedFile{marked("biz/model/new.go", "package model\n")}, Options{
		OutDir:         dir,
		OwnedCoverDirs: []string{"biz/model"},
		Force:          true,
	})
	require.NoError(t, err)
	assert.Empty(t, res.Removed)
	linkInfo, statErr := os.Lstat(filepath.Join(dir, "biz", "model", "link.go"))
	require.NoError(t, statErr)
	assert.NotEqual(t, os.FileMode(0), linkInfo.Mode()&os.ModeSymlink, "symlink must remain a symlink")
	b, readErr := os.ReadFile(filepath.Join(dir, "biz", "keep.go"))
	require.NoError(t, readErr)
	assert.Contains(t, string(b), "Keep struct")
}

func TestWriteDeduplicatesOwnedCoverDirs(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/model/old.go", generator.DoNotEditMarker+"\n\npackage model\n\ntype Old struct{}\n")
	files := []generator.GeneratedFile{marked("biz/model/new.go", "package model\n")}
	opts := Options{
		OutDir:         dir,
		OwnedCoverDirs: []string{"biz/model", "biz/./model"},
		DryRun:         true,
		Force:          true,
	}
	res, err := Write(files, opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/model/old.go"}, res.Removed)

	opts.DryRun = false
	res, err = Write(files, opts)
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/model/old.go"}, res.Removed)
	_, statErr := os.Stat(filepath.Join(dir, "biz", "model", "old.go"))
	assert.True(t, os.IsNotExist(statErr), "stale model must be removed once")
}

func TestWriteMergeSkipsFunctionDeclaredInSibling(t *testing.T) {
	dir := t.TempDir()
	alphaContent := generator.GeneratedMarker + `

package handler

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func GetAlpha(ctx context.Context, c *app.RequestContext) {}
`
	writeTestFile(t, dir, "biz/handler/alpha.go", alphaContent)

	mergeFile := generator.GeneratedFile{
		Path:    "biz/handler/beta.go",
		Content: []byte(generator.GeneratedMarker + "\n\npackage handler\n"),
		Kind:    "handler",
		Mode:    generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{
					Name:    "GetAlpha",
					Content: []byte("func GetAlpha(ctx context.Context, c *app.RequestContext) {}\n"),
					Imports: []generator.GoImport{
						{Path: "context"},
						{Path: "github.com/cloudwego/hertz/pkg/app"},
						{Path: "github.com/cloudwego/hertz/pkg/protocol/consts"},
					},
				},
				{
					Name:    "GetBeta",
					Content: []byte("func GetBeta(ctx context.Context, c *app.RequestContext) {\n\tc.JSON(consts.StatusNotImplemented, map[string]string{\"error\": \"not implemented\"})\n}\n"),
					Imports: []generator.GoImport{
						{Path: "context"},
						{Path: "github.com/cloudwego/hertz/pkg/app"},
						{Path: "github.com/cloudwego/hertz/pkg/protocol/consts"},
					},
				},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/beta.go"}, res.Added)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "GetAlpha")
	assert.Contains(t, res.Warnings[0], "biz/handler/alpha.go")

	betaBytes, err := os.ReadFile(filepath.Join(dir, "biz", "handler", "beta.go"))
	require.NoError(t, err)
	beta := string(betaBytes)
	assert.Contains(t, beta, "func GetBeta(")
	assert.NotContains(t, beta, "func GetAlpha")
	for _, imp := range []string{`"context"`, `"github.com/cloudwego/hertz/pkg/app"`, `"github.com/cloudwego/hertz/pkg/protocol/consts"`} {
		assert.Contains(t, beta, imp)
	}
	formatted, err := gocode.FormatGo("beta.go", betaBytes)
	require.NoError(t, err)
	assert.Equal(t, beta, string(formatted), "merged handler must round-trip through FormatGo unchanged")

	alphaAfter, err := os.ReadFile(filepath.Join(dir, "biz", "handler", "alpha.go"))
	require.NoError(t, err)
	assert.Equal(t, alphaContent, string(alphaAfter))

	res2, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/beta.go"}, res2.Unchanged)
}

func TestWriteMergeAllFunctionsDeclaredElsewhereWritesNoFile(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/handler/alpha.go", generator.GeneratedMarker+"\n\npackage handler\n\nfunc GetAlpha() {}\n")
	writeTestFile(t, dir, "biz/handler/gamma.go", generator.GeneratedMarker+"\n\npackage handler\n\nfunc GetGamma() {}\n")

	mergeFile := generator.GeneratedFile{
		Path:    "biz/handler/beta.go",
		Content: []byte(generator.GeneratedMarker + "\n\npackage handler\n"),
		Kind:    "handler",
		Mode:    generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{Name: "GetAlpha", Content: []byte("func GetAlpha() {}\n")},
				{Name: "GetGamma", Content: []byte("func GetGamma() {}\n")},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Empty(t, res.Added)
	assert.Empty(t, res.Changed)
	assert.Empty(t, res.Unchanged)
	require.Len(t, res.Warnings, 2)
	joined := strings.Join(res.Warnings, "\n")
	assert.Contains(t, joined, "function GetAlpha is already declared in biz/handler/alpha.go")
	assert.Contains(t, joined, "function GetGamma is already declared in biz/handler/gamma.go")
	_, statErr := os.Stat(filepath.Join(dir, "biz", "handler", "beta.go"))
	assert.True(t, os.IsNotExist(statErr), "no target file is written when every function is declared elsewhere")
}

func TestWriteMergeSiblingConflictOnExistingTarget(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/handler/alpha.go", generator.GeneratedMarker+"\n\npackage handler\n\nfunc GetAlpha() {}\n")
	existing := generator.GeneratedMarker + `

package handler

func Existing() {}
`
	writeTestFile(t, dir, "biz/handler/beta.go", existing)

	mergeFile := generator.GeneratedFile{
		Path:    "biz/handler/beta.go",
		Content: []byte(generator.GeneratedMarker + "\n\npackage handler\n"),
		Kind:    "handler",
		Mode:    generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{Name: "GetAlpha", Content: []byte("func GetAlpha() {}\n")},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/beta.go"}, res.Unchanged)
	assert.Empty(t, res.Changed)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "GetAlpha")
	assert.Contains(t, res.Warnings[0], "biz/handler/alpha.go")

	after, err := os.ReadFile(filepath.Join(dir, "biz", "handler", "beta.go"))
	require.NoError(t, err)
	assert.Equal(t, existing, string(after))
}

func TestWriteMergeIgnoresTestAndUnparsableSiblings(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/handler/alpha_test.go", "package handler\n\nfunc GetAlpha() {}\n")
	writeTestFile(t, dir, "biz/handler/broken.go", "package handler\n\nfunc Broken( {\n")
	existing := generator.GeneratedMarker + `

package handler

func Existing() {}
`
	writeTestFile(t, dir, "biz/handler/beta.go", existing)

	mergeFile := generator.GeneratedFile{
		Path:    "biz/handler/beta.go",
		Content: []byte(generator.GeneratedMarker + "\n\npackage handler\n"),
		Kind:    "handler",
		Mode:    generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{Name: "GetAlpha", Content: []byte("func GetAlpha() {}\n")},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/beta.go"}, res.Changed)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "biz/handler/broken.go")
	assert.NotContains(t, res.Warnings[0], "GetAlpha")

	after, err := os.ReadFile(filepath.Join(dir, "biz", "handler", "beta.go"))
	require.NoError(t, err)
	assert.Contains(t, string(after), "func GetAlpha()", "test sibling must not suppress generation")
}

func TestWriteMergeSiblingCheckInDryRun(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "biz/handler/alpha.go", generator.GeneratedMarker+"\n\npackage handler\n\nfunc GetAlpha() {}\n")

	mergeFile := generator.GeneratedFile{
		Path:    "biz/handler/beta.go",
		Content: []byte(generator.GeneratedMarker + "\n\npackage handler\n"),
		Kind:    "handler",
		Mode:    generator.WriteMerge,
		Merge: &generator.GoMergePlan{
			Functions: []generator.GoFunction{
				{Name: "GetAlpha", Content: []byte("func GetAlpha() {}\n")},
				{Name: "GetBeta", Content: []byte("func GetBeta() {}\n")},
			},
		},
	}

	res, err := Write([]generator.GeneratedFile{mergeFile}, Options{OutDir: dir, DryRun: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"biz/handler/beta.go"}, res.Added)
	require.Len(t, res.Warnings, 1)
	assert.Contains(t, res.Warnings[0], "GetAlpha")
	assert.Contains(t, res.Warnings[0], "biz/handler/alpha.go")
	_, statErr := os.Stat(filepath.Join(dir, "biz", "handler", "beta.go"))
	assert.True(t, os.IsNotExist(statErr), "dry-run must not create the merged file")
}
