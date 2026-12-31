package application

import (
	"fmt"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
	"github.com/DiegoRiveraEstefano/ttyreq/internal/infrastructure/storage"
)

// WorkspaceService manages workspaces, orgs, projects, environments, variables, and middleware scripts.
type WorkspaceService struct {
	repo domain.WorkspaceRepository
}

// NewWorkspaceService constructs a WorkspaceService.
func NewWorkspaceService(repo domain.WorkspaceRepository) *WorkspaceService {
	return &WorkspaceService{repo: repo}
}

// EnsureInitialized loads the workspace and seeds a starter org/project/env/middleware/requests if empty.
func (s *WorkspaceService) EnsureInitialized() (*domain.Workspace, error) {
	ws, err := s.repo.LoadWorkspace()
	if err != nil {
		return nil, err
	}

	orgs, err := s.repo.ListOrganizations()
	if err != nil {
		return nil, err
	}
	if len(orgs) == 0 {
		org := &domain.Organization{
			Slug:        "default",
			Name:        "Default Organization",
			Description: "Starter organization for API projects",
			Variables: []domain.KeyValue{
				{Key: "org_name", Value: "default", Enabled: true},
			},
			Middlewares: []domain.MiddlewareRef{
				{
					Name:       "request-logger",
					Phase:      "around",
					ScriptPath: "scripts/request-logger.lua",
					Scope:      "org",
					Enabled:    true,
				},
			},
		}
		if err := s.repo.SaveOrganization(org); err != nil {
			return nil, err
		}
		starterMW := &domain.ScriptFile{
			Scope:   "org",
			OrgSlug: "default",
			Name:    "request-logger",
			RelPath: "scripts/request-logger.lua",
			Content: `-- Org-wide Lua middleware interceptor
-- Runs around every HTTP request in this organization.
function intercept(req, next)
  local start = os.clock()
  req.set_header("X-Client", "ttyreq")
  log("-> " .. req.method .. " " .. req.url)

  local res = next(req)
  local elapsed_ms = math.floor((os.clock() - start) * 1000)
  log("<- " .. tostring(res.status) .. " (" .. tostring(elapsed_ms) .. "ms)")
  return res
end
`,
		}
		if err := s.repo.SaveScript(starterMW); err != nil {
			return nil, err
		}

		proj := &domain.Project{
			OrgSlug:     "default",
			Slug:        "starter",
			Name:        "Starter API",
			Description: "Sample collection demonstrating .ttyreq, variables, assertions, and Lua tests",
			Variables: []domain.KeyValue{
				{Key: "api_version", Value: "v1", Enabled: true},
			},
			DefaultHeaders: []domain.KeyValue{
				{Key: "Accept", Value: "application/json", Enabled: true},
			},
			DefaultAuth: domain.AuthConfig{Type: domain.AuthNone},
		}
		if err := s.repo.SaveProject(proj); err != nil {
			return nil, err
		}

		env := &domain.Environment{
			OrgSlug:     "default",
			ProjectSlug: "starter",
			Slug:        "dev",
			Name:        "Development",
			Variables: []domain.KeyValue{
				{Key: "base_url", Value: "https://httpbin.org", Enabled: true},
				{Key: "sample_token", Value: "demo-token", Enabled: true, Secret: true},
			},
		}
		if err := s.repo.SaveEnvironment(env); err != nil {
			return nil, err
		}

		getReq := &domain.Request{
			OrgSlug:     "default",
			ProjectSlug: "starter",
			Folder:      "examples",
			Slug:        "health-get",
			Name:        "Health GET",
			Description: "Simple GET request with assertions and Lua test",
			Seq:         1,
			Tags:        []string{"demo", "get"},
			Method:      domain.MethodGET,
			URL:         "{{base_url}}/get",
			QueryParams: []domain.KeyValue{
				{Key: "client", Value: "ttyreq", Enabled: true},
				{Key: "org", Value: "{{org_name}}", Enabled: true},
			},
			Headers: []domain.KeyValue{
				{Key: "X-Request-ID", Value: "{{$uuid}}", Enabled: true},
			},
			Auth: domain.AuthConfig{Type: domain.AuthInherit},
			Body: domain.BodyConfig{Type: domain.BodyNone},
			Assertions: []domain.Assertion{
				{Expression: "res.status == 200", Enabled: true},
				{Expression: `res.headers["Content-Type"] contains "application/json"`, Enabled: true},
				{Expression: "res.body.args.client == \"ttyreq\"", Enabled: true},
			},
			Scripts: domain.RequestScripts{
				Tests: `test("echoes query args", function()
  expect(res.status):to_equal(200)
  expect(res.json.args.client):to_equal("ttyreq")
end)`,
			},
		}
		if err := s.repo.SaveRequest(getReq); err != nil {
			return nil, err
		}

		postReq := &domain.Request{
			OrgSlug:     "default",
			ProjectSlug: "starter",
			Folder:      "examples",
			Slug:        "echo-post",
			Name:        "Echo POST",
			Description: "POST JSON request with pre/post scripts",
			Seq:         2,
			Tags:        []string{"demo", "post", "json"},
			Method:      domain.MethodPOST,
			URL:         "{{base_url}}/post",
			Headers: []domain.KeyValue{
				{Key: "Content-Type", Value: "application/json", Enabled: true},
			},
			Auth: domain.AuthConfig{
				Type:   domain.AuthBearer,
				Bearer: domain.BearerAuth{Token: "{{sample_token}}"},
			},
			Body: domain.BodyConfig{
				Type: domain.BodyJSON,
				Content: `{
  "hello": "ttyreq",
  "version": "{{api_version}}",
  "timestamp": "{{$isoTimestamp}}"
}`,
			},
			Assertions: []domain.Assertion{
				{Expression: "res.status == 200", Enabled: true},
				{Expression: "res.body.json.hello == \"ttyreq\"", Enabled: true},
			},
			Scripts: domain.RequestScripts{
				PreRequest: `log("preparing echo payload")`,
				PostResponse: `if res.status == 200 and res.json and res.json.json then
  env.set("last_echo", res.json.json.hello)
end`,
				Tests: `test("returns posted json", function()
  expect(res.status):to_equal(200)
  expect(res.json.json.hello):to_equal("ttyreq")
end)`,
			},
		}
		if err := s.repo.SaveRequest(postReq); err != nil {
			return nil, err
		}

		ws.ActiveOrg = "default"
		ws.ActiveProject = "starter"
		ws.ActiveEnv = "dev"
		if ws.Name == "" {
			ws.Name = "ttyreq"
		}
		if err := s.repo.SaveWorkspace(ws); err != nil {
			return nil, err
		}
	}

	return ws, nil
}

