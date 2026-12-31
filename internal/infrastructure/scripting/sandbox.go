package scripting

import (
	"context"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const defaultScriptTimeout = 5 * time.Second

// newSandboxedState creates a locked-down Lua VM without filesystem, process, or package access.
func newSandboxedState(ctx context.Context, timeout time.Duration) (*lua.LState, context.CancelFunc) {
	if timeout <= 0 {
		timeout = defaultScriptTimeout
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)

	L := lua.NewState(lua.Options{
		SkipOpenLibs: true,
	})
	L.SetContext(execCtx)

	for _, pair := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		L.Push(L.NewFunction(pair.fn))
		L.Push(lua.LString(pair.name))
		L.Call(1, 0)
	}

	// Remove dynamic code loading / file execution primitives.
	for _, unsafe := range []string{"dofile", "loadfile", "load", "loadstring"} {
		L.SetGlobal(unsafe, lua.LNil)
	}

	// Expose safe subset of os: time(), date(), clock() only.
	osTbl := L.NewTable()
	L.SetField(osTbl, "time", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LNumber(time.Now().Unix()))
		return 1
	}))
	L.SetField(osTbl, "clock", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LNumber(float64(time.Now().UnixNano()) / 1e9))
		return 1
	}))
	L.SetField(osTbl, "date", L.NewFunction(func(L *lua.LState) int {
		fmtStr := L.OptString(1, "2006-01-02T15:04:05Z07:00")
		t := time.Now().UTC()
		if fmtStr == "!*t" || fmtStr == "*t" {
			tbl := L.NewTable()
			L.SetField(tbl, "year", lua.LNumber(t.Year()))
			L.SetField(tbl, "month", lua.LNumber(int(t.Month())))
			L.SetField(tbl, "day", lua.LNumber(t.Day()))
			L.SetField(tbl, "hour", lua.LNumber(t.Hour()))
			L.SetField(tbl, "min", lua.LNumber(t.Minute()))
			L.SetField(tbl, "sec", lua.LNumber(t.Second()))
			L.Push(tbl)
			return 1
		}
		L.Push(lua.LString(t.Format(time.RFC3339)))
		return 1
	}))
	L.SetGlobal("os", osTbl)

	return L, cancel
}
