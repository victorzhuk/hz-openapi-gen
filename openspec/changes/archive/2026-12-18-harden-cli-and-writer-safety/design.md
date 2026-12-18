# Design

## Context

See `proposal.md` for motivation. Today `main.go` validates delegate flags with a hand-rolled ASCII regex (`identRe`) while `generator.Generate` trusts those options without checking them, `writer.Write` joins `OutDir` with raw `f.Path` using `//nolint:gosec`, and stub handler merging relies on regex function matching (`hzutil.HasGoFunction`) and brace-depth byte scanning (`funcHasDelegateMarker`) alongside repeated `parser.ParseFile` calls inside `hzutil.AddImportForContent`.

## Goals / Non-Goals

**Goals:**
- Single authoritative validation owner for generation options (`generator.ValidateOptions`) invoked by both CLI (`main.go`) and `generator.Generate`.
- Traversal-proof filesystem writes confined to `OutDir` via `filepath.IsLocal` + Go 1.24+ `os.Root`, with atomic temp-file + rename replacement.
- Single-pass Go AST analysis for stub handler merging (package-level functions only, AST comment-span delegate detection, import collision checks, single format pass).
- Safe pruning of stale `DoNotEditMarker` files in cover-owned directories (`model`, and delegate-mode `handler`).
- Idiomatic Go CLI entrypoint: `run` returns errors (with typed exit-code mapping in `main`), rejects positional args, and exits `0` on `--help`.

**Non-Goals:**
- Changing the default stub handler template or OpenAPI schema mapping rules (covered by `fix-openapi-extraction-and-codegen-gaps`).
- Renaming `internal/hzutil` or performing Go 1.26 style-only modernizations outside touched functions (covered by `modernize-go-idioms-and-packages`).
- Deleting hand-written or unmarked files in any directory, even under `-force`.

## Decisions

1. **Identifier and path validation via `go/token` and `generator.ValidateOptions`**
   - Use `token.IsIdentifier(s) && s != "_"` for `-delegate-package` and `token.IsIdentifier(s) && token.IsExported(s)` for `-delegate-func`.
   - Validate `-package-base` with `filepath.IsLocal` (rejecting `.`, `..`, absolute paths, empty segments, and segments containing whitespace or invalid package path chars) and `-module`/`-delegate-import` against whitespace, quotes, and control characters (plus `delegateImport != opidImport`).
   - Preserve library defaults for empty mode and base. Allow validation without a module. Check module-dependent collisions only when the module is known.
   - Quote complete directive arguments, including the flag name. Test replay with a local executable and a path containing spaces.
   - Expose `generator.ErrInvalidOption` (or typed validation error) wrapped by `generator.ValidateOptions(opts)` so `main.go` maps it to exit code `2` while direct callers of `generator.Generate` get the exact same guard without duplicating rules.
   - *Alternative considered:* Keep validation only in `main.go`. Rejected because library callers and tests calling `generator.Generate` would still emit uncompilable Go code and fail with opaque `go/format` errors.

2. **Containment via `os.Root` + atomic temp-file rename**
   - Validate every `f.Path` in `writer.Write` with `filepath.IsLocal(filepath.FromSlash(f.Path))` and track seen cleaned paths in a `map[string]struct{}` to reject duplicates before touching disk.
   - When `OutDir` exists (or after creating `OutDir` in non-dry-run mode), open `root, err := os.OpenRoot(opts.OutDir)` and use `root.ReadFile` / `root.Open` for reads and `root.MkdirAll` + temp-file write + `root.Rename` so symlinks cannot escape `OutDir`.
   - Use root-relative operations for every read, temporary file, rename and deletion. Reject symlink aliases in owned paths. Apply the same containment rules to prune directories.
   - Complete preflight before mutation. Stage replacements beside destinations and clean temporary files on errors. Rename before pruning. Report partial completion on I/O failure. Atomicity applies per replacement only.
   - For dry-run when `OutDir` does not yet exist, treat targets as non-existent after `filepath.IsLocal` checks without creating `OutDir`.
   - *Alternative considered:* `filepath.Clean` + `strings.HasPrefix`. Rejected per Go security guidance because lexical checks cannot detect symlink escapes.

