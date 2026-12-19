package writer

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/victorzhuk/hz-openapi-gen/internal/generator"
	"github.com/victorzhuk/hz-openapi-gen/internal/gocode"
)

var ErrUnsafeOverwrite = errors.New("unsafe overwrite prevented")

var errDryRunNoRoot = errors.New("output root missing in dry-run mode")

var renameRoot = func(root *os.Root, oldname, newname string) error {
	return root.Rename(oldname, newname)
}

type Options struct {
	OutDir         string
	DryRun         bool
	Force          bool
	OwnedCoverDirs []string
	// StaleFiles lists generated files outside the owned directories that the
	// current run no longer emits. Only a file carrying DoNotEditMarker is
	// removed; a hand-written file survives even under Force.
	StaleFiles []string
}

type Result struct {
	Added     []string
	Changed   []string
	Unchanged []string
	Skipped   []string
	Removed   []string
	Warnings  []string
}

type preparedFile struct {
	rel   string
	relOS string
	file  generator.GeneratedFile
}

type plannedWrite struct {
	rel     string
	relOS   string
	content []byte
}

type removal struct {
	rel   string
	relOS string
}

type ownedDir struct {
	rel   string
	relOS string
}

func Write(files []generator.GeneratedFile, opts Options) (res Result, retErr error) {
	plans := make([]preparedFile, 0, len(files))
	seen := make(map[string]struct{}, len(files))
	for _, f := range files {
		rawOS := filepath.FromSlash(f.Path)
		if !filepath.IsLocal(rawOS) {
			return res, fmt.Errorf("path %q escapes output directory", f.Path)
		}
		relOS := filepath.Clean(rawOS)
		rel := filepath.ToSlash(relOS)
		if _, ok := seen[rel]; ok {
			return res, fmt.Errorf("duplicate target path %q", f.Path)
		}
		seen[rel] = struct{}{}
		switch f.Mode {
		case generator.WriteCover, generator.WriteCreate:
		case generator.WriteMerge:
			if f.Merge == nil {
				return res, fmt.Errorf("merge plan missing for %s", f.Path)
			}
		default:
			return res, fmt.Errorf("unknown write mode %q for %s", f.Mode, f.Path)
		}
		plans = append(plans, preparedFile{rel: rel, relOS: relOS, file: f})
	}

	owned := make([]ownedDir, 0, len(opts.OwnedCoverDirs))
	for _, dir := range opts.OwnedCoverDirs {
		rawOS := filepath.FromSlash(dir)
		if !filepath.IsLocal(rawOS) {
			return res, fmt.Errorf("owned directory %q escapes output directory", dir)
		}
		relOS := filepath.Clean(rawOS)
		owned = append(owned, ownedDir{rel: filepath.ToSlash(relOS), relOS: relOS})
	}

	root, err := openOutputRoot(opts)
	if err != nil && !errors.Is(err, errDryRunNoRoot) {
		return res, err
	}
	if root != nil {
		defer func() {
			if closeErr := root.Close(); closeErr != nil && retErr == nil {
				retErr = fmt.Errorf("close output root: %w", closeErr)
			}
		}()
	}

	handlerDirs := make(map[string]struct{})
	for _, pf := range plans {
		if pf.file.Kind == "handler" || pf.file.Mode == generator.WriteMerge {
			handlerDirs[path.Dir(pf.rel)] = struct{}{}
		}
	}
	for _, od := range owned {
		switch path.Base(od.rel) {
		case "handler":
			handlerDirs[od.rel] = struct{}{}
		case "model":
			handlerDirs[path.Join(path.Dir(od.rel), "handler")] = struct{}{}
		}
	}

	if root != nil {
		for _, pf := range plans {
			if err := rejectSymlinkComponents(root, pf.relOS); err != nil {
				return res, fmt.Errorf("inspect %s: %w", pf.rel, err)
			}
		}
	}

	var writes []plannedWrite
	plannedModes := make(map[string]generator.WriteMode, len(plans))
	for _, pf := range plans {
		f := pf.file
		plannedModes[pf.rel] = f.Mode
		existing, exists, readErr := readUnderRoot(root, pf.relOS)
		if readErr != nil {
			return res, fmt.Errorf("read %s: %w", pf.rel, readErr)
		}

		switch f.Mode {
		case generator.WriteCover:
			if exists && !opts.Force && !hasMarker(existing, generator.GeneratedMarker) {
				return res, fmt.Errorf("%w: %s does not contain %q", ErrUnsafeOverwrite, pf.rel, generator.DoNotEditMarker)
			}
			if exists && bytes.Equal(existing, f.Content) {
				res.Unchanged = append(res.Unchanged, pf.rel)
				continue
			}
			if exists {
				res.Changed = append(res.Changed, pf.rel)
			} else {
				res.Added = append(res.Added, pf.rel)
			}
			writes = append(writes, plannedWrite{rel: pf.rel, relOS: pf.relOS, content: f.Content})

		case generator.WriteCreate:
			if exists {
				res.Skipped = append(res.Skipped, pf.rel)
				continue
			}
			res.Added = append(res.Added, pf.rel)
			writes = append(writes, plannedWrite{rel: pf.rel, relOS: pf.relOS, content: f.Content})

		case generator.WriteMerge:
			plan := f.Merge
			dropped := false
			if root != nil {
				names := make([]string, 0, len(f.Merge.Functions))
				for _, fn := range f.Merge.Functions {
					names = append(names, fn.Name)
				}
				found, inspectErr := declaredElsewhere(root, path.Dir(pf.rel), pf.rel, names, func(msg string) {
					res.Warnings = append(res.Warnings, msg)
				})
				if inspectErr != nil {
					return res, fmt.Errorf("inspect handler package for %s: %w", pf.rel, inspectErr)
				}
				if len(found) > 0 {
					dropped = true
					kept := make([]generator.GoFunction, 0, len(f.Merge.Functions))
					for _, fn := range f.Merge.Functions {
						sibling, ok := found[fn.Name]
						if !ok {
							kept = append(kept, fn)
							continue
						}
						res.Warnings = append(res.Warnings, fmt.Sprintf("handler %s: function %s is already declared in %s and was not generated again", pf.rel, fn.Name, sibling))
					}
					filtered := *f.Merge
					filtered.Functions = kept
					plan = &filtered
				}
			}
			if !exists {
				if !dropped {
					res.Added = append(res.Added, pf.rel)
					writes = append(writes, plannedWrite{rel: pf.rel, relOS: pf.relOS, content: f.Content})
					continue
				}
				if len(plan.Functions) == 0 {
					continue
				}
				skeleton, skelErr := mergeSkeleton(f.Content)
				if skelErr != nil {
					return res, fmt.Errorf("prepare merge %s: %w", pf.rel, skelErr)
				}
				parsed, parseErr := gocode.ParseGoFile(skeleton, generator.DelegateMarker)
				if parseErr != nil {
					return res, fmt.Errorf("parse %s: %w", pf.rel, parseErr)
				}
				merged, changed, mergeErr := mergeGoFile(parsed, plan)
				if mergeErr != nil {
					return res, fmt.Errorf("merge %s: %w", pf.rel, mergeErr)
				}
				if !changed {
					continue
				}
				res.Added = append(res.Added, pf.rel)
				writes = append(writes, plannedWrite{rel: pf.rel, relOS: pf.relOS, content: merged})
				continue
			}
			if !opts.Force && !hasMarker(existing, generator.GeneratedMarker) {
				return res, fmt.Errorf("%w: %s does not contain %q", ErrUnsafeOverwrite, pf.rel, generator.GeneratedMarker)
			}
			parsed, parseErr := gocode.ParseGoFile(existing, generator.DelegateMarker)
			if parseErr != nil {
				return res, fmt.Errorf("parse %s: %w", pf.rel, parseErr)
			}
			for _, fn := range f.Merge.Functions {
				if parsed.HasFunction(fn.Name) && parsed.FunctionHasMarker(fn.Name) {
					res.Warnings = append(res.Warnings, fmt.Sprintf("handler %s: existing function %s was generated in delegate mode and was not replaced", pf.rel, fn.Name))
				}
			}
			merged, changed, mergeErr := mergeGoFile(parsed, plan)
			if mergeErr != nil {
				return res, fmt.Errorf("merge %s: %w", pf.rel, mergeErr)
			}
			if !changed {
				res.Unchanged = append(res.Unchanged, pf.rel)
				continue
			}
			res.Changed = append(res.Changed, pf.rel)
			writes = append(writes, plannedWrite{rel: pf.rel, relOS: pf.relOS, content: merged})
		}
	}

	removals, staleModels, err := planRemovals(root, owned, handlerDirs, seen)
	if err != nil {
		return res, err
	}
	stale, err := planStaleFileRemovals(root, opts.StaleFiles, seen)
	if err != nil {
		return res, err
	}
	removals = append(removals, stale...)
	slices.SortFunc(removals, func(a, b removal) int { return cmp.Compare(a.rel, b.rel) })
	if len(staleModels) > 0 {
		if err := checkPreservedStubs(root, handlerDirs, plannedModes, staleModels); err != nil {
			return res, err
		}
	}

	if !opts.DryRun {
		for _, w := range writes {
			if err := writeAtomic(root, w); err != nil {
				return res, err
			}
		}
		for _, r := range removals {
			if err := root.Remove(r.relOS); err != nil {
				return res, fmt.Errorf("remove %s: %w", r.rel, err)
			}
		}
	}

	for _, r := range removals {
		res.Removed = append(res.Removed, r.rel)
	}
	slices.Sort(res.Added)
	slices.Sort(res.Changed)
	slices.Sort(res.Unchanged)
	slices.Sort(res.Skipped)
	slices.Sort(res.Removed)
	slices.Sort(res.Warnings)
	return res, nil
}

