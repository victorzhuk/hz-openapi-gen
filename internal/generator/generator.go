package generator

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/token"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/victorzhuk/hz-openapi-gen/internal/openapi"
)

const generatorModule = "github.com/victorzhuk/hz-openapi-gen"

var ErrInvalidOption = errors.New("invalid option")

// DefaultPackageBase is the package base used when the option is empty.
const DefaultPackageBase = "biz"

var reservedHandlerImportNames = map[string]bool{
	"context": true,
	"app":     true,
	"consts":  true,
	"opid":    true,
	"ctx":     true,
	"c":       true,
}

func hasInvalidPathRune(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' || r == '\'' || r == '`' {
			return true
		}
	}
	return false
}

func validatePackageBase(base string) error {
	if base == "" {
		return nil
	}
	if !filepath.IsLocal(filepath.FromSlash(base)) {
		return fmt.Errorf("%w: -package-base must be a relative path inside the output tree", ErrInvalidOption)
	}
	for seg := range strings.SplitSeq(base, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: -package-base must not contain empty or traversal segments", ErrInvalidOption)
		}
		for _, r := range seg {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".-+~_", r) {
				return fmt.Errorf("%w: -package-base segments may only contain letters, digits, and . - + ~ _", ErrInvalidOption)
			}
		}
	}
	return nil
}

func hasEmptyPathSegment(p string) bool {
	return slices.Contains(strings.Split(p, "/"), "")
}

func ValidateOptions(opts Options) error {
	if opts.HandlerMode != "" && opts.HandlerMode != HandlerModeStub && opts.HandlerMode != HandlerModeDelegate {
		return fmt.Errorf("%w: unknown handler mode %q", ErrInvalidOption, opts.HandlerMode)
	}
	if opts.Module != "" && hasInvalidPathRune(opts.Module) {
		return fmt.Errorf("%w: -module must not contain whitespace, quotes, or control characters", ErrInvalidOption)
	}
	if opts.Module != "" && hasEmptyPathSegment(opts.Module) {
		return fmt.Errorf("%w: -module must not contain empty path segments", ErrInvalidOption)
	}
	if err := validatePackageBase(opts.PackageBase); err != nil {
		return err
	}
	if opts.HandlerMode != HandlerModeDelegate {
		return nil
	}
	if opts.DelegateImport == "" {
		return fmt.Errorf("%w: -delegate-import is required in delegate mode", ErrInvalidOption)
	}
	if hasInvalidPathRune(opts.DelegateImport) {
		return fmt.Errorf("%w: -delegate-import must not contain whitespace, quotes, or control characters", ErrInvalidOption)
	}
	if hasEmptyPathSegment(opts.DelegateImport) {
		return fmt.Errorf("%w: -delegate-import must not contain empty path segments", ErrInvalidOption)
	}
	if opts.DelegatePackage == "" {
		return fmt.Errorf("%w: -delegate-package is required in delegate mode", ErrInvalidOption)
	}
	if !token.IsIdentifier(opts.DelegatePackage) || opts.DelegatePackage == "_" {
		return fmt.Errorf("%w: -delegate-package must be a valid Go identifier", ErrInvalidOption)
	}
	if reservedHandlerImportNames[opts.DelegatePackage] {
		return fmt.Errorf("%w: -delegate-package %q is reserved", ErrInvalidOption, opts.DelegatePackage)
	}
	if opts.DelegateFunc == "" {
		return fmt.Errorf("%w: -delegate-func is required in delegate mode", ErrInvalidOption)
	}
	if !token.IsIdentifier(opts.DelegateFunc) || !token.IsExported(opts.DelegateFunc) {
		return fmt.Errorf("%w: -delegate-func must be an exported Go identifier", ErrInvalidOption)
	}
	if opts.Module != "" {
		base := cmp.Or(opts.PackageBase, DefaultPackageBase)
		opidImport := path.Join(opts.Module, base, "opid")
		if opts.DelegateImport == opidImport {
			return fmt.Errorf("%w: -delegate-import must differ from generated opid import %q", ErrInvalidOption, opidImport)
		}
	}
	return nil
}

type WriteMode string

const (
	WriteCover  WriteMode = "cover"
	WriteCreate WriteMode = "create"
	WriteMerge  WriteMode = "merge"
)

type HandlerMode string

const (
	HandlerModeStub     HandlerMode = "stub"
	HandlerModeDelegate HandlerMode = "delegate"
)

type GoImport struct {
	Alias string
	Path  string
}

type GoFunction struct {
	Name    string
	Content []byte
	Imports []GoImport
}

type GoMergePlan struct {
	Functions []GoFunction
}

type GeneratedFile struct {
	Path    string
	Content []byte
	Kind    string
	Mode    WriteMode
	Merge   *GoMergePlan
}

