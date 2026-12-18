package main

import (
	"bytes"
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/victorzhuk/hz-openapi-gen/internal/generator"
	"github.com/victorzhuk/hz-openapi-gen/internal/openapi"
	"github.com/victorzhuk/hz-openapi-gen/internal/writer"
)

const minimalSpec = "testdata/minimal.yaml"

const noOperationIDSpec = "openapi: 3.0.3\ninfo: {title: t, version: 1.0.0}\npaths:\n  /x:\n    get:\n      responses: {'200': {description: ok}}\n"

const pruneSpecWithAlphaBeta = `openapi: 3.0.3
info: {title: Prune API, version: 1.0.0}
paths:
  /alpha:
    get:
      operationId: getAlpha
      tags: [alpha]
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Alpha'
  /beta:
    get:
      operationId: getBeta
      tags: [beta]
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Beta'
components:
  schemas:
    Alpha:
      type: object
      properties:
        name:
          type: string
    Beta:
      type: object
      properties:
        name:
          type: string
`

const pruneSpecBetaOnly = `openapi: 3.0.3
info: {title: Prune API, version: 1.0.0}
paths:
  /beta:
    get:
      operationId: getBeta
      tags: [beta]
      responses:
        '200':
          description: OK
          content:
            application/json:
              schema:
                $ref: '#/components/schemas/Beta'
components:
  schemas:
    Beta:
      type: object
      properties:
        name:
          type: string
`

const removedModelInitialSpec = `openapi: 3.0.3
info: {title: stale, version: 1.0.0}
paths:
  /users:
    post:
      operationId: createUser
      tags: [users]
      requestBody:
        required: true
        content:
          application/json:
            schema:
              $ref: '#/components/schemas/CreateUserRequest'
      responses:
        '201':
          description: Created
components:
  schemas:
    CreateUserRequest:
      type: object
      properties:
        email:
          type: string
`

const removedModelUpdatedSpec = `openapi: 3.0.3
info: {title: stale, version: 1.0.0}
paths:
  /health:
    get:
      operationId: getHealth
      tags: [health]
      responses:
        '200':
          description: OK
`

func TestRunExitCodes(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"validate ok", []string{"-spec=" + minimalSpec, "-validate-only"}, exitOK},
		{"no spec is usage error", []string{"-module=example.com/svc"}, exitUsage},
		{"generate without module is usage error", []string{"-spec=" + minimalSpec}, exitUsage},
		{"unknown flag is usage error", []string{"-spec=" + minimalSpec, "-nope"}, exitUsage},
		{"version prints and exits ok", []string{"-version"}, exitOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := run(tc.args, &bytes.Buffer{}, &bytes.Buffer{})
			assert.Equal(t, tc.want, exitCode(err))
		})
	}
}

func TestRunHelp(t *testing.T) {
	for _, name := range []string{"-h", "-help", "--help"} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run([]string{name}, &stdout, &stderr)
			require.ErrorIs(t, err, flag.ErrHelp)
			assert.Equal(t, exitOK, exitCode(err))
			assert.Contains(t, stdout.String(), "Usage:")
			assert.Contains(t, stdout.String(), "-spec")
			assert.Empty(t, stderr.String())
		})
	}
}