func declaredElsewhere(root *os.Root, dirRel, targetRel string, names []string, warn func(string)) (map[string]string, error) {
	found := make(map[string]string)
	if root == nil || len(names) == 0 {
		return found, nil
	}
	dirOS := filepath.FromSlash(dirRel)
	dirFile, err := root.Open(dirOS)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return found, nil
		}
		return nil, fmt.Errorf("open handler directory %s: %w", dirRel, err)
	}
	entries, readErr := dirFile.ReadDir(-1)
	closeErr := dirFile.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read handler directory %s: %w", dirRel, readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close handler directory %s: %w", dirRel, closeErr)
	}
	targetBase := path.Base(targetRel)
	for _, entry := range entries {
		if entry.Type()&fs.ModeSymlink != 0 || !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == targetBase {
			continue
		}
		siblingRel := path.Join(dirRel, name)
		content, readErr := root.ReadFile(filepath.Join(dirOS, name))
		if readErr != nil {
			return nil, fmt.Errorf("read handler %s: %w", siblingRel, readErr)
		}
		parsed, parseErr := gocode.ParseGoFile(content, "")
		if parseErr != nil {
			if warn != nil {
				warn(fmt.Sprintf("handler file %s does not parse and was not checked for duplicate functions", siblingRel))
			}
			continue
		}
		for _, fnName := range names {
			if _, ok := found[fnName]; ok {
				continue
			}
			if parsed.HasFunction(fnName) {
				found[fnName] = siblingRel
			}
		}
	}
	return found, nil
}

