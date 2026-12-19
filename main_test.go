package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

const collidingRoutesSpec = `openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /users/{id}:
    get: {operationId: getUserA, responses: {'200': {description: ok}}}
  /users/{userId}:
    get: {operationId: getUserB, responses: {'200': {description: ok}}}
`

const distinctMethodsSpec = `openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /users/{id}:
    get: {operationId: getUser, responses: {'200': {description: ok}}}
    delete: {operationId: deleteUser, responses: {'200': {description: ok}}}
`

const schemaOnlySpec = `openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths: {}
components:
  schemas:
    Status: {type: string, enum: [active, inactive]}
    Seen:
      type: object
      description: When each id was last seen.
      additionalProperties: {type: string, format: date-time}
`

const timeContainerSpec = `openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /events:
    post:
      operationId: createEvent
      tags: [events]
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Event'}
      responses: {'200': {description: ok}}
components:
  schemas:
    Event:
      type: object
      required: [seen]
      properties:
        seen: {type: object, additionalProperties: {type: string, format: date-time}}
        grid: {type: array, items: {type: array, items: {type: string, format: date-time}}}
        stamps: {$ref: '#/components/schemas/Stamps'}
        note:
          type: string
          description: |
            Free text.
            //go:generate not a directive
    Stamps:
      type: array
      items: {type: string, format: date-time}
`

func writeSpec(t *testing.T, dir, content string) string {
	t.Helper()
	p := filepath.Join(dir, "openapi.yaml")
	require.NoError(t, os.WriteFile(p, []byte(content), 0o644))
	return p
}

func assertNoDir(t *testing.T, p string) {
	t.Helper()
	_, err := os.Stat(p)
	require.ErrorIs(t, err, os.ErrNotExist, "%s must not exist", p)
}

func TestRunDuplicateRouteBlocksEvenWhenRelaxed(t *testing.T) {
	spec := writeSpec(t, t.TempDir(), collidingRoutesSpec)

	t.Run("validate-only", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "out")
		var stderr bytes.Buffer
		err := run([]string{"-spec=" + spec, "-out=" + outDir, "-validate-only", "-strict=false"}, &bytes.Buffer{}, &stderr)
		assert.Equal(t, exitError, exitCode(err))
		assert.Contains(t, stderr.String(), "DUPLICATE_ROUTE: GET /users/{userId}")
		assertNoDir(t, outDir)
	})

	t.Run("generate", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "out")
		var stderr bytes.Buffer
		err := run([]string{"-spec=" + spec, "-out=" + outDir, "-module=example.com/svc", "-strict=false"}, &bytes.Buffer{}, &stderr)
		assert.Equal(t, exitError, exitCode(err))
		assert.Contains(t, stderr.String(), "DUPLICATE_ROUTE")
		assertNoDir(t, outDir)
	})
}

func TestRunDistinctMethodsRegisterIndependently(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpec(t, dir, distinctMethodsSpec)
	outDir := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	require.NoError(t, run([]string{"-spec=" + spec, "-out=" + outDir, "-module=example.com/svc"}, &stdout, &stderr))
	assert.NotContains(t, stderr.String(), "DUPLICATE_ROUTE")
	assert.Contains(t, stdout.String(), "extracted 2 operations")

	router, err := os.ReadFile(filepath.Join(outDir, "biz", "router", "register.go"))
	require.NoError(t, err)
	assert.Contains(t, string(router), `h.GET("/users/:id", handler.GetUser)`)
	assert.Contains(t, string(router), `h.DELETE("/users/:id", handler.DeleteUser)`)
}

