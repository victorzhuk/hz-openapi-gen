package generator

import (
	"fmt"
	"sort"

	"github.com/victorzhuk/hz-openapi-gen/internal/hzutil"
	"github.com/victorzhuk/hz-openapi-gen/internal/openapi"
)

const generatorModule = "github.com/victorzhuk/hz-openapi-gen"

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

func Generate(spec openapi.SpecModel, opts Options) ([]GeneratedFile, error) {
	// a zero mode takes the stub default
	if opts.HandlerMode == "" {
		opts.HandlerMode = HandlerModeStub
	}
	switch opts.HandlerMode {
	case HandlerModeStub, HandlerModeDelegate:
	default:
		return nil, fmt.Errorf("unknown handler mode %q", opts.HandlerMode)
	}

	base := opts.PackageBase
	if base == "" {
		base = "biz"
	}

	if opts.HandlerMode == HandlerModeDelegate {
		for i := range spec.Operations {
			op := &spec.Operations[i]
			if op.OperationID == "" {
				return nil, fmt.Errorf("delegate mode requires operationId for operation %s %s", op.Method, op.OpenAPIPath)
			}
		}
	}

	var files []GeneratedFile

	routerFile, err := renderRouter(spec, opts, base)
	if err != nil {
		return nil, err
	}
	files = append(files, routerFile)

	if opts.HandlerMode == HandlerModeDelegate {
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
		content, err := render("main", map[string]any{
			"RouterImport": hzutil.SubPackage(opts.Module, hzutil.SubDir(base, "router")),
		})
		if err != nil {
			return nil, err
		}
		files = append(files, GeneratedFile{Path: "main.go", Content: content, Kind: "main", Mode: WriteCreate})
	}

	if opts.GenerateGoGenerate {
		content, err := render("generate", map[string]any{
			"GenModule": generatorModule,
			"SpecPath":  opts.SpecPath,
			"Module":    opts.Module,
			"Flags":     goGenerateFlags(opts, base),
		})
		if err != nil {
			return nil, err
		}
		files = append(files, GeneratedFile{Path: "generate.go", Content: content, Kind: "generate", Mode: WriteCreate})
	}

	return files, nil
}

func goGenerateFlags(opts Options, base string) []string {
	var flags []string
	if base != "biz" {
		flags = append(flags, "-package-base="+base)
	}
	if opts.HandlerMode == HandlerModeDelegate {
		flags = append(flags,
			"-handler-mode=delegate",
			"-delegate-import="+opts.DelegateImport,
			"-delegate-package="+opts.DelegatePackage,
			"-delegate-func="+opts.DelegateFunc,
		)
	}
	if opts.AllowMissingOperationID {
		flags = append(flags, "-strict=false")
	}
	return flags
}

func renderOpIDConstants(spec openapi.SpecModel, base string) (GeneratedFile, error) {
	type constDef struct {
		ConstName   string
		OperationID string
	}
	ops := make([]constDef, 0, len(spec.Operations))
	for i := range spec.Operations {
		op := &spec.Operations[i]
		ops = append(ops, constDef{
			ConstName:   op.FuncName,
			OperationID: op.OperationID,
		})
	}
	content, err := render("opidConstants", map[string]any{
		"Operations": ops,
	})
	if err != nil {
		return GeneratedFile{}, err
	}
	return GeneratedFile{
		Path:    hzutil.SubDir(hzutil.SubDir(base, "opid"), "opid.go"),
		Content: content,
		Kind:    "opid",
		Mode:    WriteCover,
	}, nil
}

func renderRouter(spec openapi.SpecModel, opts Options, base string) (GeneratedFile, error) {
	type routeLine struct{ Stmt string }
	routes := make([]routeLine, 0, len(spec.Operations))
	for i := range spec.Operations {
		op := &spec.Operations[i]
		routes = append(routes, routeLine{Stmt: routerStmt(op.Method, op.HertzPath, op.FuncName)})
	}
	handlerDir := hzutil.SubDir(base, "handler")
	content, err := render("router", map[string]any{
		"HandlerImport": hzutil.SubPackage(opts.Module, handlerDir),
		"Routes":        routes,
	})
	if err != nil {
		return GeneratedFile{}, err
	}
	return GeneratedFile{
		Path:    hzutil.SubDir(hzutil.SubDir(base, "router"), "register.go"),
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
	sort.Strings(order)

	handlerDir := hzutil.SubDir(base, "handler")
	opidImport := hzutil.SubPackage(opts.Module, hzutil.SubDir(base, "opid"))

	var files []GeneratedFile
	for _, hf := range order {
		handlers := groups[hf]

		if opts.HandlerMode == HandlerModeDelegate {
			content, err := render("delegateHandler", map[string]any{
				"DelegateImport":  opts.DelegateImport,
				"DelegatePackage": opts.DelegatePackage,
				"DelegateFunc":    opts.DelegateFunc,
				"OpidImport":      opidImport,
				"Handlers":        handlers,
			})
			if err != nil {
				return nil, err
			}
			files = append(files, GeneratedFile{
				Path:    hzutil.SubDir(handlerDir, hf),
				Content: content,
				Kind:    "handler",
				Mode:    WriteCover,
			})
			continue
		}

		modelDir := hzutil.SubDir(base, "model")
		modelImport := hzutil.SubPackage(opts.Module, modelDir)

		needModel := false
		for i := range handlers {
			if handlers[i].RequestModel != "" {
				needModel = true
				break
			}
		}

		content, err := render("handler", map[string]any{
			"ModelImport": modelImport,
			"NeedModel":   needModel,
			"Handlers":    handlers,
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
			Path:    hzutil.SubDir(handlerDir, hf),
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
	modelDir := hzutil.SubDir(base, "model")
	var files []GeneratedFile
	for _, m := range spec.Models {
		content, err := render("model", map[string]any{
			"Model":    m,
			"NeedTime": m.UsesTime(),
		})
		if err != nil {
			return nil, err
		}
		files = append(files, GeneratedFile{
			Path:    hzutil.SubDir(modelDir, openapi.FileStem(m.Name)+".go"),
			Content: content,
			Kind:    "model",
			Mode:    WriteCover,
		})
	}
	return files, nil
}