func mergeSkeleton(content []byte) ([]byte, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", content, parser.PackageClauseOnly)
	if err != nil {
		return nil, fmt.Errorf("parse package clause: %w", err)
	}
	if file.Name == nil {
		return nil, errors.New("package clause missing")
	}
	return []byte(generator.GeneratedMarker + "\n\npackage " + file.Name.Name + "\n"), nil
}

func openOutputRoot(opts Options) (*os.Root, error) {
	root, err := os.OpenRoot(opts.OutDir)
	if err == nil {
		return root, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("open output root: %w", err)
	}
	if opts.DryRun {
		return nil, errDryRunNoRoot
	}
	if err := os.MkdirAll(opts.OutDir, 0o750); err != nil {
		return nil, fmt.Errorf("create output root: %w", err)
	}
	root, err = os.OpenRoot(opts.OutDir)
	if err != nil {
		return nil, fmt.Errorf("open output root: %w", err)
	}
	return root, nil
}

func readUnderRoot(root *os.Root, relOS string) (content []byte, exists bool, err error) {
	if root == nil {
		return nil, false, nil
	}
	content, err = root.ReadFile(relOS)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read %s: %w", filepath.ToSlash(relOS), err)
	}
	return content, true, nil
}

func writeAtomic(root *os.Root, w plannedWrite) (retErr error) {
	dir := filepath.Dir(w.relOS)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir for %s: %w", w.rel, err)
	}
	tmpName, tmpFile, err := createTemp(root, dir, filepath.Base(w.relOS))
	if err != nil {
		return fmt.Errorf("create temp for %s: %w", w.rel, err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			if removeErr := root.Remove(tmpName); removeErr != nil && retErr == nil {
				retErr = fmt.Errorf("remove temp for %s: %w", w.rel, removeErr)
			}
		}
	}()
	if _, err := tmpFile.Write(w.content); err != nil {
		if closeErr := tmpFile.Close(); closeErr != nil {
			return fmt.Errorf("write %s: %w (close: %w)", w.rel, err, closeErr)
		}
		return fmt.Errorf("write %s: %w", w.rel, err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp for %s: %w", w.rel, err)
	}
	if err := renameRoot(root, tmpName, w.relOS); err != nil {
		return fmt.Errorf("replace %s: %w", w.rel, err)
	}
	cleanup = false
	return nil
}