func TestRunSeparatesLoaderAndExtractorFailures(t *testing.T) {
	specs := map[string]struct {
		content  string
		reported string
	}{
		"malformed yaml": {"openapi: [unclosed", "parse openapi document"},
		"unresolved reference": {`openapi: 3.0.3
info: {title: t, version: 1.0.0}
paths:
  /x:
    get:
      responses:
        '200':
          $ref: '#/components/responses/Missing'
`, "build openapi 3.x model"},
		"missing operationId": {noOperationIDSpec, "OPENAPI_OPERATION_ID_MISSING"},
		"colliding routes":    {collidingRoutesSpec, "DUPLICATE_ROUTE"},
	}
	for name, tc := range specs {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			spec := writeSpec(t, dir, tc.content)
			outDir := filepath.Join(dir, "out")
			var stderr bytes.Buffer
			err := run([]string{"-spec=" + spec, "-out=" + outDir, "-module=example.com/svc"}, &bytes.Buffer{}, &stderr)
			assert.Equal(t, exitError, exitCode(err))
			assert.Contains(t, stderr.String(), tc.reported)
			if strings.Contains(tc.reported, "openapi") {
				assert.NotContains(t, stderr.String(), "validation failed", "a load failure must not look like a diagnostic report")
			}
			assertNoDir(t, outDir)
		})
	}
}

func delegateArgs(spec, outDir, module string) []string {
	return []string{
		"-spec=" + spec,
		"-out=" + outDir,
		"-module=" + module,
		"-handler-mode=delegate",
		"-delegate-import=" + module + "/internal/public",
		"-delegate-package=public",
		"-delegate-func=Serve",
	}
}

const delegateSource = `package %s

import (
	"context"

	"github.com/cloudwego/hertz/pkg/app"
)

func Serve(ctx context.Context, c *app.RequestContext, operationID string) {}
`

func writeDelegate(t *testing.T, outDir, packageName string) {
	t.Helper()
	dir := filepath.Join(outDir, "internal", "public")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "public.go"), fmt.Appendf(nil, delegateSource, packageName), 0o644))
}

