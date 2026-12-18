package openapi

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// initialisms are rendered upper-case when they form a whole word, so generated
// identifiers read the way a Go author would write them (UserID, not UserId).
var initialisms = map[string]string{
	"id":   "ID",
	"url":  "URL",
	"http": "HTTP",
	"api":  "API",
	"uri":  "URI",
	"uuid": "UUID",
	"json": "JSON",
}

// Exported converts an arbitrary spec name into a stable, exported Go identifier
// in PascalCase, preserving known initialisms.
func Exported(s string) string {
	words := splitWords(s)
	var b strings.Builder
	for _, w := range words {
		b.WriteString(pascalWord(w))
	}
	out := b.String()
	if out == "" {
		return "Generated"
	}
	if r, _ := utf8.DecodeRuneInString(out); !unicode.IsLetter(r) || unicode.ToUpper(r) == unicode.ToLower(r) {
		out = "X" + out
	}
	return out
}

// goosList and goarchList mirror the file name rules of go/build.
const (
	goosList   = "aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos"
	goarchList = "386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm"
)

var reservedFileSuffixes = func() map[string]bool {
	m := map[string]bool{"test": true}
	for _, s := range strings.Fields(goosList + " " + goarchList) {
		m[s] = true
	}
	return m
}()

// FileStem converts a name into a lower_snake_case file stem (without extension).
// A stem ending in a reserved build segment gets a _gen suffix: such names make
// go build drop or specialize the file.
func FileStem(s string) string {
	stem := snake(s)
	last := stem
	if i := strings.LastIndex(stem, "_"); i >= 0 {
		last = stem[i+1:]
	}
	if reservedFileSuffixes[last] {
		return stem + "_gen"
	}
	return stem
}

// snake joins the words of a name with underscores, lower-cased.
func snake(s string) string {
	words := splitWords(s)
	for i, w := range words {
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, "_")
}

// splitWords breaks an identifier on separators and camelCase / acronym
// boundaries, e.g. "getUserByID" -> [get User By ID], "user_id" -> [user id].
func splitWords(s string) []string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = nil
		}
	}
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r):
			if i > 0 {
				prev := runes[i-1]
				if unicode.IsLower(prev) || unicode.IsDigit(prev) {
					flush()
				} else if unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1]) {
					flush()
				}
			}
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return words
}

func pascalWord(w string) string {
	if up, ok := initialisms[strings.ToLower(w)]; ok {
		return up
	}
	r := []rune(strings.ToLower(w))
	if len(r) == 0 {
		return ""
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// refName extracts the schema name from a local $ref like
// "#/components/schemas/User".
func refName(ref string) string {
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		return ref[i+1:]
	}
	return ref
}