func TestRunRejectsPositionalArguments(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	var stderr bytes.Buffer
	err := run([]string{
		"-spec=" + filepath.Join(dir, "missing.yaml"),
		"-out=" + outDir,
		"-module=example.com/svc",
		"validate-only",
	}, &bytes.Buffer{}, &stderr)
	require.Error(t, err)
	assert.Equal(t, exitUsage, exitCode(err))
	assert.Contains(t, stderr.String(), "validate-only")
	_, statErr := os.Stat(outDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestRunValidatesOptionsBeforeSpecLoad(t *testing.T) {
	cases := []struct {
		name    string
		module  string
		extra   []string
		wantErr string
	}{
		{
			name:    "traversal package base",
			module:  "example.com/svc",
			extra:   []string{"-package-base=../../etc"},
			wantErr: "-package-base",
		},
		{
			name:    "whitespace module",
			module:  "example.com/bad module",
			wantErr: "-module",
		},
		{
			name:   "delegate import collides with opid",
			module: "example.com/svc",
			extra: []string{
				"-handler-mode=delegate",
				"-delegate-import=example.com/svc/biz/opid",
				"-delegate-package=public",
				"-delegate-func=Serve",
			},
			wantErr: "-delegate-import",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			outDir := filepath.Join(dir, "out")
			args := []string{
				"-spec=" + filepath.Join(dir, "missing.yaml"),
				"-out=" + outDir,
				"-module=" + tc.module,
			}
			args = append(args, tc.extra...)
			var stderr bytes.Buffer
			err := run(args, &bytes.Buffer{}, &stderr)
			require.ErrorIs(t, err, generator.ErrInvalidOption)
			assert.Equal(t, exitUsage, exitCode(err))
			assert.Contains(t, stderr.String(), tc.wantErr)
			_, statErr := os.Stat(outDir)
			require.ErrorIs(t, statErr, os.ErrNotExist)
		})
	}
}

func TestRunValidateOnlyWithoutModule(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	err := run([]string{"-spec=" + minimalSpec, "-out=" + outDir, "-validate-only"}, &stdout, &stderr)
	require.NoError(t, err)
	assert.Equal(t, exitOK, exitCode(err))
	assert.Contains(t, stdout.String(), "validation passed")
	assert.Empty(t, stderr.String())
	_, statErr := os.Stat(outDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestRunValidateOnlyDelegateRequiresOperationID(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "noid.yaml")
	require.NoError(t, os.WriteFile(spec, []byte(noOperationIDSpec), 0o644))
	outDir := filepath.Join(dir, "out")
	var stderr bytes.Buffer
	err := run([]string{
		"-spec=" + spec,
		"-out=" + outDir,
		"-module=example.com/svc",
		"-validate-only",
		"-strict=false",
		"-handler-mode=delegate",
		"-delegate-import=example.com/svc/internal/public",
		"-delegate-package=public",
		"-delegate-func=Serve",
	}, &bytes.Buffer{}, &stderr)
	require.Error(t, err)
	assert.Equal(t, exitError, exitCode(err))
	assert.Contains(t, stderr.String(), "delegate mode requires operationId for operation GET /x")
	_, statErr := os.Stat(outDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestResolveVersion(t *testing.T) {
	orig := version
	t.Cleanup(func() { version = orig })

	t.Run("ldflag override wins", func(t *testing.T) {
		version = "v1.2.3"
		assert.Equal(t, "v1.2.3", resolveVersion())
	})

	t.Run("dev sentinel without release build info", func(t *testing.T) {
		version = "dev"
		assert.Equal(t, "dev", resolveVersion())
	})
}

func TestRunMissingOperationIDFailsStrict(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "noid.yaml")
	require.NoError(t, os.WriteFile(spec, []byte(noOperationIDSpec), 0o644))

	err := run([]string{"-spec=" + spec, "-out=" + dir, "-module=example.com/svc"}, &bytes.Buffer{}, &bytes.Buffer{})
	assert.Equal(t, exitError, exitCode(err))
}

func TestRunUnsafeOverwrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "biz", "router")
	require.NoError(t, os.MkdirAll(target, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, "register.go"), []byte("package router // hand written"), 0o644))

	err := run([]string{"-spec=" + minimalSpec, "-out=" + dir, "-module=example.com/svc"}, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorIs(t, err, writer.ErrUnsafeOverwrite)
	assert.Equal(t, exitUnsafeWrite, exitCode(err))
}

func TestRunPreservesGeneratedHandlerEdits(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, run([]string{"-spec=" + minimalSpec, "-out=" + dir, "-module=example.com/svc", "-generate-main"}, &bytes.Buffer{}, &bytes.Buffer{}))

	handlerPath := filepath.Join(dir, "biz", "handler", "users.go")
	b, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	content := string(b)
	assert.Contains(t, content, "func CreateUser(")

	modified := content + "\nfunc customKeep() string { return \"keep\" }\n"
	require.NoError(t, os.WriteFile(handlerPath, []byte(modified), 0o644))

	require.NoError(t, run([]string{"-spec=" + minimalSpec, "-out=" + dir, "-module=example.com/svc", "-generate-main", "-force"}, &bytes.Buffer{}, &bytes.Buffer{}))

	b, err = os.ReadFile(handlerPath)
	require.NoError(t, err)
	final := string(b)
	assert.Contains(t, final, "func customKeep()", "custom code must survive regeneration")
	assert.Equal(t, 1, strings.Count(final, "func CreateUser("), "CreateUser must not be duplicated")
}

