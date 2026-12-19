package gocode

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFormatGo(t *testing.T) {
	out, err := FormatGo("a.go", []byte("package a\n\nfunc f(){x:=1;_ = x}\n"))
	require.NoError(t, err)
	assert.Contains(t, string(out), "func f() {")

	passthrough, err := FormatGo("notes.txt", []byte("not go"))
	require.NoError(t, err)
	assert.Equal(t, "not go", string(passthrough), "non-Go files must pass through untouched")

	_, err = FormatGo("a.go", []byte("func broken {"))
	require.Error(t, err)
}

func TestParseGoFileFunctionsAndMarkers(t *testing.T) {
	src := []byte(`package a

func GetUser() {}

func (s *Store) GetUserByID() {}

func GetDelegate() {
	println("}")
	// delegated
}

func GetNoBody()

func GetWrongMarker() {
	// delegated extra
}
`)
	g, err := ParseGoFile(src, "// delegated")
	require.NoError(t, err)
	assert.True(t, g.HasFunction("GetUser"))
	assert.False(t, g.HasFunction("GetUserByID"), "receiver methods are not package-level functions")
	assert.True(t, g.HasFunction("GetDelegate"))
	assert.True(t, g.HasFunction("GetNoBody"))
	assert.False(t, g.HasFunction("GetUsers"))
	assert.False(t, g.HasFunction("Missing"))
	assert.True(t, g.FunctionHasMarker("GetDelegate"))
	assert.False(t, g.FunctionHasMarker("GetWrongMarker"), "marker text must match the whole line comment")
	assert.False(t, g.FunctionHasMarker("GetNoBody"))
}

func TestParseGoFileCommentAndMethodDoNotSuppressGeneration(t *testing.T) {
	src := []byte(`package a

// func GetUser(ctx context.Context) {}
func (s *Store) GetUser() {}
`)
	g, err := ParseGoFile(src, "// delegated")
	require.NoError(t, err)
	assert.False(t, g.HasFunction("GetUser"))
}

func TestParseGoFileBracesInStringDoNotHideDelegateMarker(t *testing.T) {
	src := []byte(`package a

func GetUser() {
	x := "}"
	_ = x
	// delegated
}
`)
	g, err := ParseGoFile(src, "// delegated")
	require.NoError(t, err)
	assert.True(t, g.FunctionHasMarker("GetUser"))
}

func TestParseGoFileErrors(t *testing.T) {
	_, err := ParseGoFile([]byte("package a\nfunc broken {"), "// delegated")
	require.Error(t, err, "unparseable content must fail")
}

func TestGoFileAddImport(t *testing.T) {
	src := []byte("package a\n\nfunc f() {}\n")
	g, err := ParseGoFile(src, "")
	require.NoError(t, err)
	require.NoError(t, g.AddImport("", "fmt"))
	out, err := g.Source()
	require.NoError(t, err)
	assert.Contains(t, string(out), `"fmt"`)

	g2, err := ParseGoFile(out, "")
	require.NoError(t, err)
	require.NoError(t, g2.AddImport("", "fmt"), "the same alias+path pair must be accepted")
	again, err := g2.Source()
	require.NoError(t, err)
	assert.Equal(t, string(out), string(again))

	cases := []struct {
		name     string
		src      string
		alias    string
		path     string
		contains string
	}{
		{
			name:  "legacy alias satisfies unnamed request",
			src:   "package a\n\nimport model \"example.com/svc/biz/model\"\n\nvar _ model.T\n",
			alias: "",
			path:  "example.com/svc/biz/model",
		},
		{
			name:  "plain import satisfies same-name alias request",
			src:   "package a\n\nimport \"example.com/svc/biz/model\"\n\nvar _ model.T\n",
			alias: "model",
			path:  "example.com/svc/biz/model",
		},
		{
			name:     "different path with same name conflicts",
			src:      "package a\n\nimport model \"example.com/other/model\"\n\nvar _ model.T\n",
			alias:    "model",
			path:     "example.com/svc/biz/model",
			contains: "model",
		},
		{
			name:     "same path with incompatible alias conflicts",
			src:      "package a\n\nimport m \"example.com/svc/biz/model\"\n\nvar _ m.T\n",
			alias:    "model",
			path:     "example.com/svc/biz/model",
			contains: "example.com/svc/biz/model",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g, err := ParseGoFile([]byte(tc.src), "")
			require.NoError(t, err)
			err = g.AddImport(tc.alias, tc.path)
			if tc.contains != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.contains)
				return
			}
			require.NoError(t, err)
			out, err := g.Source()
			require.NoError(t, err)
			assert.Equal(t, tc.src, string(out))
		})
	}
}
