package gocode

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"path"
	"path/filepath"
	"strconv"

	"golang.org/x/tools/go/ast/astutil"
)

func FormatGo(filename string, src []byte) ([]byte, error) {
	if filepath.Ext(filepath.Base(filename)) != ".go" {
		return src, nil
	}
	formatted, err := format.Source(src)
	if err != nil {
		return nil, fmt.Errorf("format generated %s: %w\n--- source ---\n%s", filename, err, src)
	}
	return formatted, nil
}

// GoFile holds one parsed Go source file so imports, package-level
// declarations and delegate markers can be inspected in a single pass.
type GoFile struct {
	fset      *token.FileSet
	file      *ast.File
	functions map[string]bool
	marked    map[string]bool
	imports   map[string]string
	bindings  map[string]string
}

// ParseGoFile parses src once and records package-level functions, functions
// whose body contains the exact line comment delegateMarker, and imports.
func ParseGoFile(src []byte, delegateMarker string) (*GoFile, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	g := &GoFile{
		fset:      fset,
		file:      file,
		functions: make(map[string]bool),
		marked:    make(map[string]bool),
		imports:   make(map[string]string),
		bindings:  make(map[string]string),
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		g.functions[name] = true
		if fn.Body == nil || delegateMarker == "" {
			continue
		}
		for _, group := range file.Comments {
			for _, comment := range group.List {
				if comment.Text != delegateMarker {
					continue
				}
				if comment.Pos() >= fn.Body.Pos() && comment.End() <= fn.Body.End() {
					g.marked[name] = true
				}
			}
		}
	}
	for _, imp := range file.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		binding := path.Base(p)
		if imp.Name != nil {
			binding = imp.Name.Name
		}
		g.imports[p] = binding
		if binding != "_" && binding != "." {
			g.bindings[binding] = p
		}
	}
	return g, nil
}

// HasFunction reports whether a package-level function with name exists.
func (g *GoFile) HasFunction(name string) bool {
	return g.functions[name]
}

// FunctionHasMarker reports whether the package-level function body contains
// the exact delegate marker line comment.
func (g *GoFile) FunctionHasMarker(name string) bool {
	return g.marked[name]
}

// AddImport adds importPath with alias unless it is already bound to the same
// name. A conflicting binding or path returns an error naming the conflict.
func (g *GoFile) AddImport(alias, importPath string) error {
	desired := alias
	if desired == "" {
		desired = path.Base(importPath)
	}
	if existing, ok := g.imports[importPath]; ok {
		if existing == desired {
			return nil
		}
		return fmt.Errorf("import %q is bound to %q, conflicting binding %q", importPath, existing, desired)
	}
	if desired != "_" && desired != "." {
		if existingPath, ok := g.bindings[desired]; ok && existingPath != importPath {
			return fmt.Errorf("import name %q is bound to %q, conflicting import %q", desired, existingPath, importPath)
		}
	}
	if !astutil.AddNamedImport(g.fset, g.file, alias, importPath) {
		return fmt.Errorf("import %q conflicts with an existing import", importPath)
	}
	g.imports[importPath] = desired
	if desired != "_" && desired != "." {
		g.bindings[desired] = importPath
	}
	return nil
}

// Source prints the modified AST without running a separate format pass.
func (g *GoFile) Source() ([]byte, error) {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, g.fset, g.file); err != nil {
		return nil, fmt.Errorf("print Go file: %w", err)
	}
	return buf.Bytes(), nil
}
