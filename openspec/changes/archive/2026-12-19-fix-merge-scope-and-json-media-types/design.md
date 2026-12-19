# Design

## Context

See `proposal.md`. `writer.Write` merges stub handlers into one target file and `writer.mergeGoFile` skips a function that the target already declares. Nothing inspects the other files of the same package.

## Goals / Non-Goals

**Goals:**

- Keep the handler package compiling when an operation moves to another tag file or a tag is renamed.
- Bind a typed request for every JSON media type spelling.
- Make the `//go:generate` directive replay a spec path that contains `$`.
- Check module tidiness without mutation.

**Non-Goals:**

- Deleting or moving functions out of the old tag file. That file holds user-editable stub code.
- Parameter binding structs, enum constants, `allOf` flattening, response models.

## Decisions

1. **Package-scoped duplicate check (`writer.declaredElsewhere`)**
   - `nil` root or a missing directory returns an empty map.
   - The directory is read with `root.Open` and `ReadDir(-1)`, the idiom of `checkPreservedStubs`. Symlink entries, non-regular files, names without a `.go` suffix, `_test.go` files, and the target's own base name are skipped.
   - Each remaining file is parsed with `gocode.ParseGoFile(content, "")`. A parse failure warns `handler file %s does not parse and was not checked for duplicate functions` and skips that file. It does not abort the batch.
   - For each planned name, the first sibling (directory order is sorted by name) that reports `HasFunction` is recorded.
   - `Write` copies the plan without the functions found there and appends one warning per dropped function: `handler %s: function %s is already declared in %s and was not generated again`.
   - A missing target with remaining functions gets a bare skeleton (`GeneratedMarker`, blank line, `package <pkg>`), parsed and merged through `mergeGoFile` and `writeAtomic`. The package name comes from `parser.ParseFile` with `parser.PackageClauseOnly` on the rendered content.
   - `-force` does not bypass the check: it protects the package from a duplicate declaration, not a file from an overwrite.
   - *Alternative considered:* Remove the function from the old file. Rejected: the old file is an extension point with user code.

2. **Normalized JSON media type (`openapi.jsonMediaType`)**
   - Iterate `content.FromOldest()`. Normalize each key with `mime.ParseMediaType`; a key that fails to parse is skipped.
   - Return the first entry whose type equals `application/json`, otherwise the first `application/…+json` entry, otherwise `nil`.
   - `requestModel` warns with `REQUEST_BODY_MEDIA_TYPE_UNSUPPORTED` when the result is `nil` and the content map is non-empty. A JSON media type without `schema` stays untyped without a warning, as today.

3. **`$` escape (`generator.quoteGenerateArg`)**
   - `go generate` runs `os.Expand` on the command line after it evaluates quoted words. It sets `DOLLAR`. Every `$` becomes `${DOLLAR}` after the quoting decision. `$DOLLAR` without braces fails before a letter because it reads as the variable `DOLLARv1`.

4. **Tidy gate**
   - `go mod tidy -diff` exits non-zero and prints a diff when `go.mod` or `go.sum` are not tidy. It does not write. Available since Go 1.23; the `go.mod` toolchain is newer.

## Risks / Trade-offs

- A function declared only in a build-constrained sibling file counts as part of the package and is skipped with a warning. The warning names the file.
- [A new warning appears for specs whose request bodies use non-JSON media types] -> intended; the drop was silent before, as it was for `REQUEST_BODY_INLINE_UNSUPPORTED` before the previous change.