3. **Anchored header marker checks**
   - Match complete line-comment tokens before the package clause. Ignore marker text inside block comments and reject suffixes.
   - Accept either exact marker for generated handler replacement. Only the full DO-NOT-EDIT marker permits pruning.

4. **Single-pass AST handler merge**
   - Parse the existing handler file once at the start of `WriteMerge` with `parser.ParseFile(fset, f.Path, existing, parser.ParseComments)`. If parsing fails, abort the entire batch immediately.
   - Collect package-level function declarations (`decl, ok := d.(*ast.FuncDecl); ok && decl.Recv == nil`) into a map by `decl.Name.Name`.
   - Detect delegate markers for existing functions by checking individual line comments in `astFile.Comments` whose `Pos() >= fn.Body.Pos() && End() <= fn.Body.End()` for exact `generator.DelegateMarker` matches, skipping declarations without bodies.
   - For missing functions, check existing import bindings (rejecting or reporting a clear error if a different import path already binds the required package name like `model`), add missing imports via `astutil.AddNamedImport` on the single `*ast.File`, print the modified AST, append missing function snippets, and run `FormatGo` once at the end.
   - *Alternative considered:* Keep regex detection to tolerate broken files. Rejected because `mergeGoFile` already parses the file whenever any function is added, and docs explicitly specify that unparseable handler files must abort generation.

5. **Safe pruning of stale `DoNotEditMarker` files**
   - Add `OwnedCoverDirs []string` (or `PruneDirs []string`) to `writer.Options` (populated by `generator` / `main` with `model` dir and, in delegate mode, `handler` dir) and `Removed []string` to `writer.Result` (printed as `- <path>` in dry-run and `removed <path>` in normal output).
   - For each listed directory inside `root`, inspect direct regular `.go` children only; any `.go` file not present in the current planned paths is inspected with `hasMarker(content, generator.DoNotEditMarker)`. Only files carrying `DoNotEditMarker` are scheduled for removal. Unmarked files and `GeneratedMarker`-only stub files are never deleted.
   - Before deletion, check surviving stub sources against stale model names using their actual import bindings. Return `ErrUnsafeOverwrite` on references or ambiguous bindings. For example, `testdata/golden/biz/handler/users.go` still needs `model.CreateUserRequest` until the stub changes. Include retained handlers outside the new plan. Do not claim whole-service dependency analysis.
   - *Alternative considered:* Leave stale files untouched and only warn. Rejected because in delegate mode an orphaned `biz/handler/legacy.go` references deleted `opid.*` constants and immediately breaks `go build ./...`.

6. **CLI entrypoint structure (`main.go`)**
   - Change `run(args []string, stdout, stderr io.Writer) error` with a small unexported `exitError{code int, err error}` (or sentinel mapping in `main` for `flag.ErrHelp` -> `0`, usage errors -> `2`, `writer.ErrUnsafeOverwrite` -> `3`, other errors -> `1`).
   - During `-validate-only`, run `generator.ValidateOperations(spec, mode)` (or enforce `op.OperationID != ""` when `mode == generator.HandlerModeDelegate`) so `-validate-only` checks the same delegate operation identifiers as generation.

## Risks / Trade-offs

- [Stale file pruning deletes generated files users unexpectedly depended on] -> Pruning is strictly gated on `DoNotEditMarker` (never unmarked or `GeneratedMarker`-only files), respects `-dry-run` (listing `- <path>`), and only scans owned cover directories (`model`, and `handler` in delegate mode).
- [`os.Root` API differences across Go versions] -> Module already targets `go 1.26`, where `os.Root` (added in 1.24, extended with `ReadFile`/`WriteFile`/`MkdirAll`/`Rename` in 1.25) is fully stable.
- [Existing test `TestHasGoFunction` asserts that receiver methods match] -> That behavior caused a real compile bug (skipping package-level handlers when a helper type had a same-named method); tests and `docs/developer-guide.md` will be updated together to reflect package-level AST matching.
