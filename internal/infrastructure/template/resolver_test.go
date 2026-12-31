package template

import (
	"regexp"
	"strings"
	"testing"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func TestResolveStaticDynamicAndUnresolved(t *testing.T) {
	t.Setenv("TTYREQ_TEST_VAR", "from-env")
	r := NewResolver()

	vars := map[string]string{
		"base_url": "https://api.example.com",
		"token":    "abc123",
	}

	got, missing := r.Resolve("{{ base_url }}/v1?t={{token}}&e={{$env.TTYREQ_TEST_VAR}}&x={{missing}}&y={{missing}}", vars)
	want := "https://api.example.com/v1?t=abc123&e=from-env&x={{missing}}&y={{missing}}"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if len(missing) != 1 || missing[0] != "missing" {
		t.Fatalf("expected deduplicated missing=[missing], got %v", missing)
	}

	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	u, _ := r.Resolve("{{$uuid}}", nil)
	if !uuidRe.MatchString(u) {
		t.Fatalf("invalid uuid: %q", u)
	}
	ts, _ := r.Resolve("{{$timestamp}}|{{$timestampMs}}|{{$isoTimestamp}}|{{$randomInt}}", nil)
	parts := strings.Split(ts, "|")
	if len(parts) != 4 || parts[0] == "" || parts[1] == "" || !strings.Contains(parts[2], "T") {
		t.Fatalf("unexpected dynamic output: %q", ts)
	}
}

func TestResolveRequest(t *testing.T) {
	r := NewResolver()
	req := &domain.Request{
		Method: domain.MethodPOST,
		URL:    "{{host}}/items",
		QueryParams: []domain.KeyValue{
			{Key: "env", Value: "{{env_name}}", Enabled: true},
			{Key: "ignored", Value: "{{nope}}", Enabled: false},
		},
		Headers: []domain.KeyValue{
			{Key: "X-Org", Value: "{{org}}", Enabled: true},
		},
		Auth: domain.AuthConfig{
			Type:   domain.AuthBearer,
			Bearer: domain.BearerAuth{Token: "{{tok}}"},
		},
		Body: domain.BodyConfig{
			Type:    domain.BodyJSON,
			Content: `{"name":"{{name}}","bad":"{{unknown}}"}`,
		},
	}

	res, err := r.ResolveRequest(req, map[string]string{
		"host":     "http://localhost:8080",
		"env_name": "dev",
		"org":      "acme",
		"tok":      "s3cr3t",
		"name":     "widget",
	})
	if err != nil {
		t.Fatalf("ResolveRequest: %v", err)
	}
	if res.URL != "http://localhost:8080/items" || res.Query["env"] != "dev" || res.Headers["X-Org"] != "acme" {
		t.Fatalf("unexpected resolved request: %+v", res)
	}
	if res.Auth.Bearer.Token != "s3cr3t" {
		t.Fatalf("expected bearer token resolved, got %q", res.Auth.Bearer.Token)
	}
	if len(res.UnresolvedVars) != 1 || res.UnresolvedVars[0] != "unknown" {
		t.Fatalf("expected unresolved=[unknown] (disabled param ignored), got %v", res.UnresolvedVars)
	}
}