func createTemp(root *os.Root, dir, base string) (string, *os.File, error) {
	for range 10 {
		var random [8]byte
		if _, err := rand.Read(random[:]); err != nil {
			return "", nil, fmt.Errorf("generate temporary name: %w", err)
		}
		name := filepath.Join(dir, fmt.Sprintf(".%s.hztmp-%x", base, random[:]))
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			return name, f, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", nil, fmt.Errorf("create temporary file %s: %w", name, err)
		}
	}
	return "", nil, errors.New("temporary file name collision")
}

func hasMarker(content []byte, marker string) bool {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(content))
	var s scanner.Scanner
	s.Init(file, content, nil, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF || tok == token.PACKAGE {
			return false
		}
		if tok != token.COMMENT || !strings.HasPrefix(lit, "//") {
			continue
		}
		offset := file.Offset(pos)
		if offset > 0 && content[offset-1] != '\n' {
			continue
		}
		if lit == marker {
			return true
		}
		if marker == generator.GeneratedMarker && lit == generator.DoNotEditMarker {
			return true
		}
	}
}

func mergeGoFile(g *gocode.GoFile, plan *generator.GoMergePlan) (result []byte, changed bool, err error) {
	if plan == nil {
		return nil, false, errors.New("merge plan is nil")
	}

	var snippets [][]byte
	for _, fn := range plan.Functions {
		if g.HasFunction(fn.Name) {
			continue
		}
		for _, imp := range fn.Imports {
			if err := g.AddImport(imp.Alias, imp.Path); err != nil {
				return nil, false, fmt.Errorf("add import %q for %s: %w", imp.Path, fn.Name, err)
			}
		}
		snippets = append(snippets, fn.Content)
		changed = true
	}
	if !changed {
		return nil, false, nil
	}

	src, err := g.Source()
	if err != nil {
		return nil, false, fmt.Errorf("render merged handler: %w", err)
	}
	merged := make([]byte, 0, len(src)+4096)
	merged = append(merged, src...)
	for _, snippet := range snippets {
		if len(merged) > 0 && merged[len(merged)-1] != '\n' {
			merged = append(merged, '\n')
		}
		merged = append(merged, '\n')
		merged = append(merged, snippet...)
		if len(snippet) > 0 && snippet[len(snippet)-1] != '\n' {
			merged = append(merged, '\n')
		}
	}

	formatted, err := gocode.FormatGo("handler.go", merged)
	if err != nil {
		return nil, false, fmt.Errorf("format merged handler: %w", err)
	}
	return formatted, true, nil
}