func (s *WorkspaceService) LoadWorkspace() (*domain.Workspace, error) {
	return s.repo.LoadWorkspace()
}

func (s *WorkspaceService) SaveWorkspace(ws *domain.Workspace) error {
	return s.repo.SaveWorkspace(ws)
}

func (s *WorkspaceService) ListOrganizations() ([]*domain.Organization, error) {
	return s.repo.ListOrganizations()
}

func (s *WorkspaceService) GetOrganization(slug string) (*domain.Organization, error) {
	return s.repo.GetOrganization(slug)
}

func (s *WorkspaceService) CreateOrganization(name, description string) (*domain.Organization, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: organization name cannot be empty", domain.ErrValidation)
	}
	org := &domain.Organization{
		Slug:        storage.Slugify(name),
		Name:        name,
		Description: strings.TrimSpace(description),
	}
	if err := s.repo.SaveOrganization(org); err != nil {
		return nil, err
	}
	return org, nil
}

func (s *WorkspaceService) SaveOrganization(org *domain.Organization) error {
	return s.repo.SaveOrganization(org)
}

func (s *WorkspaceService) DeleteOrganization(slug string) error {
	return s.repo.DeleteOrganization(slug)
}

func (s *WorkspaceService) ListProjects(orgSlug string) ([]*domain.Project, error) {
	return s.repo.ListProjects(orgSlug)
}

func (s *WorkspaceService) GetProject(orgSlug, projectSlug string) (*domain.Project, error) {
	return s.repo.GetProject(orgSlug, projectSlug)
}

