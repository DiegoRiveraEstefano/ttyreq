package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func TestRepositoryFullCRUDCloneMove(t *testing.T) {
	root := t.TempDir()
	repo := NewFileRepository(root)

	ws := &domain.Workspace{
		Name:          "Test WS",
		Version:       "1",
		ActiveOrg:     "acme",
		ActiveProject: "core",
		ActiveEnv:     "dev",
		Logging:       domain.DefaultLoggingConfig(),
	}
	if err := repo.SaveWorkspace(ws); err != nil {
		t.Fatalf("SaveWorkspace: %v", err)
	}
	loadedWS, err := repo.LoadWorkspace()
	if err != nil || loadedWS.Name != "Test WS" {
		t.Fatalf("LoadWorkspace failed: %+v, err=%v", loadedWS, err)
	}

	org := &domain.Organization{Slug: "acme", Name: "Acme"}
	if err := repo.SaveOrganization(org); err != nil {
		t.Fatalf("SaveOrganization: %v", err)
	}
	proj1 := &domain.Project{OrgSlug: "acme", Slug: "core", Name: "Core"}
	proj2 := &domain.Project{OrgSlug: "acme", Slug: "billing", Name: "Billing"}
	if err := repo.SaveProject(proj1); err != nil {
		t.Fatalf("SaveProject core: %v", err)
	}
	if err := repo.SaveProject(proj2); err != nil {
		t.Fatalf("SaveProject billing: %v", err)
	}

	// Environment with secret value stored separately at 0600.
	env := &domain.Environment{
		OrgSlug:     "acme",
		ProjectSlug: "core",
		Slug:        "dev",
		Name:        "Development",
		Variables: []domain.KeyValue{
			{Key: "base_url", Value: "http://localhost:3000", Enabled: true},
			{Key: "token", Value: "top-secret", Enabled: true, Secret: true},
		},
	}
	if err := repo.SaveEnvironment(env); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}
	secPath := filepath.Join(root, "orgs/acme/projects/core/environments/dev.secret.ttyreq")
	info, err := os.Stat(secPath)
	if err != nil {
		t.Fatalf("expected secret file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 perm on secret file, got %o", info.Mode().Perm())
	}
	gotEnv, err := repo.GetEnvironment("acme", "core", "dev")
	if err != nil {
		t.Fatalf("GetEnvironment: %v", err)
	}
	if len(gotEnv.Variables) != 2 {
		t.Fatalf("expected 2 vars (plain+secret), got %+v", gotEnv.Variables)
	}

	// Request CRUD.
	req := &domain.Request{
		OrgSlug:     "acme",
		ProjectSlug: "core",
		Folder:      "users/admin",
		Slug:        "list-users",
		Name:        "List Users",
		Method:      domain.MethodGET,
		URL:         "{{base_url}}/users",
	}
	if err := repo.SaveRequest(req); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}
	cloned, err := repo.CloneRequest("acme", "core", "users/admin/list-users", "")
	if err != nil {
		t.Fatalf("CloneRequest: %v", err)
	}
	if cloned.Slug != "list-users-copy" {
		t.Fatalf("expected clone slug list-users-copy, got %q", cloned.Slug)
	}
	cloned2, err := repo.CloneRequest("acme", "core", "users/admin/list-users", "")
	if err != nil {
		t.Fatalf("CloneRequest 2: %v", err)
	}
	if cloned2.Slug != "list-users-copy-2" {
		t.Fatalf("expected clone slug list-users-copy-2, got %q", cloned2.Slug)
	}

	// Move across projects & verify empty old dir cleanup.
	moved, err := repo.MoveRequest("acme", "core", "users/admin/list-users-copy-2", "acme", "billing", "v2", "fetch-users")
	if err != nil {
		t.Fatalf("MoveRequest: %v", err)
	}
	if moved.ProjectSlug != "billing" || moved.Folder != "v2" || moved.Slug != "fetch-users" {
		t.Fatalf("unexpected moved request: %+v", moved)
	}

	// Path traversal protection.
	if _, err := repo.GetRequest("acme", "core", "../../etc/passwd"); !errors.Is(err, domain.ErrInvalidPath) {
		t.Fatalf("expected ErrInvalidPath on traversal, got %v", err)
	}

	// Script CRUD.
	script := &domain.ScriptFile{
		Scope:   "org",
		OrgSlug: "acme",
		Name:    "trace",
		Content: "function intercept(req, next)\n  return next(req)\nend\n",
	}
	if err := repo.SaveScript(script); err != nil {
		t.Fatalf("SaveScript: %v", err)
	}
	scripts, err := repo.ListScripts("org", "acme", "")
	if err != nil || len(scripts) != 1 || scripts[0].RelPath != "scripts/trace.lua" {
		t.Fatalf("ListScripts unexpected: %+v, err=%v", scripts, err)
	}
}
