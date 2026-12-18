package diag

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReportStableOrder(t *testing.T) {
	var s Set
	s.Warnf("W2", "b", "second warning")
	s.Errorf("E2", "a", "second error")
	s.Errorf("E1", "a", "first error")
	s.Warnf("W1", "a", "first warning")
	s.Errorf("E1", "b", "error at other location")

	var out bytes.Buffer
	s.Report(&out)

	want := "" +
		"error E1: a: first error\n" +
		"error E2: a: second error\n" +
		"error E1: b: error at other location\n" +
		"warning W1: a: first warning\n" +
		"warning W2: b: second warning\n"
	assert.Equal(t, want, out.String(), "errors must precede warnings, each group sorted by location, code, message")
}

func TestHasErrorsAndCounts(t *testing.T) {
	var s Set
	assert.False(t, s.HasErrors())
	assert.Empty(t, s.Errors())
	assert.Empty(t, s.Warnings())

	s.Warnf("W", "loc", "msg")
	assert.False(t, s.HasErrors())
	assert.Len(t, s.Warnings(), 1)

	s.Errorf("E", "loc", "msg")
	assert.True(t, s.HasErrors())
	assert.Len(t, s.Errors(), 1)
}