type Options struct {
	Module                  string
	PackageBase             string
	SpecPath                string
	GenerateMain            bool
	GenerateGoGenerate      bool
	HandlerMode             HandlerMode
	DelegateImport          string
	DelegatePackage         string
	DelegateFunc            string
	AllowMissingOperationID bool
}

var hertzVerb = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "DELETE": true,
	"PATCH": true, "HEAD": true, "OPTIONS": true,
}

func routerStmt(method, hpath, fn string) string {
	if hertzVerb[method] {
		return fmt.Sprintf("h.%s(%q, handler.%s)", method, hpath, fn)
	}
	return fmt.Sprintf("h.Handle(%q, %q, handler.%s)", method, hpath, fn)
}

func ValidateOperations(spec openapi.SpecModel, mode HandlerMode) error {
	if mode != HandlerModeDelegate {
		return nil
	}
	for i := range spec.Operations {
		op := &spec.Operations[i]
		if op.OperationID == "" {
			return fmt.Errorf("delegate mode requires operationId for operation %s %s", op.Method, op.OpenAPIPath)
		}
	}
	return nil
}

func Generate(spec openapi.SpecModel, opts Options) ([]GeneratedFile, error) {
	if err := ValidateOptions(opts); err != nil {
		return nil, err
	}
	if opts.Module == "" {
		return nil, fmt.Errorf("%w: -module is required", ErrInvalidOption)
	}
	opts.HandlerMode = cmp.Or(opts.HandlerMode, HandlerModeStub)
	base := cmp.Or(opts.PackageBase, DefaultPackageBase)

	if err := ValidateOperations(spec, opts.HandlerMode); err != nil {
		return nil, err
	}

	var files []GeneratedFile

	routerFile, err := renderRouter(spec, opts, base)
	if err != nil {
		return nil, err
	}
	files = append(files, routerFile)

	if opts.HandlerMode == HandlerModeDelegate && len(spec.Operations) > 0 {
		opidFile, err := renderOpIDConstants(spec, base)
		if err != nil {
			return nil, err
		}
		files = append(files, opidFile)
	}

	handlerFiles, err := renderHandlers(spec, opts, base)
	if err != nil {
		return nil, err
	}
	files = append(files, handlerFiles...)

	modelFiles, err := renderModels(spec, base)
	if err != nil {
		return nil, err
	}
	files = append(files, modelFiles...)

	if opts.GenerateMain {
		content, err := render("main", mainData{
			RouterImport: subPackage(opts.Module, subDir(base, "router")),
		})
		if err != nil {
			return nil, err
		}
		files = append(files, GeneratedFile{Path: "main.go", Content: content, Kind: "main", Mode: WriteCreate})
	}

	if opts.GenerateGoGenerate {
		content, err := render("generate", generateData{
			GenModule: generatorModule,
			SpecPath:  opts.SpecPath,
			Module:    opts.Module,
			Flags:     goGenerateFlags(opts, base),
		})
		if err != nil {
			return nil, err
		}
		specArg := "-spec=" + opts.SpecPath
		if quoted := quoteGenerateArg(specArg); quoted != specArg {
			content = bytes.Replace(content, []byte(specArg), []byte(quoted), 1)
		}
		files = append(files, GeneratedFile{Path: "generate.go", Content: content, Kind: "generate", Mode: WriteCreate})
	}

	return files, nil
}

func quoteGenerateArg(arg string) string {
	if strings.IndexFunc(arg, unicode.IsSpace) >= 0 {
		arg = strconv.Quote(arg)
	}
	return strings.ReplaceAll(arg, "$", "${DOLLAR}")
}

func goGenerateFlags(opts Options, base string) []string {
	var flags []string
	if base != DefaultPackageBase {
		flags = append(flags, quoteGenerateArg("-package-base="+base))
	}
	if opts.HandlerMode == HandlerModeDelegate {
		flags = append(flags,
			"-handler-mode=delegate",
			quoteGenerateArg("-delegate-import="+opts.DelegateImport),
			quoteGenerateArg("-delegate-package="+opts.DelegatePackage),
			quoteGenerateArg("-delegate-func="+opts.DelegateFunc),
		)
	}
	if opts.AllowMissingOperationID {
		flags = append(flags, "-strict=false")
	}
	return flags
}

// OpidConstantsPath is the path of the operationId constants file relative to
// the output directory.
func OpidConstantsPath(base string) string {
	return subDir(subDir(base, "opid"), "opid.go")
}

func renderOpIDConstants(spec openapi.SpecModel, base string) (GeneratedFile, error) {
	ops := make([]opidConstant, 0, len(spec.Operations))
	for i := range spec.Operations {
		op := &spec.Operations[i]
		ops = append(ops, opidConstant{
			ConstName:   op.FuncName,
			OperationID: op.OperationID,
		})
	}
	content, err := render("opidConstants", opidData{Operations: ops})
	if err != nil {
		return GeneratedFile{}, err
	}
	return GeneratedFile{
		Path:    OpidConstantsPath(base),
		Content: content,
		Kind:    "opid",
		Mode:    WriteCover,
	}, nil
}

