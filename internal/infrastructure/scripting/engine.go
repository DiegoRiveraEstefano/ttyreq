package scripting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

// LuaEngine implements domain.ScriptEngine using sandboxed gopher-lua VMs.
type LuaEngine struct {
	timeout time.Duration
}

// NewLuaEngine creates a Lua scripting engine with the specified per-script timeout.
func NewLuaEngine(timeout time.Duration) *LuaEngine {
	if timeout <= 0 {
		timeout = defaultScriptTimeout
	}
	return &LuaEngine{timeout: timeout}
}

func (e *LuaEngine) wrapErr(source string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "context deadline exceeded") {
		return fmt.Errorf("%s: %w", source, domain.ErrScriptTimeout)
	}
	return fmt.Errorf("%s: %s", source, cleanLuaErr(err))
}

// RunPreRequest executes the request's pre-request Lua script.
func (e *LuaEngine) RunPreRequest(ctx context.Context, code string, state *domain.ScriptState) error {
	if strings.TrimSpace(code) == "" {
		return nil
	}
	L, cancel := newSandboxedState(ctx, e.timeout)
	defer cancel()
	defer L.Close()

	registerStandardAPI(L, state, "pre-request")
	reqTbl := buildReqTable(L, state)
	L.SetGlobal("req", reqTbl)

	if err := L.DoString(code); err != nil {
		if state.Aborted {
			return fmt.Errorf("%w: %s", domain.ErrRequestAborted, state.AbortReason)
		}
		return e.wrapErr("pre-request", err)
	}
	syncReqFromLua(reqTbl, state.Request)
	return nil
}

// RunPostResponse executes the request's post-response Lua script.
func (e *LuaEngine) RunPostResponse(ctx context.Context, code string, state *domain.ScriptState) error {
	if strings.TrimSpace(code) == "" {
		return nil
	}
	L, cancel := newSandboxedState(ctx, e.timeout)
	defer cancel()
	defer L.Close()

	registerStandardAPI(L, state, "post-response")
	L.SetGlobal("req", buildReqTable(L, state))
	resTbl := buildResTable(L, state.Response)
	L.SetGlobal("res", resTbl)

	if err := L.DoString(code); err != nil {
		return e.wrapErr("post-response", err)
	}
	return nil
}

// RunTests executes the request's Lua test suite (`test(name, fn)` / `expect(...)`).
func (e *LuaEngine) RunTests(ctx context.Context, code string, state *domain.ScriptState) ([]domain.TestResult, error) {
	if strings.TrimSpace(code) == "" {
		return nil, nil
	}
	L, cancel := newSandboxedState(ctx, e.timeout)
	defer cancel()
	defer L.Close()

	var results []domain.TestResult
	registerStandardAPI(L, state, "tests")
	registerTestDSL(L, &results)
	L.SetGlobal("req", buildReqTable(L, state))
	L.SetGlobal("res", buildResTable(L, state.Response))

	if err := L.DoString(code); err != nil {
		return results, e.wrapErr("tests", err)
	}
	return results, nil
}

// ExecuteWithMiddlewares runs enabled org & project Lua middlewares around transport.
// Each middleware script runs in its own isolated sandboxed LState and may define:
//   - intercept(req, next) -> res  (full onion/Axios-style interceptor; supports retries & mocking)
//   - on_request(req, ctx)         (mutates req before transport)
//   - on_response(req, res, ctx)   (inspects/mutates res after transport)
func (e *LuaEngine) ExecuteWithMiddlewares(
	ctx context.Context,
	middlewares []domain.LoadedMiddleware,
	state *domain.ScriptState,
	transport func(context.Context, *domain.ResolvedRequest) (*domain.Response, error),
) (*domain.Response, error) {
	active := make([]domain.LoadedMiddleware, 0, len(middlewares))
	for _, mw := range middlewares {
		if mw.Ref.Enabled && strings.TrimSpace(mw.Content) != "" {
			active = append(active, mw)
		}
	}

	var runChain func(idx int) (*domain.Response, error)
	runChain = func(idx int) (*domain.Response, error) {
		if idx >= len(active) {
			return transport(ctx, state.Request)
		}
		mw := active[idx]
		source := fmt.Sprintf("mw:%s/%s", mw.Ref.Scope, mw.Ref.Name)
		return e.runOneMiddleware(ctx, source, mw, state, func() (*domain.Response, error) {
			return runChain(idx + 1)
		})
	}

	return runChain(0)
}

