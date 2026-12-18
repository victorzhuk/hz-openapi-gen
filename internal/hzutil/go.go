package hzutil

import (
	"bytes"
	"fmt"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"regexp"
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

// AddImportForContent adds an import to a Go source file and returns the new
// content and whether it changed. An import whose alias and path are both
// already present is reported as unchanged, not an error.
func AddImportForContent(fileContent []byte, alias, importPath string) (newContent []byte, changed bool, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", fileContent, parser.ParseComments)
	if err != nil {
		return nil, false, fmt.Errorf("parse: %w", err)
	}
	// A second import of the same path is a compile error, even when the
	// qualifier differs. Treat the import as present when an existing import
	// of that path binds the same name.
	if want := importBinding(alias, importPath); want != "" {
		for _, imp := range f.Imports {
			p, unquoteErr := strconv.Unquote(imp.Path.Value)
			if unquoteErr != nil || p != importPath {
				continue
			}
			if imp.Name == nil {
				if path.Base(p) == want {
					return fileContent, false, nil
				}
				continue
			}
			if imp.Name.Name == want {
				return fileContent, false, nil
			}
		}
	}
	if !astutil.AddNamedImport(fset, f, alias, importPath) {
		return fileContent, false, nil
	}
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, false, fmt.Errorf("format after import: %w", err)
	}
	return buf.Bytes(), true, nil
}

func importBinding(alias, importPath string) string {
	if alias == "" {
		return path.Base(importPath)
	}
	if alias == "_" || alias == "." {
		return ""
	}
	return alias
}

func HasGoFunction(src []byte, name string) bool {
	quoted := regexp.QuoteMeta(name)
	pat := `func\s+(\([^)]*\)\s+)?` + quoted + `\s*\(`
	return regexp.MustCompile(pat).Match(src)
}
