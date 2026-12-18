package hzutil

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

func TestAddImportForContent(t *testing.T) {
	src := []byte("package a\n\nfunc f() {}\n")

	out, changed, err := AddImportForContent(src, "", "fmt")
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Contains(t, string(out), `"fmt"`)

	again, changed, err := AddImportForContent(out, "", "fmt")
	require.NoError(t, err)
	assert.False(t, changed, "the same alias+path pair must report unchanged")
	assert.Equal(t, string(out), string(again))

	cases := []struct {
		name     string
		src      string
		alias    string
		path     string
		changed  bool
		contains string
	}{
		{
			name:    "legacy alias satisfies unnamed request",
			src:     "package a\n\nimport model \"example.com/svc/biz/model\"\n\nvar _ model.T\n",
			alias:   "",
			path:    "example.com/svc/biz/model",
			changed: false,
		},
		{
			name:    "plain import satisfies same-name alias request",
			src:     "package a\n\nimport \"example.com/svc/biz/model\"\n\nvar _ model.T\n",
			alias:   "model",
			path:    "example.com/svc/biz/model",
			changed: false,
		},
		{
			name:     "different alias is still added",
			src:      "package a\n\nimport \"fmt\"\n\nfunc f() { fmt.Println() }\n",
			alias:    "f",
			path:     "fmt",
			changed:  true,
			contains: `f "fmt"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, changed, err := AddImportForContent([]byte(tc.src), tc.alias, tc.path)
			require.NoError(t, err)
			assert.Equal(t, tc.changed, changed)
			if tc.changed {
				assert.Contains(t, string(out), tc.contains)
				return
			}
			assert.Equal(t, tc.src, string(out))
		})
	}

	_, _, err = AddImportForContent([]byte("func broken {"), "", "fmt")
	require.Error(t, err, "unparseable content must fail, not be silently passed back")
}

func TestHasGoFunction(t *testing.T) {
	src := []byte(`package a

func GetUser(ctx context.Context) {}

func (s *Store) GetUserByID(id string) {}
`)
	assert.True(t, HasGoFunction(src, "GetUser"))
	assert.True(t, HasGoFunction(src, "GetUserByID"))
	assert.False(t, HasGoFunction(src, "GetUsers"), "a name that is a prefix of another must not match")
	assert.False(t, HasGoFunction(src, "Missing"))
}