func TestRunPopulatedDelegateBecomesEmpty(t *testing.T) {
	dir := t.TempDir()
	minimal, err := os.ReadFile(minimalSpec)
	require.NoError(t, err)
	specPath := writeSpec(t, dir, string(minimal))
	outDir := filepath.Join(dir, "service")
	args := delegateArgs(specPath, outDir, "example.com/service")
	require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

	const opidPath = "biz/opid/opid.go"
	opidFile := filepath.Join(outDir, "biz", "opid", "opid.go")
	generated, err := os.ReadFile(opidFile)
	require.NoError(t, err)
	unrelatedDir := filepath.Join(outDir, "biz", "opid")
	require.NoError(t, os.WriteFile(filepath.Join(unrelatedDir, "notes.txt"), []byte("keep"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outDir, "biz", "model", "manual.go"), []byte("package model\n\ntype Manual struct{}\n"), 0o644))

	require.NoError(t, os.WriteFile(specPath, []byte(schemaOnlySpec), 0o644))

	var stdout, stderr bytes.Buffer
	require.NoError(t, run(append(slices.Clone(args), "-dry-run"), &stdout, &stderr))
	assert.Contains(t, stdout.String(), "  - "+opidPath+"\n")
	assert.Contains(t, stdout.String(), "  - biz/handler/health.go\n")
	after, err := os.ReadFile(opidFile)
	require.NoError(t, err, "dry-run must leave the constants file in place")
	assert.Equal(t, generated, after)

	stdout.Reset()
	require.NoError(t, run(args, &stdout, &bytes.Buffer{}))
	assert.Contains(t, stdout.String(), "removed "+opidPath+"\n")
	assertNoDir(t, opidFile)
	assertNoDir(t, filepath.Join(outDir, "biz", "handler", "health.go"))
	notes, err := os.ReadFile(filepath.Join(unrelatedDir, "notes.txt"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(notes))
	_, err = os.Stat(filepath.Join(outDir, "biz", "model", "manual.go"))
	require.NoError(t, err)

	stdout.Reset()
	require.NoError(t, run(args, &stdout, &bytes.Buffer{}))
	assert.NotContains(t, stdout.String(), "removed ")

	t.Run("empty service compiles", func(t *testing.T) {
		if testing.Short() {
			t.Skip("skipping compile gate in -short mode")
		}
		writeDelegate(t, outDir, "public")
		runGo(t, outDir, "mod", "init", "example.com/service")
		runGo(t, outDir, "mod", "tidy")
		runGo(t, outDir, "build", "./...")
		runGo(t, outDir, "vet", "./...")
	})
}

func TestRunEmptyDelegateKeepsHandWrittenConstants(t *testing.T) {
	dir := t.TempDir()
	specPath := writeSpec(t, dir, schemaOnlySpec)
	outDir := filepath.Join(dir, "service")
	opidFile := filepath.Join(outDir, "biz", "opid", "opid.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(opidFile), 0o755))
	handWritten := []byte("package opid\n\nconst Custom = \"custom\"\n")
	require.NoError(t, os.WriteFile(opidFile, handWritten, 0o644))

	args := delegateArgs(specPath, outDir, "example.com/service")
	var stdout bytes.Buffer
	require.NoError(t, run(append(slices.Clone(args), "-force"), &stdout, &bytes.Buffer{}))
	assert.NotContains(t, stdout.String(), "removed")
	got, err := os.ReadFile(opidFile)
	require.NoError(t, err)
	assert.Equal(t, handWritten, got)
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

func TestRunBindsJSONBodyWithCharsetParameter(t *testing.T) {
	const spec = `openapi: 3.0.3
info: {title: Charset API, version: 1.0.0}
paths:
  /pets:
    post:
      operationId: createPet
      tags: [pets]
      requestBody:
        required: true
        content:
          application/json; charset=utf-8:
            schema:
              $ref: '#/components/schemas/Pet'
      responses:
        '201':
          description: Created
components:
  schemas:
    Pet:
      type: object
      required: [name]
      properties:
        name:
          type: string
`
	dir := t.TempDir()
	specPath := writeSpec(t, dir, spec)
	outDir := filepath.Join(dir, "out")
	var stderr bytes.Buffer
	err := run([]string{"-spec=" + specPath, "-out=" + outDir, "-module=example.com/service"}, &bytes.Buffer{}, &stderr)
	require.NoError(t, err)
	assert.Empty(t, stderr.String())

	handler, err := os.ReadFile(filepath.Join(outDir, "biz", "handler", "pets.go"))
	require.NoError(t, err)
	assert.Contains(t, string(handler), "var req model.Pet")
}

func TestRunGenerateDirectiveReplaysDollarPath(t *testing.T) {
	repoRoot, err := os.Getwd()
	require.NoError(t, err)
	root := t.TempDir()
	specPath := filepath.Join(root, "api $v1", "openapi.yaml")
	specData, err := os.ReadFile(filepath.Join(repoRoot, minimalSpec))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(specPath), 0o755))
	require.NoError(t, os.WriteFile(specPath, specData, 0o644))

	t.Chdir(root)

	args := []string{
		"-spec=api $v1/openapi.yaml",
		"-out=service",
		"-module=example.com/service",
	}
	require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

	serviceDir := filepath.Join(root, "service")
	genPath := filepath.Join(serviceDir, "generate.go")
	genContent, err := os.ReadFile(genPath)
	require.NoError(t, err)
	directive := string(genContent)
	assert.Contains(t, directive, `"-spec=../api ${DOLLAR}v1/openapi.yaml"`)

	binPath := filepath.Join(root, "hz-openapi-gen")
	runGo(t, repoRoot, "build", "-o", binPath, ".")
	replay := strings.Replace(directive, "go run github.com/victorzhuk/hz-openapi-gen", strconv.Quote(binPath), 1)
	require.NoError(t, os.WriteFile(genPath, []byte(replay), 0o644))

	replayedHandler := filepath.Join(serviceDir, "biz", "handler", "users.go")
	require.NoError(t, os.Remove(replayedHandler))
	runGo(t, serviceDir, "generate", "generate.go")

	regenerated, err := os.ReadFile(replayedHandler)
	require.NoError(t, err)
	assert.Contains(t, string(regenerated), "func CreateUser(")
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

// Risk not covered elsewhere: a dry run that prints a partial or unsorted
// plan, or that creates the output tree, looks like a correct preview.
func TestRunDryRunPrintsSortedPlanAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpec(t, dir, pruneSpecWithAlphaBeta)
	outDir := filepath.Join(dir, "out")
	args := delegateArgs(spec, outDir, "example.com/service")
	args = append(args, "-generate-main", "-dry-run")

	var stdout, stderr bytes.Buffer
	require.NoError(t, run(args, &stdout, &stderr))
	assert.Empty(t, stderr.String())

	want := fmt.Sprintf(`hz-openapi-gen: loaded %s
hz-openapi-gen: extracted 2 operations, 2 schemas
hz-openapi-gen: dry-run (no files written)
planned files:
  + biz/handler/alpha.go
  + biz/handler/beta.go
  + biz/model/alpha.go
  + biz/model/beta.go
  + biz/opid/opid.go
  + biz/router/register.go
  + generate.go
  + main.go
`, spec)
	assert.Equal(t, want, stdout.String())
	assertNoDir(t, outDir)

	stdout.Reset()
	require.NoError(t, run(args, &stdout, &bytes.Buffer{}))
	assert.Equal(t, want, stdout.String(), "a repeated dry run must report the same plan")
}

func TestReportResultPrintsSortedRemovals(t *testing.T) {
	t.Run("dry-run", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		reportResult(&stdout, &stderr, config{specPath: minimalSpec, dryRun: true}, openapi.SpecModel{}, writer.Result{
			Removed: []string{"biz/model/a.go", "biz/model/b.go"},
		})
		assert.Contains(t, stdout.String(), "  - biz/model/a.go\n  - biz/model/b.go\n")
	})

	t.Run("written", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		reportResult(&stdout, &stderr, config{specPath: minimalSpec}, openapi.SpecModel{}, writer.Result{
			Removed: []string{"biz/model/a.go", "biz/model/b.go"},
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

	build := func(t *testing.T, dir, module string) {
		t.Helper()
		runGo(t, dir, "mod", "init", module)
		runGo(t, dir, "mod", "tidy")
		runGo(t, dir, "build", "./...")
		runGo(t, dir, "vet", "./...")
	}
	module := "example.com/service"

	t.Run("stub op moves to another tag file", func(t *testing.T) {
		dir := t.TempDir()
		specPath := writeSpec(t, dir, pruneSpecWithAlphaBeta)
		outDir := filepath.Join(dir, "service")
		args := []string{"-spec=" + specPath, "-out=" + outDir, "-module=" + module, "-generate-main"}
		require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

		alphaPath := filepath.Join(outDir, "biz", "handler", "alpha.go")
		alphaBefore, err := os.ReadFile(alphaPath)
		require.NoError(t, err)

		moved := strings.Replace(pruneSpecWithAlphaBeta, "tags: [alpha]", "tags: [beta]", 1)
		require.NoError(t, os.WriteFile(specPath, []byte(moved), 0o644))
		var stderr bytes.Buffer
		require.NoError(t, run(args, &bytes.Buffer{}, &stderr))
		assert.Contains(t, stderr.String(), "GetAlpha")
		assert.Contains(t, stderr.String(), "biz/handler/alpha.go")

		alphaAfter, err := os.ReadFile(alphaPath)
		require.NoError(t, err)
		assert.Equal(t, alphaBefore, alphaAfter)

		betaContent, err := os.ReadFile(filepath.Join(outDir, "biz", "handler", "beta.go"))
		require.NoError(t, err)
		assert.NotContains(t, string(betaContent), "func GetAlpha")

		build(t, outDir, module)
	})

	t.Run("stub op moves to a new tag file", func(t *testing.T) {
		dir := t.TempDir()
		specPath := writeSpec(t, dir, pruneSpecWithAlphaBeta)
		outDir := filepath.Join(dir, "service")
		args := []string{"-spec=" + specPath, "-out=" + outDir, "-module=" + module, "-generate-main"}
		require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))

		alphaPath := filepath.Join(outDir, "biz", "handler", "alpha.go")
		alphaBefore, err := os.ReadFile(alphaPath)
		require.NoError(t, err)

		moved := strings.Replace(pruneSpecWithAlphaBeta, "tags: [alpha]", "tags: [gamma]", 1)
		require.NoError(t, os.WriteFile(specPath, []byte(moved), 0o644))
		var stderr bytes.Buffer
		require.NoError(t, run(args, &bytes.Buffer{}, &stderr))
		assert.Contains(t, stderr.String(), "GetAlpha")
		assert.Contains(t, stderr.String(), "biz/handler/alpha.go")

		alphaAfter, err := os.ReadFile(alphaPath)
		require.NoError(t, err)
		assert.Equal(t, alphaBefore, alphaAfter)
		alpha := string(alphaAfter)
		assert.Contains(t, alpha, "func GetAlpha", "the existing function must remain in the old file")

		_, statErr := os.Stat(filepath.Join(outDir, "biz", "handler", "gamma.go"))
		require.ErrorIs(t, statErr, os.ErrNotExist, "no file is written when every function is declared elsewhere")

		build(t, outDir, module)
	})

	t.Run("empty stub", func(t *testing.T) {
		dir := t.TempDir()
		specPath := writeSpec(t, dir, schemaOnlySpec)
		outDir := filepath.Join(dir, "service")
		require.NoError(t, run([]string{"-spec=" + specPath, "-out=" + outDir, "-module=" + module, "-generate-main"}, &bytes.Buffer{}, &bytes.Buffer{}))
		assertNoDir(t, filepath.Join(outDir, "biz", "handler"))
		build(t, outDir, module)
	})

	t.Run("empty delegate", func(t *testing.T) {
		dir := t.TempDir()
		specPath := writeSpec(t, dir, schemaOnlySpec)
		outDir := filepath.Join(dir, "service")
		require.NoError(t, run(delegateArgs(specPath, outDir, module), &bytes.Buffer{}, &bytes.Buffer{}))
		assertNoDir(t, filepath.Join(outDir, "biz", "opid", "opid.go"))
		writeDelegate(t, outDir, "public")
		build(t, outDir, module)
	})

	t.Run("custom base", func(t *testing.T) {
		dir := t.TempDir()
		outDir := filepath.Join(dir, "service")
		require.NoError(t, run([]string{
			"-spec=" + minimalSpec,
			"-out=" + outDir,
			"-module=" + module,
			"-package-base=api/v1",
			"-generate-main",
		}, &bytes.Buffer{}, &bytes.Buffer{}))
		_, err := os.Stat(filepath.Join(outDir, "api", "v1", "router", "register.go"))
		require.NoError(t, err)
		build(t, outDir, module)
	})

	t.Run("delegate package declares another name", func(t *testing.T) {
		dir := t.TempDir()
		outDir := filepath.Join(dir, "service")
		args := delegateArgs(minimalSpec, outDir, module)
		require.NoError(t, run(args, &bytes.Buffer{}, &bytes.Buffer{}))
		writeDelegate(t, outDir, "gateway")
		build(t, outDir, module)
	})

	t.Run("container time imports", func(t *testing.T) {
		dir := t.TempDir()
		specPath := writeSpec(t, dir, timeContainerSpec)
		outDir := filepath.Join(dir, "service")
		require.NoError(t, run([]string{"-spec=" + specPath, "-out=" + outDir, "-module=" + module, "-generate-main"}, &bytes.Buffer{}, &bytes.Buffer{}))
		for _, model := range []string{"event.go", "stamps.go"} {
			src, err := os.ReadFile(filepath.Join(outDir, "biz", "model", model))
			require.NoError(t, err)
			assert.Contains(t, string(src), "import \"time\"", model)
		}
		src, err := os.ReadFile(filepath.Join(outDir, "biz", "model", "event.go"))
		require.NoError(t, err)
		assert.Contains(t, string(src), "// Free text. //go:generate not a directive\n\tNote string")
		build(t, outDir, module)
	})
}

func runGo(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", args...)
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