func TestRunDelegateModeValidation(t *testing.T) {
	delegateImport := "-delegate-import=example.com/svc/internal/public"
	delegatePkg := "-delegate-package=public"
	delegateFunc := "-delegate-func=Serve"

	cases := []struct {
		name  string
		flags []string
		want  int
	}{
		{"stub default works without delegate flags", nil, exitOK},
		{"valid delegate mode works", []string{"-handler-mode=delegate", delegateImport, delegatePkg, delegateFunc}, exitOK},
		{"missing delegate-import is usage error", []string{"-handler-mode=delegate", delegatePkg, delegateFunc}, exitUsage},
		{"missing delegate-func is usage error", []string{"-handler-mode=delegate", delegateImport, delegatePkg}, exitUsage},
		{"invalid delegate-package is usage error", []string{"-handler-mode=delegate", delegateImport, "-delegate-package=123bad", delegateFunc}, exitUsage},
		{"invalid delegate-func is usage error", []string{"-handler-mode=delegate", delegateImport, delegatePkg, "-delegate-func=123bad"}, exitUsage},
		{"reserved package name is usage error", []string{"-handler-mode=delegate", delegateImport, "-delegate-package=context", delegateFunc}, exitUsage},
		{"reserved ctx package name is usage error", []string{"-handler-mode=delegate", delegateImport, "-delegate-package=ctx", delegateFunc}, exitUsage},
		{"reserved c package name is usage error", []string{"-handler-mode=delegate", delegateImport, "-delegate-package=c", delegateFunc}, exitUsage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"-spec=" + minimalSpec, "-out=" + dir, "-module=example.com/svc"}
			args = append(args, tc.flags...)
			err := run(args, &bytes.Buffer{}, &bytes.Buffer{})
			assert.Equal(t, tc.want, exitCode(err))
		})
	}
}

func TestRunDelegateModeRequiresOperationID(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "noid.yaml")
	require.NoError(t, os.WriteFile(spec, []byte(noOperationIDSpec), 0o644))

	var stderr bytes.Buffer
	err := run([]string{
		"-spec=" + spec,
		"-out=" + dir,
		"-module=example.com/svc",
		"-strict=false",
		"-handler-mode=delegate",
		"-delegate-import=example.com/svc/internal/public",
		"-delegate-package=public",
		"-delegate-func=Serve",
	}, &bytes.Buffer{}, &stderr)
	assert.Equal(t, exitError, exitCode(err))
	assert.Contains(t, stderr.String(), "delegate mode requires operationId")
}

func TestRunPreservedStubReferencingRemovedModelExits3(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "openapi.yaml")
	outDir := filepath.Join(dir, "out")
	require.NoError(t, os.WriteFile(specPath, []byte(removedModelInitialSpec), 0o644))
	require.NoError(t, run([]string{"-spec=" + specPath, "-out=" + outDir, "-module=example.com/svc"}, &bytes.Buffer{}, &bytes.Buffer{}))

	require.NoError(t, os.WriteFile(specPath, []byte(removedModelUpdatedSpec), 0o644))
	var stderr bytes.Buffer
	err := run([]string{"-spec=" + specPath, "-out=" + outDir, "-module=example.com/svc"}, &bytes.Buffer{}, &stderr)
	require.ErrorIs(t, err, writer.ErrUnsafeOverwrite)
	assert.Equal(t, exitUnsafeWrite, exitCode(err))
	assert.Contains(t, stderr.String(), "CreateUserRequest")
}

