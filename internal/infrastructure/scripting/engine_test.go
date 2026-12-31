package scripting

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func TestSandboxBlocksUnsafeLibsAndTimeout(t *testing.T) {
	eng := NewLuaEngine(100 * time.Millisecond)
	state := &domain.ScriptState{Request: &domain.ResolvedRequest{Headers: map[string]string{}, Query: map[string]string{}}}

	// io must be nil, os.execute must be nil.
	err := eng.RunPreRequest(context.Background(), `
		assert(io == nil, "io should be blocked")
		assert(os.execute == nil, "os.execute should be blocked")
		assert(loadfile == nil, "loadfile should be blocked")
		assert(package == nil, "package should be blocked")
	`, state)
	if err != nil {
		t.Fatalf("sandbox assertion failed: %v", err)
	}

	// Infinite loop hits timeout.
	err = eng.RunPreRequest(context.Background(), `while true do end`, state)
	if !errors.Is(err, domain.ErrScriptTimeout) {
		t.Fatalf("expected ErrScriptTimeout, got %v", err)
	}
}

func TestPrePostScriptsAndCrypto(t *testing.T) {
	eng := NewLuaEngine(2 * time.Second)
	state := &domain.ScriptState{
		Request: &domain.ResolvedRequest{
			Method:  domain.MethodPOST,
			URL:     "http://localhost/pay",
			Body:    `{"amount":10}`,
			Headers: map[string]string{},
			Query:   map[string]string{},
		},
		Env:  map[string]string{"secret": "k1"},
		Vars: map[string]string{},
	}

	err := eng.RunPreRequest(context.Background(), `
		local sig = crypto.hmac_sha256(env.get("secret"), req.body)
		req.set_header("X-Signature", sig)
		log("signed payload")
	`, state)
	if err != nil {
		t.Fatalf("RunPreRequest: %v", err)
	}
	if len(state.Request.Headers["X-Signature"]) != 64 {
		t.Fatalf("expected sha256 hex signature, got %q", state.Request.Headers["X-Signature"])
	}

	state.Response = &domain.Response{
		StatusCode: 200,
		Status:     "200 OK",
		Body:       []byte(`{"token":"jwt-abc"}`),
		Headers:    map[string][]string{"Content-Type": {"application/json"}},
	}
	err = eng.RunPostResponse(context.Background(), `
		env.set("auth_token", res.json.token)
	`, state)
	if err != nil {
		t.Fatalf("RunPostResponse: %v", err)
	}
	if state.UpdatedEnvVars["auth_token"] != "jwt-abc" {
		t.Fatalf("expected auth_token saved, got %+v", state.UpdatedEnvVars)
	}
}

func TestMiddlewareInterceptorRetryMockAndHooks(t *testing.T) {
	eng := NewLuaEngine(2 * time.Second)
	state := &domain.ScriptState{
		Request: &domain.ResolvedRequest{
			Method:  domain.MethodGET,
			URL:     "http://localhost/data",
			Headers: map[string]string{},
			Query:   map[string]string{},
		},
		Env:  map[string]string{},
		Vars: map[string]string{},
	}

	calls := 0
	mws := []domain.LoadedMiddleware{
		{
			Ref: domain.MiddlewareRef{Name: "retry", Scope: "org", Phase: "around", Enabled: true},
			Content: `
				function intercept(req, next)
					req.set_header("X-Org-MW", "yes")
					local res = next(req)
					if res.status == 503 then
						log("retrying after 503")
						res = next(req)
					end
					res.headers["X-Intercepted"] = "true"
					return res
				end
			`,
		},
		{
			Ref: domain.MiddlewareRef{Name: "hooks", Scope: "project", Phase: "around", Enabled: true},
			Content: `
				function on_request(req, ctx)
					req.set_header("X-Proj-Hook", ctx.name)
				end
				function on_response(req, res, ctx)
					log("got status " .. tostring(res.status))
				end
			`,
		},
	}

	resp, err := eng.ExecuteWithMiddlewares(context.Background(), mws, state, func(_ context.Context, req *domain.ResolvedRequest) (*domain.Response, error) {
		calls++
		if req.Headers["X-Org-MW"] != "yes" || req.Headers["X-Proj-Hook"] != "hooks" {
			t.Fatalf("missing middleware headers: %+v", req.Headers)
		}
		if calls == 1 {
			return &domain.Response{StatusCode: 503, Status: "503 Service Unavailable", Body: []byte("temp")}, nil
		}
		return &domain.Response{StatusCode: 200, Status: "200 OK", Body: []byte(`{"ok":true}`)}, nil
	})
	if err != nil {
		t.Fatalf("ExecuteWithMiddlewares: %v", err)
	}
	if calls != 2 || resp.StatusCode != 200 || resp.Headers["X-Intercepted"][0] != "true" {
		t.Fatalf("unexpected retry outcome: calls=%d resp=%+v", calls, resp)
	}

	// Short-circuit mock interceptor.
	mockMW := []domain.LoadedMiddleware{
		{
			Ref: domain.MiddlewareRef{Name: "mock", Scope: "project", Enabled: true},
			Content: `
				function intercept(req, next)
					return { status = 201, body = '{"mocked":true}', headers = { ["X-Mock"] = "1" } }
				end
			`,
		},
	}
	mockCalls := 0
	mockResp, err := eng.ExecuteWithMiddlewares(context.Background(), mockMW, state, func(_ context.Context, _ *domain.ResolvedRequest) (*domain.Response, error) {
		mockCalls++
		return nil, nil
	})
	if err != nil || mockCalls != 0 || mockResp.StatusCode != 201 || !strings.Contains(string(mockResp.Body), "mocked") {
		t.Fatalf("short-circuit mock failed: calls=%d resp=%+v err=%v", mockCalls, mockResp, err)
	}
}

func TestLuaExpectDSL(t *testing.T) {
	eng := NewLuaEngine(2 * time.Second)
	state := &domain.ScriptState{
		Request: &domain.ResolvedRequest{Headers: map[string]string{}, Query: map[string]string{}},
		Response: &domain.Response{
			StatusCode: 200,
			Body:       []byte(`{"items":[1,2,3],"msg":"hello world"}`),
		},
	}
	results, err := eng.RunTests(context.Background(), `
		test("passing suite", function()
			expect(res.status):to_equal(200)
			expect(res.json.items):to_have_length(3)
			expect(res.json.msg):to_contain("world")
			expect(res.json.msg):to_match("^hello")
			assert_eq(res.json.items[1], 1)
		end)
		test("failing suite", function()
			expect(res.status):to_equal(404)
		end)
	`, state)
	if err != nil {
		t.Fatalf("RunTests error: %v", err)
	}
	if len(results) != 2 || !results[0].Passed || results[1].Passed {
		t.Fatalf("unexpected test results: %+v", results)
	}
}
