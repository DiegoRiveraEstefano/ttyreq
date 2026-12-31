package scripting

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func registerStandardAPI(L *lua.LState, state *domain.ScriptState, source string) {
	// log(...) and console.log(...)
	logFn := L.NewFunction(func(L *lua.LState) int {
		n := L.GetTop()
		parts := make([]string, 0, n)
		for i := 1; i <= n; i++ {
			parts = append(parts, formatLuaValue(L.Get(i)))
		}
		state.AddLog(source, "info", strings.Join(parts, " "))
		return 0
	})
	L.SetGlobal("log", logFn)
	L.SetGlobal("print", logFn)
	consoleTbl := L.NewTable()
	L.SetField(consoleTbl, "log", logFn)
	L.SetGlobal("console", consoleTbl)

	// json.encode / json.decode
	jsonTbl := L.NewTable()
	L.SetField(jsonTbl, "encode", L.NewFunction(func(L *lua.LState) int {
		val := luaToGo(L.Get(1))
		data, err := json.Marshal(val)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(string(data)))
		return 1
	}))
	L.SetField(jsonTbl, "decode", L.NewFunction(func(L *lua.LState) int {
		s := L.CheckString(1)
		var val any
		if err := json.Unmarshal([]byte(s), &val); err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(goToLua(L, val))
		return 1
	}))
	L.SetGlobal("json", jsonTbl)

	// base64.encode / base64.decode
	b64Tbl := L.NewTable()
	L.SetField(b64Tbl, "encode", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(base64.StdEncoding.EncodeToString([]byte(L.CheckString(1)))))
		return 1
	}))
	L.SetField(b64Tbl, "decode", L.NewFunction(func(L *lua.LState) int {
		b, err := base64.StdEncoding.DecodeString(L.CheckString(1))
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(string(b)))
		return 1
	}))
	L.SetGlobal("base64", b64Tbl)

	// crypto.sha256 / crypto.md5 / crypto.hmac_sha256
	cryptoTbl := L.NewTable()
	L.SetField(cryptoTbl, "sha256", L.NewFunction(func(L *lua.LState) int {
		sum := sha256.Sum256([]byte(L.CheckString(1)))
		L.Push(lua.LString(hex.EncodeToString(sum[:])))
		return 1
	}))
	L.SetField(cryptoTbl, "md5", L.NewFunction(func(L *lua.LState) int {
		sum := md5.Sum([]byte(L.CheckString(1)))
		L.Push(lua.LString(hex.EncodeToString(sum[:])))
		return 1
	}))
	L.SetField(cryptoTbl, "hmac_sha256", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		data := L.CheckString(2)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(data))
		L.Push(lua.LString(hex.EncodeToString(mac.Sum(nil))))
		return 1
	}))
	L.SetGlobal("crypto", cryptoTbl)

	// env.get / env.set / env.all
	if state.Env == nil {
		state.Env = make(map[string]string)
	}
	if state.Vars == nil {
		state.Vars = make(map[string]string)
	}
	if state.UpdatedEnvVars == nil {
		state.UpdatedEnvVars = make(map[string]string)
	}
	envTbl := L.NewTable()
	L.SetField(envTbl, "get", L.NewFunction(func(L *lua.LState) int {
		k := L.CheckString(1)
		if v, ok := state.Env[k]; ok {
			L.Push(lua.LString(v))
			return 1
		}
		L.Push(lua.LNil)
		return 1
	}))
	L.SetField(envTbl, "set", L.NewFunction(func(L *lua.LState) int {
		k := L.CheckString(1)
		v := formatLuaValue(L.Get(2))
		state.Env[k] = v
		state.Vars[k] = v
		state.UpdatedEnvVars[k] = v
		return 0
	}))
	L.SetField(envTbl, "all", L.NewFunction(func(L *lua.LState) int {
		tbl := L.NewTable()
		for k, v := range state.Env {
			L.SetField(tbl, k, lua.LString(v))
		}
		L.Push(tbl)
		return 1
	}))
	L.SetGlobal("env", envTbl)

	// vars.get / vars.set
	varsTbl := L.NewTable()
	L.SetField(varsTbl, "get", L.NewFunction(func(L *lua.LState) int {
		k := L.CheckString(1)
		if v, ok := state.Vars[k]; ok {
			L.Push(lua.LString(v))
			return 1
		}
		L.Push(lua.LNil)
		return 1
	}))
	L.SetField(varsTbl, "set", L.NewFunction(func(L *lua.LState) int {
		k := L.CheckString(1)
		v := formatLuaValue(L.Get(2))
		state.Vars[k] = v
		return 0
	}))
	L.SetGlobal("vars", varsTbl)
}

