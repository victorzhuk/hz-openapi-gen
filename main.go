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
	"path/filepath"
	"regexp"
	"runtime/debug"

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

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("hz-openapi-gen", flag.ContinueOnError)
	fs.SetOutput(stderr)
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
	fs.Usage = func() { usage(stderr, fs) }

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if showVersion {
		fmt.Fprintln(stdout, "hz-openapi-gen "+resolveVersion())
		return exitOK
	}
	if cfg.specPath == "" {
		fmt.Fprintln(stderr, "hz-openapi-gen: -spec is required")
		usage(stderr, fs)
		return exitUsage
	}
	if cfg.module == "" && !cfg.validateOnly {
		fmt.Fprintln(stderr, "hz-openapi-gen: -module is required (unless -validate-only)")
		usage(stderr, fs)
		return exitUsage
	}

	mode := generator.HandlerMode(cfg.handlerMode)
	switch mode {
	case generator.HandlerModeStub, generator.HandlerModeDelegate:
	default:
		fmt.Fprintln(stderr, "hz-openapi-gen: -handler-mode must be stub or delegate")
		usage(stderr, fs)
		return exitUsage
	}

	if mode == generator.HandlerModeDelegate {
		if cfg.delegateImport == "" {
			fmt.Fprintln(stderr, "hz-openapi-gen: -delegate-import is required in delegate mode")
			usage(stderr, fs)
			return exitUsage
		}
		if cfg.delegateFunc == "" {
			fmt.Fprintln(stderr, "hz-openapi-gen: -delegate-func is required in delegate mode")
			usage(stderr, fs)
			return exitUsage
		}
		if !isIdentifier(cfg.delegatePackage) {
			fmt.Fprintln(stderr, "hz-openapi-gen: -delegate-package must be a valid Go identifier")
			usage(stderr, fs)
			return exitUsage
		}
		if !isIdentifier(cfg.delegateFunc) {
			fmt.Fprintln(stderr, "hz-openapi-gen: -delegate-func must be a valid Go identifier")
			usage(stderr, fs)
			return exitUsage
		}
		switch cfg.delegatePackage {
		case "context", "app", "consts", "opid", "ctx", "c":
			fmt.Fprintf(stderr, "hz-openapi-gen: -delegate-package %q is reserved\n", cfg.delegatePackage)
			usage(stderr, fs)
			return exitUsage
		}
	}

	data, err := os.ReadFile(cfg.specPath)
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: read spec: %v\n", err)
		return exitError
	}

	doc, err := openapi.Load(data)
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return exitError
	}

	var diags diag.Set
	spec := openapi.Extract(doc, openapi.ExtractOptions{Strict: cfg.strict}, &diags)

	if cfg.validateOnly {
		diags.Report(stderr)
		if diags.HasErrors() {
			return exitError
		}
		fmt.Fprintf(stdout, "validation passed: %d operations, %d schemas, %d warnings\n",
			len(spec.Operations), len(spec.Models), len(diags.Warnings()))
		return exitOK
	}

	diags.Report(stderr)
	if diags.HasErrors() {
		return exitError
	}

	specPath, err := specFromOutDir(cfg.specPath, cfg.outDir)
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: resolve spec path: %v\n", err)
		return exitError
	}

	files, err := generator.Generate(spec, generator.Options{
		Module:                  cfg.module,
		PackageBase:             cfg.packageBase,
		SpecPath:                specPath,
		GenerateMain:            cfg.generateMain,
		GenerateGoGenerate:      cfg.generateGoGenerate,
		HandlerMode:             mode,
		DelegateImport:          cfg.delegateImport,
		DelegatePackage:         cfg.delegatePackage,
		DelegateFunc:            cfg.delegateFunc,
		AllowMissingOperationID: !cfg.strict,
	})
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		return exitError
	}

	res, err := writer.Write(files, writer.Options{OutDir: cfg.outDir, DryRun: cfg.dryRun, Force: cfg.force})
	if err != nil {
		fmt.Fprintf(stderr, "hz-openapi-gen: %v\n", err)
		if errors.Is(err, writer.ErrUnsafeOverwrite) {
			return exitUnsafeWrite
		}
		return exitError
	}

	reportResult(stdout, stderr, cfg, spec, res)
	return exitOK
}

func reportResult(stdout, stderr io.Writer, cfg config, spec openapi.SpecModel, res writer.Result) {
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
		return specPath, nil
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
	return rel, nil
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func isIdentifier(s string) bool {
	return identRe.MatchString(s)
}