func (s *WorkspaceService) CreateProject(orgSlug, name, description string) (*domain.Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: project name cannot be empty", domain.ErrValidation)
	}
	proj := &domain.Project{
		OrgSlug:     orgSlug,
		Slug:        storage.Slugify(name),
		Name:        name,
		Description: strings.TrimSpace(description),
		DefaultAuth: domain.AuthConfig{Type: domain.AuthNone},
	}
	if err := s.repo.SaveProject(proj); err != nil {
		return nil, err
	}
	return proj, nil
}

func (s *WorkspaceService) SaveProject(proj *domain.Project) error {
	return s.repo.SaveProject(proj)
}

func (s *WorkspaceService) DeleteProject(orgSlug, projectSlug string) error {
	return s.repo.DeleteProject(orgSlug, projectSlug)
}

func (s *WorkspaceService) ListEnvironments(orgSlug, projectSlug string) ([]*domain.Environment, error) {
	return s.repo.ListEnvironments(orgSlug, projectSlug)
}

func (s *WorkspaceService) GetEnvironment(orgSlug, projectSlug, envSlug string) (*domain.Environment, error) {
	return s.repo.GetEnvironment(orgSlug, projectSlug, envSlug)
}

func (s *WorkspaceService) CreateEnvironment(orgSlug, projectSlug, name string) (*domain.Environment, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: environment name cannot be empty", domain.ErrValidation)
	}
	env := &domain.Environment{
		OrgSlug:     orgSlug,
		ProjectSlug: projectSlug,
		Slug:        storage.Slugify(name),
		Name:        name,
	}
	if err := s.repo.SaveEnvironment(env); err != nil {
		return nil, err
	}
	return env, nil
}

func (s *WorkspaceService) SaveEnvironment(env *domain.Environment) error {
	return s.repo.SaveEnvironment(env)
}

func (s *WorkspaceService) DeleteEnvironment(orgSlug, projectSlug, envSlug string) error {
	return s.repo.DeleteEnvironment(orgSlug, projectSlug, envSlug)
}

func (s *WorkspaceService) ListScripts(scope, orgSlug, projectSlug string) ([]*domain.ScriptFile, error) {
	return s.repo.ListScripts(scope, orgSlug, projectSlug)
}

func (s *WorkspaceService) GetScript(scope, orgSlug, projectSlug, relPath string) (*domain.ScriptFile, error) {
	return s.repo.GetScript(scope, orgSlug, projectSlug, relPath)
}

func (s *WorkspaceService) SaveScript(script *domain.ScriptFile) error {
	return s.repo.SaveScript(script)
}

func (s *WorkspaceService) DeleteScript(scope, orgSlug, projectSlug, relPath string) error {
	return s.repo.DeleteScript(scope, orgSlug, projectSlug, relPath)
}

// EffectiveVariables merges variables with precedence:
// Org vars < Project vars < Env vars < Env secrets < Request pre-request vars.
func (s *WorkspaceService) EffectiveVariables(orgSlug, projectSlug, envSlug string, reqPreVars []domain.KeyValue) (map[string]string, error) {
	vars := make(map[string]string)

	if orgSlug != "" {
		if org, err := s.repo.GetOrganization(orgSlug); err == nil {
			mergeKV(vars, org.Variables, false)
		}
	}
	if orgSlug != "" && projectSlug != "" {
		if proj, err := s.repo.GetProject(orgSlug, projectSlug); err == nil {
			mergeKV(vars, proj.Variables, false)
		}
	}
	if orgSlug != "" && projectSlug != "" && envSlug != "" {
		if env, err := s.repo.GetEnvironment(orgSlug, projectSlug, envSlug); err == nil {
			mergeKV(vars, env.Variables, false)
			mergeKV(vars, env.Variables, true)
		}
	}
	mergeKV(vars, reqPreVars, false)
	mergeKV(vars, reqPreVars, true)
	return vars, nil
}

func mergeKV(dst map[string]string, kvs []domain.KeyValue, onlySecret bool) {
	for _, kv := range kvs {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		if kv.Secret != onlySecret {
			continue
		}
		dst[kv.Key] = kv.Value
	}
}
