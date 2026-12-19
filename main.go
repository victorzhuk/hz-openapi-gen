// Command hz-openapi-gen generates CloudWeGo Hertz server scaffold code
// (router, handler stubs, model structs) directly from an OpenAPI 3.x document.
//
// OpenAPI is the source of truth; the generator does not route the spec through
// hz, thriftgo, or protoc.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/victorzhuk/hz-openapi-gen/internal/diag"
	"github.com/victorzhuk/hz-openapi-gen/internal/generator"
	"github.com/victorzhuk/hz-openapi-gen/internal/openapi"
	"github.com/victorzhuk/hz-openapi-gen/internal/writer"
)

// Exit codes (per spec).
const (
	exitOK          = 0
	exitError       = 1 // parse / validation / generation error
	exitUsage       = 2 // CLI usage error
	exitUnsafeWrite = 3 // refused to overwrite a non-generated file
)

var version = "dev"

// resolveVersion prefers the ldflag-injected version (make build/install) and
// otherwise reads the module version Go bakes into go-install builds.
func resolveVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

type config struct {
	specPath           string
	outDir             string
	module             string
	packageBase        string
	dryRun             bool
	validateOnly       bool
	generateMain       bool
	generateGoGenerate bool
	force              bool
	strict             bool
	handlerMode        string
	delegateImport     string
	delegatePackage    string
	delegateFunc       string
}

type usageError struct {
	err error
}

func (e usageError) Error() string { return e.err.Error() }

func (e usageError) Unwrap() error { return e.err }

func main() {
	os.Exit(exitCode(run(os.Args[1:], os.Stdout, os.Stderr)))
}

func exitCode(err error) int {
	if err == nil {
		return exitOK
	}
	var ue usageError
	switch {
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case errors.As(err, &ue):
		return exitUsage
	case errors.Is(err, generator.ErrInvalidOption):
		return exitUsage
	case errors.Is(err, writer.ErrUnsafeOverwrite):
		return exitUnsafeWrite
	default:
		return exitError
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("hz-openapi-gen", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {}
	var cfg config
	var showVersion bool
	fs.StringVar(&cfg.specPath, "spec", "", "path to the OpenAPI 3.x YAML/JSON file (required)")
	fs.StringVar(&cfg.outDir, "out", ".", "output root directory for generated files")
	fs.StringVar(&cfg.module, "module", "", "Go module path of the target service (required unless -validate-only)")
	fs.StringVar(&cfg.packageBase, "package-base", "biz", "base package folder for generated code")
	fs.BoolVar(&cfg.dryRun, "dry-run", false, "print the generation plan without writing files")
	fs.BoolVar(&cfg.validateOnly, "validate-only", false, "validate the spec without generating files")
	fs.BoolVar(&cfg.generateMain, "generate-main", false, "generate a minimal main.go if missing")
	fs.BoolVar(&cfg.generateGoGenerate, "generate-go-generate", true, "generate generate.go with a go:generate directive")
	fs.BoolVar(&cfg.force, "force", false, "allow overwriting non-generated files")
	fs.BoolVar(&showVersion, "version", false, "print version and exit")
	fs.BoolVar(&cfg.strict, "strict", true, "treat missing operationIds as errors")
	fs.StringVar(&cfg.handlerMode, "handler-mode", "stub", "handler generation mode: stub or delegate")
	fs.StringVar(&cfg.delegateImport, "delegate-import", "", "import path for the delegate package (required in delegate mode)")
	fs.StringVar(&cfg.delegatePackage, "delegate-package", "", "package alias/name for the delegate import (required in delegate mode)")
	fs.StringVar(&cfg.delegateFunc, "delegate-func", "", "delegate function name (required in delegate mode)")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			usage(stdout, fs)
			return fmt.Errorf("parse flags: %w", err)
		}
		usage(stderr, fs)
		return usageError{err}
	}
	if fs.NArg() > 0 {
		err := fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		usage(stderr, fs)
		return usageError{err}
	}
	if showVersion {
		fmt.Fprintln(stdout, "hz-openapi-gen "+resolveVersion())
		return nil
	}

	mode := generator.HandlerMode(cfg.handlerMode)
	opts := generator.Options{
		Module:                  cfg.module,
		PackageBase:             cfg.packageBase,
		GenerateMain:            cfg.generateMain,
		GenerateGoGenerate:      cfg.generateGoGenerate,
		HandlerMode:             mode,
		DelegateImport:          cfg.delegateImport,
		DelegatePackage:         cfg.delegatePackage,
		DelegateFunc:            cfg.delegateFunc,
		AllowMissingOperationID: !cfg.strict,
	}
	if err := generator.ValidateOptions(opts); err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		usage(stderr, fs)
		return fmt.Errorf("validate options: %w", err)
	}
	if cfg.specPath == "" {
		err := errors.New("-spec is required")
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		usage(stderr, fs)
		return usageError{err}
	}
	if cfg.module == "" && !cfg.validateOnly {
		err := errors.New("-module is required (unless -validate-only)")
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		usage(stderr, fs)
		return usageError{err}
	}

	data, err := os.ReadFile(cfg.specPath)
	if err != nil {
		err = fmt.Errorf("read spec: %w", err)
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return err
	}

	doc, err := openapi.Load(data)
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return fmt.Errorf("load spec: %w", err)
	}

	var diags diag.Set
	spec := openapi.Extract(doc, openapi.ExtractOptions{Strict: cfg.strict}, &diags)

	if cfg.validateOnly {
		diags.Report(stderr)
		if diags.HasErrors() {
			return errors.New("validation failed")
		}
		if err := generator.ValidateOperations(spec, mode); err != nil {
			fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
			return fmt.Errorf("validate operations: %w", err)
		}
		fmt.Fprintf(stdout, "validation passed: %d operations, %d schemas, %d warnings\n",
			len(spec.Operations), len(spec.Models), len(diags.Warnings()))
		return nil
	}

	diags.Report(stderr)
	if diags.HasErrors() {
		return errors.New("validation failed")
	}

	specPath, err := specFromOutDir(cfg.specPath, cfg.outDir)
	if err != nil {
		err = fmt.Errorf("resolve spec path: %w", err)
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return err
	}
	opts.SpecPath = specPath

	files, err := generator.Generate(spec, opts)
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return fmt.Errorf("generate files: %w", err)
	}

	base := cfg.packageBase
	if base == "" {
		base = "biz"
	}
	owned := []string{path.Join(base, "model")}
	var stale []string
	if mode == generator.HandlerModeDelegate {
		owned = append(owned, path.Join(base, "handler"))
		if len(spec.Operations) == 0 {
			stale = append(stale, path.Join(base, "opid", "opid.go"))
		}
	}
	res, err := writer.Write(files, writer.Options{
		OutDir:         cfg.outDir,
		DryRun:         cfg.dryRun,
		Force:          cfg.force,
		OwnedCoverDirs: owned,
		StaleFiles:     stale,
	})
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return fmt.Errorf("write files: %w", err)
	}

	reportResult(stdout, stderr, cfg, spec, res)
	return nil
}