func TestRunGenerateDirectiveQuotesAndReplays(t *testing.T) {
	repoRoot, err := os.Getwd()
	require.NoError(t, err)
	root := t.TempDir()
	specPath := filepath.Join(root, "api specs", "openapi.yaml")
	specData, err := os.ReadFile(filepath.Join(repoRoot, minimalSpec))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(specPath), 0o755))
	require.NoError(t, os.WriteFile(specPath, specData, 0o644))

	t.Chdir(root)

	args := []string{
		"-spec=api specs/openapi.yaml",
		"-out=service",
		"-module=example.com/service",
		"-package-base=api",
		"-handler-mode=delegate",
		"-delegate-import=example.com/service/internal/public",
		"-delegate-package=public",
		"-delegate-func=Serve",
		"-strict=false",
	}
	require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

	serviceDir := filepath.Join(root, "service")
	genPath := filepath.Join(serviceDir, "generate.go")
	genContent, err := os.ReadFile(genPath)
	require.NoError(t, err)
	directive := string(genContent)
	assert.Contains(t, directive,
		`//go:generate go run github.com/victorzhuk/hz-openapi-gen "-spec=../api specs/openapi.yaml" -out=. -module=example.com/service -package-base=api -handler-mode=delegate -delegate-import=example.com/service/internal/public -delegate-package=public -delegate-func=Serve -strict=false`+"\n")

	binPath := filepath.Join(root, "hz-openapi-gen")
	runGo(t, repoRoot, "build", "-o", binPath, ".")
	replay := strings.Replace(directive, "go run github.com/victorzhuk/hz-openapi-gen", strconv.Quote(binPath), 1)
	require.NoError(t, os.WriteFile(genPath, []byte(replay), 0o644))

	replayedHandler := filepath.Join(serviceDir, "api", "handler", "users.go")
	require.NoError(t, os.Remove(replayedHandler))
	runGo(t, serviceDir, "generate", "generate.go")

	regenerated, err := os.ReadFile(replayedHandler)
	require.NoError(t, err)
	assert.Contains(t, string(regenerated), "public.Serve(")
	assert.Contains(t, string(regenerated), `"example.com/service/api/opid"`)
}

func TestRunDryRunWarnsOnDelegateMarkedHandlerWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	delegateArgs := []string{
		"-spec=" + minimalSpec,
		"-out=" + dir,
		"-module=example.com/service",
		"-handler-mode=delegate",
		"-delegate-import=example.com/service/internal/public",
		"-delegate-package=public",
		"-delegate-func=Serve",
	}
	require.NoError(t, run(delegateArgs, &bytes.Buffer{}, &bytes.Buffer{}))

	handlerPath := filepath.Join(dir, "biz", "handler", "health.go")
	before, err := os.ReadFile(handlerPath)
	require.NoError(t, err)

	var stdout, stderr bytes.Buffer
	err = run([]string{
		"-spec=" + minimalSpec,
		"-out=" + dir,
		"-module=example.com/service",
		"-generate-main",
		"-dry-run",
	}, &stdout, &stderr)
	require.NoError(t, err)
	assert.Contains(t, stderr.String(), "warning:")
	assert.Contains(t, stderr.String(), "GetHealth")

	_, err = os.Stat(filepath.Join(dir, "main.go"))
	require.ErrorIs(t, err, os.ErrNotExist)
	after, err := os.ReadFile(handlerPath)
	require.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestReportResultPrintsSortedRemovals(t *testing.T) {
	t.Run("dry-run", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		reportResult(&stdout, &stderr, config{specPath: minimalSpec, dryRun: true}, openapi.SpecModel{}, writer.Result{
			Removed: []string{"biz/model/b.go", "biz/model/a.go"},
		})
		assert.Contains(t, stdout.String(), "  - biz/model/a.go\n  - biz/model/b.go\n")
	})

	t.Run("written", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		reportResult(&stdout, &stderr, config{specPath: minimalSpec}, openapi.SpecModel{}, writer.Result{
			Removed: []string{"biz/model/b.go", "biz/model/a.go"},
		})
		assert.Contains(t, stdout.String(), "hz-openapi-gen: removed biz/model/a.go\nhz-openapi-gen: removed biz/model/b.go\n")
	})
}