func rejectSymlinkComponents(root *os.Root, relOS string) error {
	var current string
	for part := range strings.SplitSeq(relOS, string(filepath.Separator)) {
		if part == "" || part == "." {
			continue
		}
		if current == "" {
			current = part
		} else {
			current = filepath.Join(current, part)
		}
		info, err := root.Lstat(current)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return fmt.Errorf("inspect %s: %w", filepath.ToSlash(current), err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("component %s is a symbolic link", filepath.ToSlash(current))
		}
	}
	return nil
}

func planRemovals(root *os.Root, owned []ownedDir, handlerDirs map[string]struct{}, planned map[string]struct{}) ([]removal, map[string]map[string]struct{}, error) {
	staleModels := make(map[string]map[string]struct{})
	if root == nil {
		return nil, staleModels, nil
	}
	var removals []removal
	visited := make(map[string]struct{}, len(owned))
	for _, od := range owned {
		if _, ok := visited[od.rel]; ok {
			continue
		}
		visited[od.rel] = struct{}{}
		if err := rejectSymlinkComponents(root, od.relOS); err != nil {
			return nil, nil, fmt.Errorf("inspect owned directory %s: %w", od.rel, err)
		}
		info, err := root.Lstat(od.relOS)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, nil, fmt.Errorf("inspect owned directory %s: %w", od.rel, err)
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, nil, fmt.Errorf("owned directory %s is a symbolic link", od.rel)
		}
		if !info.IsDir() {
			return nil, nil, fmt.Errorf("owned directory %s is not a directory", od.rel)
		}
		dirFile, err := root.Open(od.relOS)
		if err != nil {
			return nil, nil, fmt.Errorf("open owned directory %s: %w", od.rel, err)
		}
		entries, readErr := dirFile.ReadDir(-1)
		closeErr := dirFile.Close()
		if readErr != nil {
			return nil, nil, fmt.Errorf("read owned directory %s: %w", od.rel, readErr)
		}
		if closeErr != nil {
			return nil, nil, fmt.Errorf("close owned directory %s: %w", od.rel, closeErr)
		}
		_, isHandlerDir := handlerDirs[od.rel]
		for _, entry := range entries {
			childRel := path.Join(od.rel, entry.Name())
			childOS := filepath.Join(od.relOS, entry.Name())
			if entry.Type()&fs.ModeSymlink != 0 {
				target, linkErr := root.Readlink(childOS)
				if linkErr != nil {
					return nil, nil, fmt.Errorf("read symlink %s: %w", childRel, linkErr)
				}
				if filepath.IsAbs(target) {
					return nil, nil, fmt.Errorf("owned directory %s contains escaping symlink %s", od.rel, entry.Name())
				}
				resolved := filepath.Clean(filepath.Join(filepath.Dir(childOS), target))
				if resolved == ".." || strings.HasPrefix(resolved, ".."+string(filepath.Separator)) {
					return nil, nil, fmt.Errorf("owned directory %s contains escaping symlink %s", od.rel, entry.Name())
				}
				if _, statErr := root.Stat(childOS); statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
					return nil, nil, fmt.Errorf("owned directory %s contains escaping symlink %s: %w", od.rel, entry.Name(), statErr)
				}
				continue
			}
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			if _, ok := planned[childRel]; ok {
				continue
			}
			content, err := root.ReadFile(childOS)
			if err != nil {
				return nil, nil, fmt.Errorf("read %s: %w", childRel, err)
			}
			if !hasMarker(content, generator.DoNotEditMarker) {
				continue
			}
			removals = append(removals, removal{rel: childRel, relOS: childOS})
			if isHandlerDir {
				continue
			}
			types, err := modelTypeNames(content)
			if err != nil {
				return nil, nil, fmt.Errorf("parse stale model %s: %w", childRel, err)
			}
			if len(types) > 0 {
				if staleModels[od.rel] == nil {
					staleModels[od.rel] = make(map[string]struct{})
				}
				for name := range types {
					staleModels[od.rel][name] = struct{}{}
				}
			}
		}
	}
	slices.SortFunc(removals, func(a, b removal) int { return cmp.Compare(a.rel, b.rel) })
	return removals, staleModels, nil
}