func buildReqTable(L *lua.LState, state *domain.ScriptState) *lua.LTable {
	req := state.Request
	tbl := L.NewTable()
	if req == nil {
		return tbl
	}
	L.SetField(tbl, "method", lua.LString(req.Method))
	L.SetField(tbl, "url", lua.LString(req.URL))
	L.SetField(tbl, "body", lua.LString(req.Body))

	headersTbl := L.NewTable()
	for k, v := range req.Headers {
		L.SetField(headersTbl, k, lua.LString(v))
	}
	L.SetField(tbl, "headers", headersTbl)

	queryTbl := L.NewTable()
	for k, v := range req.Query {
		L.SetField(queryTbl, k, lua.LString(v))
	}
	L.SetField(tbl, "query", queryTbl)

	L.SetField(tbl, "set_header", L.NewFunction(func(L *lua.LState) int {
		k := L.CheckString(1)
		v := L.CheckString(2)
		L.SetField(headersTbl, k, lua.LString(v))
		return 0
	}))
	L.SetField(tbl, "get_header", L.NewFunction(func(L *lua.LState) int {
		target := L.CheckString(1)
		var found lua.LValue = lua.LNil
		headersTbl.ForEach(func(k, v lua.LValue) {
			if strings.EqualFold(k.String(), target) {
				found = v
			}
		})
		L.Push(found)
		return 1
	}))
	L.SetField(tbl, "set_query", L.NewFunction(func(L *lua.LState) int {
		k := L.CheckString(1)
		v := L.CheckString(2)
		L.SetField(queryTbl, k, lua.LString(v))
		return 0
	}))
	L.SetField(tbl, "abort", L.NewFunction(func(L *lua.LState) int {
		reason := L.OptString(1, "aborted by script")
		state.Aborted = true
		state.AbortReason = reason
		L.RaiseError("%s", reason)
		return 0
	}))
	return tbl
}

func syncReqFromLua(tbl *lua.LTable, req *domain.ResolvedRequest) {
	if tbl == nil || req == nil {
		return
	}
	if v := tbl.RawGetString("method"); v.Type() == lua.LTString {
		req.Method = domain.HTTPMethod(strings.ToUpper(v.String()))
	}
	if v := tbl.RawGetString("url"); v.Type() == lua.LTString {
		req.URL = v.String()
	}
	if v := tbl.RawGetString("body"); v.Type() == lua.LTString {
		req.Body = v.String()
	}
	if ht, ok := tbl.RawGetString("headers").(*lua.LTable); ok {
		headers := make(map[string]string)
		ht.ForEach(func(k, v lua.LValue) {
			if v.Type() != lua.LTNil && k.String() != "" {
				headers[k.String()] = formatLuaValue(v)
			}
		})
		req.Headers = headers
	}
	if qt, ok := tbl.RawGetString("query").(*lua.LTable); ok {
		query := make(map[string]string)
		qt.ForEach(func(k, v lua.LValue) {
			if v.Type() != lua.LTNil && k.String() != "" {
				query[k.String()] = formatLuaValue(v)
			}
		})
		req.Query = query
	}
}

func buildResTable(L *lua.LState, res *domain.Response) *lua.LTable {
	tbl := L.NewTable()
	if res == nil {
		return tbl
	}
	L.SetField(tbl, "status", lua.LNumber(res.StatusCode))
	L.SetField(tbl, "status_text", lua.LString(res.Status))
	L.SetField(tbl, "time", lua.LNumber(res.Duration.Milliseconds()))
	L.SetField(tbl, "size", lua.LNumber(res.SizeBytes))
	L.SetField(tbl, "body", lua.LString(string(res.Body)))

	headersTbl := L.NewTable()
	for k, vals := range res.Headers {
		L.SetField(headersTbl, k, lua.LString(strings.Join(vals, ", ")))
	}
	L.SetField(tbl, "headers", headersTbl)

	var decoded any
	if len(res.Body) > 0 && json.Unmarshal(res.Body, &decoded) == nil {
		L.SetField(tbl, "json", goToLua(L, decoded))
	} else {
		L.SetField(tbl, "json", lua.LNil)
	}

	L.SetField(tbl, "get_header", L.NewFunction(func(L *lua.LState) int {
		target := L.CheckString(1)
		var found lua.LValue = lua.LNil
		headersTbl.ForEach(func(k, v lua.LValue) {
			if strings.EqualFold(k.String(), target) {
				found = v
			}
		})
		L.Push(found)
		return 1
	}))
	return tbl
}

