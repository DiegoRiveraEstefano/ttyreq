package application

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/assertions"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/httpclient"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/logger"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/scripting"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/storage"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/template"
)

func TestExecutionPipelineEndToEnd(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":          true,
			"auth":        r.Header.Get("Authorization"),
			"org_mw":      r.Header.Get("X-Org-Trace"),
			"proj_header": r.Header.Get("X-Proj-Default"),
			"pre_hdr":     r.Header.Get("X-Pre"),
			"token":       "next-tok",
		})
	}))
	defer srv.Close()

	root := t.TempDir()
	repo := storage.NewFileRepository(root)
	wsSvc := NewWorkspaceService(repo)
	resolver := template.NewResolver()
	httpExec := httpclient.NewClient(5 * time.Second)
	eng := scripting.NewLuaEngine(2 * time.Second)
	eval := assertions.NewEvaluator(resolver)
	fileLog := logger.NewFileLogger(root, "logs/responses", 65536)
	execSvc := NewExecutionService(repo, wsSvc, resolver, httpExec, eng, eval, fileLog)

	org := &domain.Organization{
		Slug:      "acme",
		Name:      "Acme",
		Variables: []domain.KeyValue{{Key: "trace_id", Value: "t-99", Enabled: true}},
		Middlewares: []domain.MiddlewareRef{
			{Name: "trace", Phase: "around", ScriptPath: "scripts/trace.lua", Scope: "org", Enabled: true},
		},
	}
	if err := repo.SaveOrganization(org); err != nil {
		t.Fatal(err)
	}
	if err := repo.SaveScript(&domain.ScriptFile{
		Scope:   "org",
		OrgSlug: "acme",
		Name:    "trace",
		Content: `function intercept(req, next)
  req.set_header("X-Org-Trace", env.get("trace_id"))
  log("org trace attached")
  return next(req)
end`,
	}); err != nil {
		t.Fatal(err)
	}

	proj := &domain.Project{
		OrgSlug:        "acme",
		Slug:           "api",
		Name:           "API",
		DefaultHeaders: []domain.KeyValue{{Key: "X-Proj-Default", Value: "proj-v1", Enabled: true}},
		DefaultAuth:    domain.AuthConfig{Type: domain.AuthBearer, Bearer: domain.BearerAuth{Token: "{{secret_tok}}"}},
	}
	if err := repo.SaveProject(proj); err != nil {
		t.Fatal(err)
	}

	env := &domain.Environment{
		OrgSlug:     "acme",
		ProjectSlug: "api",
		Slug:        "dev",
		Name:        "Dev",
		Variables: []domain.KeyValue{
			{Key: "base_url", Value: srv.URL, Enabled: true},
			{Key: "secret_tok", Value: "my-secret", Enabled: true, Secret: true},
		},
	}
	if err := repo.SaveEnvironment(env); err != nil {
		t.Fatal(err)
	}

	req := &domain.Request{
		OrgSlug:     "acme",
		ProjectSlug: "api",
		Folder:      "health",
		Slug:        "ping",
		Name:        "Ping",
		Tags:        []string{"smoke", "health"},
		Method:      domain.MethodGET,
		URL:         "{{base_url}}/ping",
		Auth:        domain.AuthConfig{Type: domain.AuthInherit},
		Assertions: []domain.Assertion{
			{Expression: "res.status == 200", Enabled: true},
			{Expression: `res.body == {"ok": true, "auth": "Bearer my-secret", "org_mw": "t-99", "proj_header": "proj-v1", "pre_hdr": "from-pre", "token": "next-tok"}`, Enabled: true},
		},
		Scripts: domain.RequestScripts{
			PreRequest:   `req.set_header("X-Pre", "from-pre")`,
			PostResponse: `env.set("saved_token", res.json.token)`,
			Tests: `test("receives inherited auth and headers", function()
  expect(res.json.auth):to_equal("Bearer my-secret")
  expect(res.json.org_mw):to_equal("t-99")
end)`,
		},
	}
	if err := repo.SaveRequest(req); err != nil {
		t.Fatal(err)
	}

	result := execSvc.ExecuteRequest(context.Background(), req, "dev", true)
	if result.Error != nil {
		t.Fatalf("ExecuteRequest error: %v", result.Error)
	}
	passed, failed := result.TestCounts()
	if passed != 3 || failed != 0 {
		t.Fatalf("expected 3 passed 0 failed, got %d/%d tests=%+v", passed, failed, result.Tests)
	}
	if result.UpdatedEnvVars["saved_token"] != "next-tok" {
		t.Fatalf("expected saved_token=next-tok, got %+v", result.UpdatedEnvVars)
	}
	if result.SavedLogPath == "" {
		t.Fatalf("expected response log file to be created")
	}
	if _, err := os.Stat(result.SavedLogPath); err != nil {
		t.Fatalf("saved log file missing: %v", err)
	}

	// Verify request filtering.
	filtered := FilterRequests([]*domain.Request{req}, domain.RequestFilter{Query: "ping #smoke", Method: domain.MethodGET})
	if len(filtered) != 1 {
		t.Fatalf("expected 1 filtered request, got %d", len(filtered))
	}
}