func renderRouter(spec openapi.SpecModel, opts Options, base string) (GeneratedFile, error) {
	routes := make([]routeLine, 0, len(spec.Operations))
	for i := range spec.Operations {
		op := &spec.Operations[i]
		routes = append(routes, routeLine{Stmt: routerStmt(op.Method, op.HertzPath, op.FuncName)})
	}
	data := routerData{Routes: routes}
	if len(spec.Operations) > 0 {
		data.HandlerImport = subPackage(opts.Module, subDir(base, "handler"))
	}
	content, err := render("router", data)
	if err != nil {
		return GeneratedFile{}, err
	}
	return GeneratedFile{
		Path:    subDir(subDir(base, "router"), "register.go"),
		Content: content,
		Kind:    "router",
		Mode:    WriteCover,
	}, nil
}

func renderHandlers(spec openapi.SpecModel, opts Options, base string) ([]GeneratedFile, error) {
	groups := map[string][]openapi.OpDef{}
	var order []string
	for i := range spec.Operations {
		op := &spec.Operations[i]
		if _, ok := groups[op.HandlerFile]; !ok {
			order = append(order, op.HandlerFile)
		}
		groups[op.HandlerFile] = append(groups[op.HandlerFile], *op)
	}
	slices.Sort(order)

	handlerDir := subDir(base, "handler")
	opidImport := subPackage(opts.Module, subDir(base, "opid"))
	modelImport := subPackage(opts.Module, subDir(base, "model"))

	var files []GeneratedFile
	for _, hf := range order {
		handlers := groups[hf]

		if opts.HandlerMode == HandlerModeDelegate {
			content, err := render("delegateHandler", delegateHandlerData{
				DelegateImport:  opts.DelegateImport,
				DelegatePackage: opts.DelegatePackage,
				DelegateFunc:    opts.DelegateFunc,
				OpidImport:      opidImport,
				Handlers:        handlers,
			})
			if err != nil {
				return nil, err
			}
			files = append(files, GeneratedFile{
				Path:    subDir(handlerDir, hf),
				Content: content,
				Kind:    "handler",
				Mode:    WriteCover,
			})
			continue
		}

		needModel := false
		for i := range handlers {
			if handlers[i].RequestModel != "" {
				needModel = true
				break
			}
		}

		content, err := render("handler", handlerData{
			ModelImport: modelImport,
			NeedModel:   needModel,
			Handlers:    handlers,
		})
		if err != nil {
			return nil, err
		}

		mergePlan := &GoMergePlan{}
		for i := range handlers {
			op := &handlers[i]
			funcContent, err := renderHandlerFunc(*op)
			if err != nil {
				return nil, fmt.Errorf("render handler function %s: %w", op.FuncName, err)
			}
			mergePlan.Functions = append(mergePlan.Functions, GoFunction{
				Name:    op.FuncName,
				Content: funcContent,
				Imports: handlerImports(*op, modelImport),
			})
		}

		files = append(files, GeneratedFile{
			Path:    subDir(handlerDir, hf),
			Content: content,
			Kind:    "handler",
			Mode:    WriteMerge,
			Merge:   mergePlan,
		})
	}
	return files, nil
}

// handlerImports lists the imports a rendered stub handler needs. It must cover
// exactly what the shared "handlerFunc" template references, and nothing else:
// context, the Hertz app and consts packages, plus the model package for typed
// request bodies.
func handlerImports(op openapi.OpDef, modelImport string) []GoImport {
	imports := []GoImport{
		{Path: "context"},
		{Path: "github.com/cloudwego/hertz/pkg/app"},
		{Path: "github.com/cloudwego/hertz/pkg/protocol/consts"},
	}
	if op.RequestModel != "" {
		imports = append(imports, GoImport{Path: modelImport})
	}
	return imports
}

func renderModels(spec openapi.SpecModel, base string) ([]GeneratedFile, error) {
	modelDir := subDir(base, "model")
	var files []GeneratedFile
	for _, m := range spec.Models {
		content, err := render("model", modelData{Model: m, NeedTime: m.UsesTime()})
		if err != nil {
			return nil, err
		}
		files = append(files, GeneratedFile{
			Path:    subDir(modelDir, openapi.FileStem(m.Name)+".go"),
			Content: content,
			Kind:    "model",
			Mode:    WriteCover,
		})
	}
	return files, nil
}

func subPackage(module, dir string) string {
	if dir == "" {
		return module
	}
	return path.Join(module, filepath.ToSlash(filepath.Clean(dir)))
}

func subDir(root, subPkg string) string {
	return filepath.ToSlash(filepath.Join(root, filepath.FromSlash(subPkg)))
}