func (e *LuaEngine) runOneMiddleware(
	ctx context.Context,
	source string,
	mw domain.LoadedMiddleware,
	state *domain.ScriptState,
	nextFn func() (*domain.Response, error),
) (*domain.Response, error) {
	L, cancel := newSandboxedState(ctx, e.timeout)
	defer cancel()
	defer L.Close()

	registerStandardAPI(L, state, source)
	if err := L.DoString(mw.Content); err != nil {
		return nil, e.wrapErr(source, err)
	}

	reqTbl := buildReqTable(L, state)
	ctxTbl := L.NewTable()
	L.SetField(ctxTbl, "name", lua.LString(mw.Ref.Name))
	L.SetField(ctxTbl, "scope", lua.LString(mw.Ref.Scope))
	L.SetField(ctxTbl, "phase", lua.LString(mw.Ref.Phase))

	interceptFn := L.GetGlobal("intercept")
	if fn, ok := interceptFn.(*lua.LFunction); ok {
		var lastErr error
		var lastResp *domain.Response
		luaNext := L.NewFunction(func(L *lua.LState) int {
			if arg, ok := L.Get(1).(*lua.LTable); ok {
				syncReqFromLua(arg, state.Request)
			} else {
				syncReqFromLua(reqTbl, state.Request)
			}
			resp, err := nextFn()
			if err != nil {
				lastErr = err
				L.RaiseError("%s", err.Error())
				return 0
			}
			lastResp = resp
			state.Response = resp
			L.Push(buildResTable(L, resp))
			return 1
		})

		err := L.CallByParam(lua.P{
			Fn:      fn,
			NRet:    1,
			Protect: true,
		}, reqTbl, luaNext)
		if state.Aborted {
			return nil, fmt.Errorf("%w: %s", domain.ErrRequestAborted, state.AbortReason)
		}
		if err != nil {
			if lastErr != nil {
				return nil, lastErr
			}
			return nil, e.wrapErr(source, err)
		}
		ret := L.Get(-1)
		L.Pop(1)
		syncReqFromLua(reqTbl, state.Request)
		if retTbl, ok := ret.(*lua.LTable); ok {
			converted := luaTableToResponse(retTbl, lastResp)
			state.Response = converted
			return converted, nil
		}
		if lastResp != nil {
			return lastResp, nil
		}
		return nextFn()
	}

	// Hook style: on_request / on_response
	if fn, ok := L.GetGlobal("on_request").(*lua.LFunction); ok {
		if err := L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, reqTbl, ctxTbl); err != nil {
			if state.Aborted {
				return nil, fmt.Errorf("%w: %s", domain.ErrRequestAborted, state.AbortReason)
			}
			return nil, e.wrapErr(source+".on_request", err)
		}
		syncReqFromLua(reqTbl, state.Request)
	}

	resp, err := nextFn()
	if err != nil {
		return nil, err
	}
	state.Response = resp

	if fn, ok := L.GetGlobal("on_response").(*lua.LFunction); ok {
		resTbl := buildResTable(L, resp)
		if err := L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, reqTbl, resTbl, ctxTbl); err != nil {
			return nil, e.wrapErr(source+".on_response", err)
		}
		resp = luaTableToResponse(resTbl, resp)
		state.Response = resp
	}
	return resp, nil
}
