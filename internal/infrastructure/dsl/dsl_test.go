package dsl

import (
	"reflect"
	"strings"
	"testing"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func TestRequestRoundTripJSONAndLua(t *testing.T) {
	orig := &domain.Request{
		Name:        "Create User",
		Description: "Creates a new user account",
		Seq:         2,
		Tags:        []string{"users", "write"},
		Method:      domain.MethodPOST,
		URL:         "{{base_url}}/api/v1/users",
		QueryParams: []domain.KeyValue{
			{Key: "dry_run", Value: "false", Enabled: true},
			{Key: "debug", Value: "1", Enabled: false},
		},
		Headers: []domain.KeyValue{
			{Key: "Content-Type", Value: "application/json", Enabled: true},
			{Key: "X-Custom", Value: "a:b:c", Enabled: true},
			{Key: "X-Disabled", Value: "skip", Enabled: false},
		},
		Auth: domain.AuthConfig{
			Type:   domain.AuthBearer,
			Bearer: domain.BearerAuth{Token: "{{api_token}}"},
		},
		Body: domain.BodyConfig{
			Type: domain.BodyJSON,
			Content: `{
  "name": "Ada",
  "nested": {
    "role": "admin"
  }
}`,
		},
		PreVars: []domain.KeyValue{
			{Key: "req_id", Value: "{{$uuid}}", Enabled: true},
		},
		Assertions: []domain.Assertion{
			{Expression: "res.status == 201", Enabled: true},
			{Expression: `res.body == {"ok": true, "role": "admin"}`, Enabled: true},
			{Expression: "res.time < 500", Enabled: false},
		},
		Scripts: domain.RequestScripts{
			PreRequest: `-- set dynamic header
local ts = os.time()
req.set_header("X-Timestamp", tostring(ts))`,
			PostResponse: `if res.status == 201 then
  env.set("last_user_id", tostring(res.json.id))
end`,
			Tests: `test("creates user", function()
  local obj = { a = 1, b = { 2, 3 } }
  expect(res.status):to_equal(201)
  expect(obj.a):to_equal(1)
end)`,
		},
	}

	formatted := FormatRequest(orig)
	parsed, err := ParseRequest(formatted)
	if err != nil {
		t.Fatalf("ParseRequest failed: %v\ncontent:\n%s", err, formatted)
	}

	if !reflect.DeepEqual(orig, parsed) {
		t.Fatalf("round-trip mismatch:\norig:   %+v\nparsed: %+v\nformatted:\n%s", orig, parsed, formatted)
	}

	// Deterministic formatting check.
	reformatted := FormatRequest(parsed)
	if reformatted != formatted {
		t.Fatalf("formatting is not deterministic:\nfirst:\n%s\nsecond:\n%s", formatted, reformatted)
	}
}

func TestRequestAllAuthAndBodyTypes(t *testing.T) {
	cases := []struct {
		name string
		req  *domain.Request
	}{
		{
			name: "basic auth + form",
			req: &domain.Request{
				Method: domain.MethodPOST,
				URL:    "https://example.com/login",
				Auth: domain.AuthConfig{
					Type:  domain.AuthBasic,
					Basic: domain.BasicAuth{Username: "alice", Password: "secret"},
				},
				Body: domain.BodyConfig{
					Type: domain.BodyFormURLEncoded,
					Form: []domain.KeyValue{
						{Key: "a", Value: "1", Enabled: true},
						{Key: "b", Value: "2", Enabled: false},
					},
				},
			},
		},
		{
			name: "apikey + multipart",
			req: &domain.Request{
				Method: domain.MethodPUT,
				URL:    "https://example.com/upload",
				Auth: domain.AuthConfig{
					Type:   domain.AuthAPIKey,
					APIKey: domain.APIKeyAuth{Key: "X-API-Key", Value: "abc", Placement: "query"},
				},
				Body: domain.BodyConfig{
					Type: domain.BodyMultipart,
					Multipart: []domain.KeyValue{
						{Key: "file", Value: "@file:/tmp/a.txt", Enabled: true},
					},
				},
			},
		},
		{
			name: "oauth2 + graphql",
			req: &domain.Request{
				Method: domain.MethodPOST,
				URL:    "https://example.com/graphql",
				Auth: domain.AuthConfig{
					Type: domain.AuthOAuth2,
					OAuth2: domain.OAuth2Auth{
						GrantType:    "client_credentials",
						TokenURL:     "https://auth.example.com/token",
						ClientID:     "cid",
						ClientSecret: "csec",
						Scope:        "read write",
						HeaderPrefix: "Bearer",
					},
				},
				Body: domain.BodyConfig{
					Type:        domain.BodyGraphQL,
					Content:     "query { viewer { id } }",
					GraphQLVars: `{"limit": 10}`,
				},
			},
		},
		{
			name: "inherit + xml",
			req: &domain.Request{
				Method: domain.MethodPOST,
				URL:    "https://example.com/xml",
				Auth:   domain.AuthConfig{Type: domain.AuthInherit},
				Body:   domain.BodyConfig{Type: domain.BodyXML, Content: "<root><item>1</item></root>"},
			},
		},
		{
			name: "text body",
			req: &domain.Request{
				Method: domain.MethodPOST,
				URL:    "https://example.com/text",
				Auth:   domain.AuthConfig{Type: domain.AuthNone},
				Body:   domain.BodyConfig{Type: domain.BodyText, Content: "hello\n\nworld"},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := FormatRequest(tc.req)
			got, err := ParseRequest(raw)
			if err != nil {
				t.Fatalf("ParseRequest error: %v\nraw:\n%s", err, raw)
			}
			if !reflect.DeepEqual(tc.req, got) {
				t.Fatalf("mismatch:\nwant: %+v\ngot:  %+v", tc.req, got)
			}
		})
	}
}

func TestEntitiesRoundTrip(t *testing.T) {
	ws := &domain.Workspace{
		Name:          "demo",
		Version:       "1",
		ActiveOrg:     "acme",
		ActiveProject: "api",
		ActiveEnv:     "dev",
		Logging: domain.LoggingConfig{
			Enabled:      true,
			Dir:          "logs/responses",
			MaxBodyBytes: 65536,
		},
	}
	gotWS, err := ParseWorkspace(FormatWorkspace(ws))
	if err != nil {
		t.Fatalf("ParseWorkspace: %v", err)
	}
	if !reflect.DeepEqual(ws, gotWS) {
		t.Fatalf("ws mismatch: want %+v, got %+v", ws, gotWS)
	}

	org := &domain.Organization{
		Name:        "Acme Corp",
		Description: "Core APIs",
		Variables:   []domain.KeyValue{{Key: "org_header", Value: "acme", Enabled: true}},
		Middlewares: []domain.MiddlewareRef{
			{Name: "trace", Phase: "around", ScriptPath: "scripts/trace.lua", Scope: "org", Enabled: true},
			{Name: "disabled", Phase: "request", ScriptPath: "scripts/disabled.lua", Scope: "org", Enabled: false},
		},
	}
	gotOrg, err := ParseOrganization(FormatOrganization(org))
	if err != nil {
		t.Fatalf("ParseOrganization: %v", err)
	}
	if !reflect.DeepEqual(org, gotOrg) {
		t.Fatalf("org mismatch: want %+v, got %+v", org, gotOrg)
	}

	proj := &domain.Project{
		Name:           "Billing API",
		Description:    "Payments",
		Variables:      []domain.KeyValue{{Key: "version", Value: "v2", Enabled: true}},
		DefaultHeaders: []domain.KeyValue{{Key: "Accept", Value: "application/json", Enabled: true}},
		DefaultAuth:    domain.AuthConfig{Type: domain.AuthBearer, Bearer: domain.BearerAuth{Token: "{{token}}"}},
		Middlewares: []domain.MiddlewareRef{
			{Name: "signer", Phase: "request", ScriptPath: "scripts/signer.lua", Scope: "project", Enabled: true},
		},
	}
	gotProj, err := ParseProject(FormatProject(proj))
	if err != nil {
		t.Fatalf("ParseProject: %v", err)
	}
	if !reflect.DeepEqual(proj, gotProj) {
		t.Fatalf("proj mismatch: want %+v, got %+v", proj, gotProj)
	}

	env := &domain.Environment{
		Name: "Development",
		Variables: []domain.KeyValue{
			{Key: "base_url", Value: "http://localhost:8080", Enabled: true},
			{Key: "api_key", Value: "super-secret", Enabled: true, Secret: true},
		},
	}
	envText := FormatEnvironment(env)
	if strings.Contains(envText, "super-secret") {
		t.Fatalf("secret value leaked into tracked env file:\n%s", envText)
	}
	gotEnv, err := ParseEnvironment(envText)
	if err != nil {
		t.Fatalf("ParseEnvironment: %v", err)
	}
	if len(gotEnv.SecretKeys) != 1 || gotEnv.SecretKeys[0] != "api_key" {
		t.Fatalf("expected secret key api_key, got %+v", gotEnv.SecretKeys)
	}

	secText := FormatSecrets([]domain.KeyValue{{Key: "api_key", Value: "super-secret", Enabled: true, Secret: true}})
	gotSec, err := ParseSecrets(secText)
	if err != nil {
		t.Fatalf("ParseSecrets: %v", err)
	}
	if len(gotSec) != 1 || gotSec[0].Value != "super-secret" || !gotSec[0].Secret {
		t.Fatalf("unexpected parsed secrets: %+v", gotSec)
	}
}