func luaTableToResponse(tbl *lua.LTable, fallback *domain.Response) *domain.Response {
	res := &domain.Response{
		Headers:   make(map[string][]string),
		Timestamp: time.Now(),
	}
	if fallback != nil {
		res.StatusCode = fallback.StatusCode
		res.Status = fallback.Status
		res.Proto = fallback.Proto
		res.Duration = fallback.Duration
		res.ContentType = fallback.ContentType
	}
	if v := tbl.RawGetString("status"); v.Type() == lua.LTNumber {
		code := int(lua.LVAsNumber(v))
		res.StatusCode = code
		res.Status = fmt.Sprintf("%d %s", code, http.StatusText(code))
	}
	if v := tbl.RawGetString("status_text"); v.Type() == lua.LTString {
		res.Status = v.String()
	}
	if v := tbl.RawGetString("body"); v.Type() == lua.LTString {
		res.Body = []byte(v.String())
		res.SizeBytes = int64(len(res.Body))
	} else if fallback != nil {
		res.Body = append([]byte(nil), fallback.Body...)
		res.SizeBytes = int64(len(res.Body))
	}
	if ht, ok := tbl.RawGetString("headers").(*lua.LTable); ok {
		ht.ForEach(func(k, v lua.LValue) {
			if v.Type() != lua.LTNil {
				hk := http.CanonicalHeaderKey(k.String())
				res.Headers[hk] = []string{formatLuaValue(v)}
				if strings.EqualFold(hk, "Content-Type") {
					res.ContentType = formatLuaValue(v)
				}
			}
		})
	} else if fallback != nil {
		for k, vals := range fallback.Headers {
			res.Headers[k] = append([]string(nil), vals...)
		}
	}
	return res
}

func goToLua(L *lua.LState, val any) lua.LValue {
	switch v := val.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(v)
	case float64:
		return lua.LNumber(v)
	case int:
		return lua.LNumber(v)
	case int64:
		return lua.LNumber(v)
	case string:
		return lua.LString(v)
	case []any:
		tbl := L.NewTable()
		for i, item := range v {
			tbl.RawSetInt(i+1, goToLua(L, item))
		}
		return tbl
	case map[string]any:
		tbl := L.NewTable()
		for k, item := range v {
			L.SetField(tbl, k, goToLua(L, item))
		}
		return tbl
	default:
		return lua.LString(fmt.Sprint(v))
	}
}

func luaToGo(val lua.LValue) any {
	switch v := val.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(v)
	case lua.LNumber:
		return float64(v)
	case lua.LString:
		return string(v)
	case *lua.LTable:
		isArr := true
		maxIdx := 0
		count := 0
		v.ForEach(func(k, _ lua.LValue) {
			count++
			if n, ok := k.(lua.LNumber); ok {
				iv := int(n)
				if float64(iv) == float64(n) && iv >= 1 {
					if iv > maxIdx {
						maxIdx = iv
					}
					return
				}
			}
			isArr = false
		})
		if isArr && count > 0 && maxIdx == count {
			arr := make([]any, count)
			for i := 1; i <= count; i++ {
				arr[i-1] = luaToGo(v.RawGetInt(i))
			}
			return arr
		}
		obj := make(map[string]any, count)
		v.ForEach(func(k, item lua.LValue) {
			obj[k.String()] = luaToGo(item)
		})
		return obj
	default:
		return val.String()
	}
}

func formatLuaValue(v lua.LValue) string {
	switch t := v.(type) {
	case *lua.LNilType:
		return "nil"
	case lua.LString:
		return string(t)
	case *lua.LTable:
		if b, err := json.Marshal(luaToGo(t)); err == nil {
			return string(b)
		}
		return t.String()
	default:
		return t.String()
	}
}
