package application

import (
	"context"
	"strings"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

// ExecutionService orchestrates variables, scripts, middlewares, HTTP transport, assertions, tests, and logging.
type ExecutionService struct {
	repo     domain.WorkspaceRepository
	wsSvc    *WorkspaceService
	resolver domain.TemplateResolver
	httpExec domain.HTTPExecutor
	scripts  domain.ScriptEngine
	asserts  domain.AssertionEvaluator
	logger   domain.ResponseLogger
}

// NewExecutionService builds an ExecutionService from domain ports.
func NewExecutionService(
	repo domain.WorkspaceRepository,
	wsSvc *WorkspaceService,
	resolver domain.TemplateResolver,
	httpExec domain.HTTPExecutor,
	scripts domain.ScriptEngine,
	asserts domain.AssertionEvaluator,
	logger domain.ResponseLogger,
) *ExecutionService {
	return &ExecutionService{
		repo:     repo,
		wsSvc:    wsSvc,
		resolver: resolver,
		httpExec: httpExec,
		scripts:  scripts,
		asserts:  asserts,
		logger:   logger,
	}
}

// ExecuteRequest runs the full request pipeline:
//  1. Load org, project, env, and effective variables
//  2. Merge project default headers and inherit project auth when AuthInherit is set
//  3. Run pre-request Lua script, then resolve {{vars}} across the request
//  4. Load enabled org + project middlewares and execute HTTP request through them
//  5. Run post-response Lua script
//  6. Evaluate declarative assertions
//  7. Run Lua test suite
//  8. Optionally persist response log snapshot
func (s *ExecutionService) ExecuteRequest(
	ctx context.Context,
	req *domain.Request,
	envSlug string,
	saveLog bool,
) *domain.ExecutionResult {
	start := time.Now()
	result := &domain.ExecutionResult{
		Request:        req.Clone(),
		UpdatedEnvVars: make(map[string]string),
	}

	orgSlug := req.OrgSlug
	projSlug := req.ProjectSlug

	var org *domain.Organization
	var proj *domain.Project
	if orgSlug != "" {
		org, _ = s.repo.GetOrganization(orgSlug)
	}
	if orgSlug != "" && projSlug != "" {
		proj, _ = s.repo.GetProject(orgSlug, projSlug)
	}

	envVars, _ := s.wsSvc.EffectiveVariables(orgSlug, projSlug, envSlug, req.PreVars)
	if envVars == nil {
		envVars = make(map[string]string)
	}
	workingVars := make(map[string]string, len(envVars))
	for k, v := range envVars {
		workingVars[k] = v
	}

	// Prepare request copy with project defaults merged.
	effectiveReq := req.Clone()
	if proj != nil {
		if effectiveReq.Auth.Type == domain.AuthInherit {
			effectiveReq.Auth = proj.DefaultAuth
		}
		if len(proj.DefaultHeaders) > 0 {
			existing := make(map[string]bool)
			for _, h := range effectiveReq.Headers {
				existing[strings.ToLower(h.Key)] = true
			}
			var merged []domain.KeyValue
			for _, dh := range proj.DefaultHeaders {
				if dh.Enabled && !existing[strings.ToLower(dh.Key)] {
					merged = append(merged, dh)
				}
			}
			effectiveReq.Headers = append(merged, effectiveReq.Headers...)
		}
	}

	// Initial interpolation pass so pre-request script can inspect resolved fields (e.g. req.body).
	initialResolved, err := s.resolver.ResolveRequest(effectiveReq, workingVars)
	if err != nil {
		result.Error = err
		result.Duration = time.Since(start)
		return result
	}

	state := &domain.ScriptState{
		Request:        initialResolved,
		Env:            envVars,
		Vars:           workingVars,
		UpdatedEnvVars: make(map[string]string),
	}

	// Run pre-request script (may mutate req or env/vars).
	if strings.TrimSpace(req.Scripts.PreRequest) != "" {
		if err := s.scripts.RunPreRequest(ctx, req.Scripts.PreRequest, state); err != nil {
			result.Logs = state.Logs
			result.Resolved = state.Request
			result.Error = err
			result.Duration = time.Since(start)
			return result
		}
		// Re-resolve any {{vars}} newly updated by env.set / vars.set in pre-request script.
		reResolved := s.reResolveResolvedRequest(state.Request, state.Vars)
		state.Request = reResolved
	}

	result.Resolved = state.Request.Clone()

	// Load enabled Org -> Project middlewares.
	var middlewares []domain.LoadedMiddleware
	if org != nil {
		for _, mw := range org.Middlewares {
			if !mw.Enabled {
				continue
			}
			sf, err := s.repo.GetScript("org", orgSlug, "", mw.ScriptPath)
			if err != nil {
				state.AddLog("mw:org/"+mw.Name, "warn", "could not load script: "+err.Error())
				continue
			}
			ref := mw
			ref.Scope = "org"
			middlewares = append(middlewares, domain.LoadedMiddleware{Ref: ref, Content: sf.Content})
		}
	}
	if proj != nil {
		for _, mw := range proj.Middlewares {
			if !mw.Enabled {
				continue
			}
			sf, err := s.repo.GetScript("project", orgSlug, projSlug, mw.ScriptPath)
			if err != nil {
				state.AddLog("mw:project/"+mw.Name, "warn", "could not load script: "+err.Error())
				continue
			}
			ref := mw
			ref.Scope = "project"
			middlewares = append(middlewares, domain.LoadedMiddleware{Ref: ref, Content: sf.Content})
		}
	}

	// Execute HTTP request through middleware chain.
	resp, err := s.scripts.ExecuteWithMiddlewares(ctx, middlewares, state, s.httpExec.Execute)
	if err != nil {
		result.Logs = state.Logs
		result.Resolved = state.Request.Clone()
		result.UpdatedEnvVars = state.UpdatedEnvVars
		result.Error = err
		result.Duration = time.Since(start)
		return result
	}
	state.Response = resp
	result.Response = resp
	result.Resolved = state.Request.Clone()

	// Post-response script.
	if strings.TrimSpace(req.Scripts.PostResponse) != "" {
		if err := s.scripts.RunPostResponse(ctx, req.Scripts.PostResponse, state); err != nil {
			state.AddLog("post-response", "error", err.Error())
		}
	}

	// Declarative assertions.
	if len(req.Assertions) > 0 {
		result.Tests = append(result.Tests, s.asserts.Evaluate(req.Assertions, state.Response, state.Vars)...)
	}

	// Lua tests.
	if strings.TrimSpace(req.Scripts.Tests) != "" {
		scriptTests, err := s.scripts.RunTests(ctx, req.Scripts.Tests, state)
		result.Tests = append(result.Tests, scriptTests...)
		if err != nil {
			state.AddLog("tests", "error", err.Error())
		}
	}

	result.Logs = state.Logs
	result.UpdatedEnvVars = state.UpdatedEnvVars
	result.Duration = time.Since(start)

	if saveLog && s.logger != nil {
		if path, logErr := s.SaveResponseLog(result, orgSlug, projSlug, envSlug); logErr == nil {
			result.SavedLogPath = path
		} else {
			result.Logs = append(result.Logs, domain.LogMessage{
				Source:    "logger",
				Level:     "error",
				Message:   "failed to save response log: " + logErr.Error(),
				Timestamp: time.Now(),
			})
		}
	}

	return result
}

func (s *ExecutionService) reResolveResolvedRequest(r *domain.ResolvedRequest, vars map[string]string) *domain.ResolvedRequest {
	seen := make(map[string]bool)
	var missing []string
	resolve := func(in string) string {
		out, u := s.resolver.Resolve(in, vars)
		for _, m := range u {
			if !seen[m] {
				seen[m] = true
				missing = append(missing, m)
			}
		}
		return out
	}
	cp := r.Clone()
	cp.URL = resolve(cp.URL)
	cp.Body = resolve(cp.Body)
	cp.GraphQLVars = resolve(cp.GraphQLVars)
	for k, v := range cp.Headers {
		cp.Headers[k] = resolve(v)
	}
	for k, v := range cp.Query {
		cp.Query[k] = resolve(v)
	}
	cp.UnresolvedVars = missing
	return cp
}

// SaveResponseLog persists an ExecutionResult snapshot via ResponseLogger.
func (s *ExecutionService) SaveResponseLog(result *domain.ExecutionResult, orgSlug, projectSlug, envSlug string) (string, error) {
	if s.logger == nil || result == nil || result.Response == nil {
		return "", nil
	}
	passed, failed := result.TestCounts()
	reqID := ""
	reqName := ""
	if result.Request != nil {
		reqID = result.Request.RelID()
		reqName = result.Request.Name
	}
	method := ""
	reqURL := ""
	var reqHeaders map[string]string
	reqBody := ""
	if result.Resolved != nil {
		method = string(result.Resolved.Method)
		reqURL = result.Resolved.URL
		reqHeaders = result.Resolved.Headers
		reqBody = result.Resolved.Body
	}
	entry := domain.ResponseLogEntry{
		Timestamp:       result.Response.Timestamp,
		OrgSlug:         orgSlug,
		ProjectSlug:     projectSlug,
		EnvSlug:         envSlug,
		RequestID:       reqID,
		RequestName:     reqName,
		Method:          method,
		URL:             reqURL,
		StatusCode:      result.Response.StatusCode,
		Status:          result.Response.Status,
		DurationMs:      result.Response.Duration.Milliseconds(),
		SizeBytes:       result.Response.SizeBytes,
		RequestHeaders:  reqHeaders,
		RequestBody:     reqBody,
		ResponseHeaders: result.Response.Headers,
		ResponseBody:    string(result.Response.Body),
		Tests:           result.Tests,
		PassedCount:     passed,
		FailedCount:     failed,
	}
	return s.logger.Save(entry)
}

func (s *ExecutionService) ListResponseLogs(orgSlug, projectSlug, requestID string, limit int) ([]domain.ResponseLogEntry, error) {
	if s.logger == nil {
		return nil, nil
	}
	return s.logger.List(orgSlug, projectSlug, requestID, limit)
}

func (s *ExecutionService) ReadResponseLog(filePath string) (*domain.ResponseLogEntry, error) {
	if s.logger == nil {
		return nil, domain.ErrNotFound
	}
	return s.logger.Read(filePath)
}
