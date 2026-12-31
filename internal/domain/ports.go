package domain

import "context"

// WorkspaceRepository persists workspaces, organizations, projects, environments, requests, and scripts.
type WorkspaceRepository interface {
	LoadWorkspace() (*Workspace, error)
	SaveWorkspace(ws *Workspace) error

	ListOrganizations() ([]*Organization, error)
	GetOrganization(slug string) (*Organization, error)
	SaveOrganization(org *Organization) error
	DeleteOrganization(slug string) error

	ListProjects(orgSlug string) ([]*Project, error)
	GetProject(orgSlug, projectSlug string) (*Project, error)
	SaveProject(proj *Project) error
	DeleteProject(orgSlug, projectSlug string) error

	ListEnvironments(orgSlug, projectSlug string) ([]*Environment, error)
	GetEnvironment(orgSlug, projectSlug, envSlug string) (*Environment, error)
	SaveEnvironment(env *Environment) error
	DeleteEnvironment(orgSlug, projectSlug, envSlug string) error

	ListRequests(orgSlug, projectSlug string) ([]*Request, error)
	GetRequest(orgSlug, projectSlug, relID string) (*Request, error)
	SaveRequest(req *Request) error
	DeleteRequest(orgSlug, projectSlug, relID string) error
	CloneRequest(orgSlug, projectSlug, relID, newName string) (*Request, error)
	MoveRequest(srcOrg, srcProject, relID, dstOrg, dstProject, dstFolder, newSlug string) (*Request, error)

	ListScripts(scope, orgSlug, projectSlug string) ([]*ScriptFile, error)
	GetScript(scope, orgSlug, projectSlug, relPath string) (*ScriptFile, error)
	SaveScript(script *ScriptFile) error
	DeleteScript(scope, orgSlug, projectSlug, relPath string) error
}

// TemplateResolver interpolates {{var}} and dynamic {{$...}} placeholders.
type TemplateResolver interface {
	Resolve(input string, vars map[string]string) (resolved string, unresolved []string)
	ResolveRequest(req *Request, vars map[string]string) (*ResolvedRequest, error)
}

// HTTPExecutor sends a resolved request over HTTP.
type HTTPExecutor interface {
	Execute(ctx context.Context, req *ResolvedRequest) (*Response, error)
}

// ScriptEngine executes sandboxed Lua lifecycle scripts, middlewares, and test suites.
type ScriptEngine interface {
	RunPreRequest(ctx context.Context, code string, state *ScriptState) error
	RunPostResponse(ctx context.Context, code string, state *ScriptState) error
	RunTests(ctx context.Context, code string, state *ScriptState) ([]TestResult, error)
	ExecuteWithMiddlewares(
		ctx context.Context,
		middlewares []LoadedMiddleware,
		state *ScriptState,
		transport func(context.Context, *ResolvedRequest) (*Response, error),
	) (*Response, error)
}

// AssertionEvaluator evaluates declarative assertions against a response.
type AssertionEvaluator interface {
	Evaluate(assertions []Assertion, res *Response, vars map[string]string) []TestResult
}

// ResponseLogger stores and queries response snapshots on disk.
type ResponseLogger interface {
	Save(entry ResponseLogEntry) (string, error)
	List(orgSlug, projectSlug, requestID string, limit int) ([]ResponseLogEntry, error)
	Read(filePath string) (*ResponseLogEntry, error)
}
