package openapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExported(t *testing.T) {
	cases := map[string]string{
		"createUser":  "CreateUser",
		"getUserById": "GetUserByID",
		"user_id":     "UserID",
		"createdAt":   "CreatedAt",
		"HTTPServer":  "HTTPServer",
		"url":         "URL",
		"list-users":  "ListUsers",
		"@type":       "Type",
		"x-api-key":   "XAPIKey",
		"":            "Generated",
		"بحث":         "Xبحث",
	}
	for in, want := range cases {
		assert.Equal(t, want, Exported(in), "Exported(%q)", in)
	}
}

func TestFileStem(t *testing.T) {
	cases := map[string]string{
		"CreateUserRequest": "create_user_request",
		"User":              "user",
		"OrderItem":         "order_item",
		"ListUsersResponse": "list_users_response",
		"HealthResponse":    "health_response",
		"UnitTest":          "unit_test_gen",
		"GetWindows":        "get_windows_gen",
		"PingAmd64":         "ping_amd64_gen",
		"unit_test":         "unit_test_gen",
		"---":               "generated",
		"   ":               "generated",
		"///":               "generated",
	}
	for in, want := range cases {
		assert.Equal(t, want, FileStem(in), "FileStem(%q)", in)
	}
}

func TestExportedPrefixesNonIdentifierLead(t *testing.T) {
	cases := map[string]string{
		"1st":   "X1st",
		"_priv": "Priv",
		"中":     "X中",
		"A":     "A",
	}
	for in, want := range cases {
		assert.Equal(t, want, Exported(in), "Exported(%q)", in)
	}
}

func TestExportedNeverKeywords(t *testing.T) {
	// "type" sanitizes to the exported "Type", which is not a Go keyword —
	// exported names are inherently keyword-safe, since every Go keyword is
	// lower-case and Exported always yields a leading-upper-case identifier.
	assert.Equal(t, "Type", Exported("type"))
	assert.Equal(t, "Limit", Exported("limit"))
}