func planStaleFileRemovals(root *os.Root, files []string, planned map[string]struct{}) ([]removal, error) {
	if root == nil {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(files))
	var removals []removal
	for _, f := range files {
		rawOS := filepath.FromSlash(f)
		if !filepath.IsLocal(rawOS) {
			return nil, fmt.Errorf("stale file %q escapes output directory", f)
		}
		relOS := filepath.Clean(rawOS)
		rel := filepath.ToSlash(relOS)
		if _, dup := seen[rel]; dup {
			continue
		}
		seen[rel] = struct{}{}
		if _, ok := planned[rel]; ok {
			continue
		}
		if err := rejectSymlinkComponents(root, relOS); err != nil {
			return nil, fmt.Errorf("inspect %s: %w", rel, err)
		}
		content, exists, err := readUnderRoot(root, relOS)
		if err != nil {
			return nil, err
		}
		if exists && hasMarker(content, generator.DoNotEditMarker) {
			removals = append(removals, removal{rel: rel, relOS: relOS})
		}
	}
	return removals, nil
}

func modelTypeNames(src []byte) (map[string]struct{}, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse Go source: %w", err)
	}
	names := make(map[string]struct{})
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if ok {
				names[ts.Name.Name] = struct{}{}
			}
		}
	}
	return names, nil
}

func checkPreservedStubs(root *os.Root, handlerDirs map[string]struct{}, plannedModes map[string]generator.WriteMode, staleModels map[string]map[string]struct{}) error {
	dirs := make([]string, 0, len(handlerDirs))
	for dir := range handlerDirs {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	for _, dir := range dirs {
		relOS := filepath.FromSlash(dir)
		dirFile, err := root.Open(relOS)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("open handler directory %s: %w", dir, err)
		}
		entries, readErr := dirFile.ReadDir(-1)
		closeErr := dirFile.Close()
		if readErr != nil {
			return fmt.Errorf("read handler directory %s: %w", dir, readErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close handler directory %s: %w", dir, closeErr)
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			rel := path.Join(dir, entry.Name())
			if plannedModes[rel] == generator.WriteCover {
				continue
			}
			content, err := root.ReadFile(filepath.Join(relOS, entry.Name()))
			if err != nil {
				return fmt.Errorf("read handler %s: %w", rel, err)
			}
			if err := handlerReferencesStaleModel(rel, content, staleModels); err != nil {
				return err
			}
		}
	}
	return nil
}

func handlerReferencesStaleModel(handlerRel string, src []byte, staleModels map[string]map[string]struct{}) error {
	file, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		return fmt.Errorf("parse handler %s: %w", handlerRel, err)
	}
	bindings := make(map[string]map[string]struct{})
	for _, imp := range file.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		binding := path.Base(p)
		if imp.Name != nil {
			binding = imp.Name.Name
		}
		if binding == "_" {
			continue
		}
		for modelDir, types := range staleModels {
			if p != modelDir && !strings.HasSuffix(p, "/"+modelDir) {
				continue
			}
			if binding == "." {
				return fmt.Errorf("%w: handler %s dot-imports stale model directory %s", ErrUnsafeOverwrite, handlerRel, p)
			}
			if bindings[binding] == nil {
				bindings[binding] = make(map[string]struct{})
			}
			for name := range types {
				bindings[binding][name] = struct{}{}
			}
		}
	}
	if len(bindings) == 0 {
		return nil
	}
	var offendingBinding, offendingModel string
	ast.Inspect(file, func(node ast.Node) bool {
		sel, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		ident, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if _, ok := bindings[ident.Name][sel.Sel.Name]; ok {
			offendingBinding = ident.Name
			offendingModel = sel.Sel.Name
			return false
		}
		return true
	})
	if offendingModel == "" {
		return nil
	}
	return fmt.Errorf("%w: handler %s still references removed model %s.%s", ErrUnsafeOverwrite, handlerRel, offendingBinding, offendingModel)
}
