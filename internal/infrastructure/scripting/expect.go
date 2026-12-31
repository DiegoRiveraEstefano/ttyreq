package scripting

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"

	lua "github.com/yuin/gopher-lua"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func registerTestDSL(L *lua.LState, results *[]domain.TestResult) {
	L.SetGlobal("test", L.NewFunction(func(L *lua.LState) int {
		name := L.CheckString(1)
		fn := L.CheckFunction(2)

		err := L.CallByParam(lua.P{
			Fn:      fn,
			NRet:    0,
			Protect: true,
		})
		if err != nil {
			*results = append(*results, domain.TestResult{
				Name:    name,
				Passed:  false,
				Message: cleanLuaErr(err),
				Source:  "script",
			})
			return 0
		}
		*results = append(*results, domain.TestResult{
			Name:   name,
			Passed: true,
			Source: "script",
		})
		return 0
	}))

	L.SetGlobal("assert_eq", L.NewFunction(func(L *lua.LState) int {
		actual := luaToGo(L.Get(1))
		expected := luaToGo(L.Get(2))
		msg := L.OptString(3, fmt.Sprintf("expected %v, got %v", expected, actual))
		if !valuesEqual(actual, expected) {
			L.RaiseError("%s", msg)
		}
		return 0
	}))

	L.SetGlobal("assert_true", L.NewFunction(func(L *lua.LState) int {
		cond := lua.LVAsBool(L.Get(1))
		msg := L.OptString(2, "expected truthy value")
		if !cond {
			L.RaiseError("%s", msg)
		}
		return 0
	}))

	L.SetGlobal("expect", L.NewFunction(func(L *lua.LState) int {
		actualLV := L.Get(1)
		actual := luaToGo(actualLV)
		obj := L.NewTable()

		L.SetField(obj, "to_equal", L.NewFunction(func(L *lua.LState) int {
			expected := luaToGo(L.Get(2))
			if !valuesEqual(actual, expected) {
				L.RaiseError("expected %v, got %v", expected, actual)
			}
			return 0
		}))
		L.SetField(obj, "to_not_equal", L.NewFunction(func(L *lua.LState) int {
			expected := luaToGo(L.Get(2))
			if valuesEqual(actual, expected) {
				L.RaiseError("expected value not equal to %v", expected)
			}
			return 0
		}))
		L.SetField(obj, "to_contain", L.NewFunction(func(L *lua.LState) int {
			needle := luaToGo(L.Get(2))
			if !valueContains(actual, needle) {
				L.RaiseError("expected %v to contain %v", actual, needle)
			}
			return 0
		}))
		L.SetField(obj, "to_be_truthy", L.NewFunction(func(L *lua.LState) int {
			if !lua.LVAsBool(actualLV) {
				L.RaiseError("expected %v to be truthy", actual)
			}
			return 0
		}))
		L.SetField(obj, "to_be_falsy", L.NewFunction(func(L *lua.LState) int {
			if lua.LVAsBool(actualLV) {
				L.RaiseError("expected %v to be falsy", actual)
			}
			return 0
		}))
		L.SetField(obj, "to_be_gt", L.NewFunction(cmpMatcher(actual, ">")))
		L.SetField(obj, "to_be_gte", L.NewFunction(cmpMatcher(actual, ">=")))
		L.SetField(obj, "to_be_lt", L.NewFunction(cmpMatcher(actual, "<")))
		L.SetField(obj, "to_be_lte", L.NewFunction(cmpMatcher(actual, "<=")))
		L.SetField(obj, "to_have_length", L.NewFunction(func(L *lua.LState) int {
			want := int(L.CheckNumber(2))
			got := valueLength(actual)
			if got != want {
				L.RaiseError("expected length %d, got %d", want, got)
			}
			return 0
		}))
		L.SetField(obj, "to_match", L.NewFunction(func(L *lua.LState) int {
			pattern := L.CheckString(2)
			re, err := regexp.Compile(pattern)
			if err != nil {
				L.RaiseError("invalid regex %q: %v", pattern, err)
			}
			s := fmt.Sprint(actual)
			if !re.MatchString(s) {
				L.RaiseError("expected %q to match /%s/", s, pattern)
			}
			return 0
		}))

		L.Push(obj)
		return 1
	}))
}

func cmpMatcher(actual any, op string) lua.LGFunction {
	return func(L *lua.LState) int {
		af, aok := toNumber(actual)
		bf := float64(L.CheckNumber(2))
		if !aok {
			L.RaiseError("expected number for %s comparison, got %T", op, actual)
		}
		var ok bool
		switch op {
		case ">":
			ok = af > bf
		case ">=":
			ok = af >= bf
		case "<":
			ok = af < bf
		case "<=":
			ok = af <= bf
		}
		if !ok {
			L.RaiseError("expected %v %s %v", af, op, bf)
		}
		return 0
	}
}

func valuesEqual(a, b any) bool {
	if af, aok := toNumber(a); aok {
		if bf, bok := toNumber(b); bok {
			return math.Abs(af-bf) < 1e-9
		}
	}
	return reflect.DeepEqual(a, b)
}

func valueContains(haystack, needle any) bool {
	switch h := haystack.(type) {
	case string:
		return strings.Contains(h, fmt.Sprint(needle))
	case []any:
		for _, item := range h {
			if valuesEqual(item, needle) {
				return true
			}
		}
	case map[string]any:
		_, ok := h[fmt.Sprint(needle)]
		return ok
	}
	return false
}

func valueLength(val any) int {
	switch v := val.(type) {
	case string:
		return len(v)
	case []any:
		return len(v)
	case map[string]any:
		return len(v)
	default:
		return -1
	}
}

func toNumber(val any) (float64, bool) {
	switch n := val.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func cleanLuaErr(err error) string {
	msg := err.Error()
	// Trim GopherLua stack traceback lines after the primary error message for readability.
	if idx := strings.Index(msg, "\nstack traceback:"); idx >= 0 {
		msg = msg[:idx]
	}
	return strings.TrimSpace(msg)
}