// TestGeneratedServiceCompiles is the real proof: generate a service, then
// build and vet it. Needs the module cache / network, so it is skipped in -short.
func TestGeneratedServiceCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping compile gate in -short mode")
	}
	specs := map[string]string{
		"minimal":  minimalSpec,
		"petstore": "testdata/petstore.yaml",
	}
	for name, spec := range specs {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, run([]string{"-spec=" + spec, "-out=" + dir, "-module=example.com/service", "-generate-main"}, &bytes.Buffer{}, &bytes.Buffer{}))

			runGo(t, dir, "mod", "init", "example.com/service")
			runGo(t, dir, "mod", "tidy")
			runGo(t, dir, "build", "./...")
			runGo(t, dir, "vet", "./...")
		})
	}

	t.Run("delegate", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, run([]string{
			"-spec=" + minimalSpec,
			"-out=" + dir,
			"-module=example.com/service",
			"-generate-main",
			"-handler-mode=delegate",
			"-delegate-import=example.com/service/internal/public",
			"-delegate-package=public",
			"-delegate-func=Serve",
		}, &bytes.Buffer{}, &bytes.Buffer{}))

		delegateDir := filepath.Join(dir, "internal", "public")
		require.NoError(t, os.MkdirAll(delegateDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(delegateDir, "public.go"), []byte(`package public

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func Serve(ctx context.Context, c *app.RequestContext, operationID string) {}
`), 0o644))

		runGo(t, dir, "mod", "init", "example.com/service")
		runGo(t, dir, "mod", "tidy")
		runGo(t, dir, "build", "./...")
		runGo(t, dir, "vet", "./...")
	})

	t.Run("prune stale tag files", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "openapi.yaml")
		outDir := filepath.Join(dir, "service")
		require.NoError(t, os.WriteFile(specPath, []byte(pruneSpecWithAlphaBeta), 0o644))
		args := []string{
			"-spec=" + specPath,
			"-out=" + outDir,
			"-module=example.com/service",
			"-generate-main",
			"-handler-mode=delegate",
			"-delegate-import=example.com/service/internal/public",
			"-delegate-package=public",
			"-delegate-func=Serve",
		}
		require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

		delegateDir := filepath.Join(outDir, "internal", "public")
		require.NoError(t, os.MkdirAll(delegateDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(delegateDir, "public.go"), []byte(`package public

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func Serve(ctx context.Context, c *app.RequestContext, operationID string) {}
`), 0o644))

		manualPath := filepath.Join(outDir, "biz", "model", "manual.go")
		manualContent := []byte("package model\n\ntype Manual struct{}\n")
		require.NoError(t, os.WriteFile(manualPath, manualContent, 0o644))

		staleHandler := filepath.Join(outDir, "biz", "handler", "alpha.go")
		staleModel := filepath.Join(outDir, "biz", "model", "alpha.go")
		_, err := os.Stat(staleHandler)
		require.NoError(t, err)
		_, err = os.Stat(staleModel)
		require.NoError(t, err)

		require.NoError(t, os.WriteFile(specPath, []byte(pruneSpecBetaOnly), 0o644))
		require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

		_, err = os.Stat(staleHandler)
		require.ErrorIs(t, err, os.ErrNotExist)
		_, err = os.Stat(staleModel)
		require.ErrorIs(t, err, os.ErrNotExist)
		_, err = os.Stat(filepath.Join(outDir, "biz", "handler", "beta.go"))
		require.NoError(t, err)
		got, err := os.ReadFile(manualPath)
		require.NoError(t, err)
		assert.Equal(t, manualContent, got)

		runGo(t, outDir, "mod", "init", "example.com/service")
		runGo(t, outDir, "mod", "tidy")
		runGo(t, outDir, "build", "./...")
		runGo(t, outDir, "vet", "./...")
	})
}

func runGo(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "go", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "go %v failed:\n%s", args, out)
}

func TestSpecFromOutDir(t *testing.T) {
	absSpec := filepath.Join(t.TempDir(), "openapi.yaml")
	cases := []struct {
		name     string
		specPath string
		outDir   string
		want     string
	}{
		{"relative spec with dot out is unchanged", "testdata/minimal.yaml", ".", "testdata/minimal.yaml"},
		{"relative spec is rebased to other out dir", "testdata/minimal.yaml", "gen/service", "../../testdata/minimal.yaml"},
		{"absolute spec is unchanged", absSpec, ".", absSpec},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := specFromOutDir(tc.specPath, tc.outDir)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