func reportResult(stdout, stderr io.Writer, cfg config, spec openapi.SpecModel, res writer.Result) {
	sort.Strings(res.Removed)

	fmt.Fprintf(stdout, "hz-openapi-gen: loaded %s\n", cfg.specPath)
	fmt.Fprintf(stdout, "hz-openapi-gen: extracted %d operations, %d schemas\n", len(spec.Operations), len(spec.Models))

	if cfg.dryRun {
		fmt.Fprintln(stdout, "hz-openapi-gen: dry-run (no files written)")
		fmt.Fprintln(stdout, "planned files:")
		for _, p := range res.Added {
			fmt.Fprintf(stdout, "  + %s\n", p)
		}
		for _, p := range res.Changed {
			fmt.Fprintf(stdout, "  ~ %s\n", p)
		}
		for _, p := range res.Unchanged {
			fmt.Fprintf(stdout, "  = %s\n", p)
		}
		for _, p := range res.Skipped {
			fmt.Fprintf(stdout, "  (skip) %s\n", p)
		}
		for _, p := range res.Removed {
			fmt.Fprintf(stdout, "  - %s\n", p)
		}
		for _, w := range res.Warnings {
			fmt.Fprintf(stderr, "hz-openapi-gen: warning: %s\n", w)
		}
		return
	}

	for _, p := range res.Added {
		fmt.Fprintf(stdout, "hz-openapi-gen: wrote %s\n", p)
	}
	for _, p := range res.Changed {
		fmt.Fprintf(stdout, "hz-openapi-gen: updated %s\n", p)
	}
	for _, p := range res.Skipped {
		fmt.Fprintf(stdout, "hz-openapi-gen: skipped %s (exists, not generated)\n", p)
	}
	for _, p := range res.Removed {
		fmt.Fprintf(stdout, "hz-openapi-gen: removed %s\n", p)
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(stderr, "hz-openapi-gen: warning: %s\n", w)
	}
	fmt.Fprintln(stdout, "hz-openapi-gen: done")
}

func usage(w io.Writer, fs *flag.FlagSet) {
	fmt.Fprintln(w, "hz-openapi-gen generates CloudWeGo Hertz scaffold code from an OpenAPI 3.x spec.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  hz-openapi-gen -spec=api/openapi.yaml -out=. -module=example.com/service")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fs.SetOutput(w)
	fs.PrintDefaults()
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  hz-openapi-gen -spec=api/openapi.yaml -validate-only")
	fmt.Fprintln(w, "  hz-openapi-gen -spec=api/openapi.yaml -out=. -module=example.com/service -dry-run")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Exit codes: 0 ok, 1 parse/validation/generation error, 2 usage error, 3 unsafe overwrite prevented")
}

func specFromOutDir(specPath, outDir string) (string, error) {
	if filepath.IsAbs(specPath) {
		return filepath.ToSlash(specPath), nil
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return "", fmt.Errorf("resolve output dir %s: %w", outDir, err)
	}
	absSpec, err := filepath.Abs(specPath)
	if err != nil {
		return "", fmt.Errorf("resolve spec path %s: %w", specPath, err)
	}
	rel, err := filepath.Rel(absOut, absSpec)
	if err != nil {
		return "", fmt.Errorf("rebase spec path %s onto %s: %w", specPath, outDir, err)
	}
	return filepath.ToSlash(rel), nil
}
