package assertions

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

// Evaluator implements domain.AssertionEvaluator for declarative response assertions.
type Evaluator struct {
	resolver domain.TemplateResolver
}

// NewEvaluator creates an assertion evaluator using resolver for {{var}} on RHS.
func NewEvaluator(resolver domain.TemplateResolver) *Evaluator {
	return &Evaluator{resolver: resolver}
}

// Evaluate runs all enabled assertions against res.
func (e *Evaluator) Evaluate(assertions []domain.Assertion, res *domain.Response, vars map[string]string) []domain.TestResult {
	var results []domain.TestResult
	if len(assertions) == 0 {
		return results
	}

	var parsedBody any
	bodyIsJSON := false
	if res != nil && len(res.Body) > 0 {
		if err := json.Unmarshal(res.Body, &parsedBody); err == nil {
			bodyIsJSON = true
		}
	}

	for _, a := range assertions {
		if !a.Enabled {
			continue
		}
		expr := strings.TrimSpace(a.Expression)
		if expr == "" {
			continue
		}
		results = append(results, e.evalOne(expr, res, parsedBody, bodyIsJSON, vars))
	}
	return results
}

var unaryOps = map[string]bool{
	"exists":    true,
	"!exists":   true,
	"is_null":   true,
	"is_string": true,
	"is_number": true,
	"is_bool":   true,
	"is_array":  true,
	"is_object": true,
}

var binaryOps = []string{"==", "!=", ">=", "<=", ">", "<", "!contains", "contains", "matches"}

func (e *Evaluator) evalOne(expr string, res *domain.Response, body any, bodyIsJSON bool, vars map[string]string) domain.TestResult {
	tr := domain.TestResult{
		Name:       expr,
		Expression: expr,
		Source:     "assert",
	}
	if res == nil {
		tr.Message = "no response available"
		return tr
	}

	lhsStr, op, rhsStr, err := splitExpression(expr)
	if err != nil {
		tr.Message = err.Error()
		return tr
	}

	actual, exists, err := resolveTarget(lhsStr, res, body, bodyIsJSON)
	if err != nil {
		tr.Message = err.Error()
		return tr
	}
	tr.Actual = formatValue(actual, exists)

	if unaryOps[op] {
		passed, msg := evalUnary(op, actual, exists)
		tr.Passed = passed
		tr.Expected = op
		tr.Message = msg
		return tr
	}

	if e.resolver != nil && strings.Contains(rhsStr, "{{") {
		rhsStr, _ = e.resolver.Resolve(rhsStr, vars)
	}
	expected, err := parseLiteral(rhsStr)
	if err != nil {
		tr.Message = fmt.Sprintf("invalid literal %q: %v", rhsStr, err)
		return tr
	}
	tr.Expected = formatValue(expected, true)

	if !exists && op != "==" && op != "!=" {
		tr.Message = fmt.Sprintf("target %s does not exist", lhsStr)
		return tr
	}

	passed, msg := evalBinary(op, actual, exists, expected)
	tr.Passed = passed
	tr.Message = msg
	return tr
}

func splitExpression(expr string) (lhs, op, rhs string, err error) {
	// Scan outside quotes, braces, brackets, and parens.
	depthBrace, depthBracket, depthParen := 0, 0, 0
	var quote rune
	escaped := false

	for i := 0; i < len(expr); i++ {
		ch := rune(expr[i])
		if escaped {
			escaped = false
			continue
		}
		if quote != 0 {
			if ch == '\\' {
				escaped = true
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '{':
			depthBrace++
		case '}':
			if depthBrace > 0 {
				depthBrace--
			}
		case '[':
			depthBracket++
		case ']':
			if depthBracket > 0 {
				depthBracket--
			}
		case '(':
			depthParen++
		case ')':
			if depthParen > 0 {
				depthParen--
			}
		}
		if depthBrace != 0 || depthBracket != 0 || depthParen != 0 {
			continue
		}

		if ch == ' ' || ch == '\t' {
			rest := strings.TrimLeft(expr[i:], " \t")
			left := strings.TrimSpace(expr[:i])
			if left == "" || rest == "" {
				continue
			}

			// Check binary operators.
			for _, candidate := range binaryOps {
				if strings.HasPrefix(rest, candidate) {
					after := rest[len(candidate):]
					if after == "" || after[0] == ' ' || after[0] == '\t' {
						right := strings.TrimSpace(after)
						if right == "" {
							return "", "", "", fmt.Errorf("missing right-hand value for operator %q", candidate)
						}
						return left, candidate, right, nil
					}
				}
			}

			// Check unary operators (must end expression).
			if unaryOps[rest] {
				return left, rest, "", nil
			}
		}
	}

	return "", "", "", fmt.Errorf("could not parse assertion expression %q", expr)
}

func resolveTarget(target string, res *domain.Response, body any, bodyIsJSON bool) (any, bool, error) {
	target = strings.TrimSpace(target)
	if strings.HasPrefix(target, "len(") && strings.HasSuffix(target, ")") {
		inner := strings.TrimSpace(target[4 : len(target)-1])
		val, ok, err := resolveTarget(inner, res, body, bodyIsJSON)
		if err != nil {
			return nil, false, err
		}
		if !ok {
			return 0, false, nil
		}
		switch v := val.(type) {
		case string:
			return float64(len(v)), true, nil
		case []any:
			return float64(len(v)), true, nil
		case map[string]any:
			return float64(len(v)), true, nil
		default:
			return nil, false, fmt.Errorf("len() unsupported on %T", val)
		}
	}

	switch target {
	case "res.status":
		return float64(res.StatusCode), true, nil
	case "res.time":
		return float64(res.Duration.Milliseconds()), true, nil
	case "res.size":
		return float64(res.SizeBytes), true, nil
	case "res.raw":
		return string(res.Body), true, nil
	case "res.body":
		if bodyIsJSON {
			return body, true, nil
		}
		return string(res.Body), len(res.Body) > 0, nil
	}

	if strings.HasPrefix(target, "res.headers") {
		rest := strings.TrimPrefix(target, "res.headers")
		headerName := ""
		if strings.HasPrefix(rest, "[") && strings.HasSuffix(rest, "]") {
			headerName = strings.Trim(rest[1:len(rest)-1], `"' `)
		} else if strings.HasPrefix(rest, ".") {
			headerName = strings.TrimSpace(rest[1:])
		} else {
			return nil, false, fmt.Errorf("invalid header target %q", target)
		}
		canonical := http.CanonicalHeaderKey(headerName)
		for k, vals := range res.Headers {
			if strings.EqualFold(k, canonical) || strings.EqualFold(k, headerName) {
				return strings.Join(vals, ", "), true, nil
			}
		}
		return nil, false, nil
	}

	if strings.HasPrefix(target, "res.body.") || strings.HasPrefix(target, "res.body[") {
		if !bodyIsJSON {
			return nil, false, nil
		}
		path := strings.TrimPrefix(target, "res.body")
		val, ok, err := walkJSONPath(body, path)
		return val, ok, err
	}

	return nil, false, fmt.Errorf("unknown assertion target %q", target)
}

func walkJSONPath(root any, path string) (any, bool, error) {
	curr := root
	i := 0
	for i < len(path) {
		switch path[i] {
		case '.':
			i++
			start := i
			for i < len(path) && path[i] != '.' && path[i] != '[' {
				i++
			}
			key := path[start:i]
			if key == "" {
				return nil, false, fmt.Errorf("empty JSON path segment")
			}
			obj, ok := curr.(map[string]any)
			if !ok {
				return nil, false, nil
			}
			next, exists := obj[key]
			if !exists {
				return nil, false, nil
			}
			curr = next
		case '[':
			end := strings.IndexByte(path[i:], ']')
			if end < 0 {
				return nil, false, fmt.Errorf("unclosed bracket in path %q", path)
			}
			raw := strings.TrimSpace(path[i+1 : i+end])
			i += end + 1
			if (strings.HasPrefix(raw, `"`) && strings.HasSuffix(raw, `"`)) ||
				(strings.HasPrefix(raw, `'`) && strings.HasSuffix(raw, `'`)) {
				key := raw[1 : len(raw)-1]
				obj, ok := curr.(map[string]any)
				if !ok {
					return nil, false, nil
				}
				next, exists := obj[key]
				if !exists {
					return nil, false, nil
				}
				curr = next
			} else {
				idx, err := strconv.Atoi(raw)
				if err != nil {
					return nil, false, fmt.Errorf("invalid array index %q", raw)
				}
				arr, ok := curr.([]any)
				if !ok || idx < 0 || idx >= len(arr) {
					return nil, false, nil
				}
				curr = arr[idx]
			}
		default:
			return nil, false, fmt.Errorf("unexpected character %q in JSON path %q", path[i], path)
		}
	}
	return curr, true, nil
}

func parseLiteral(raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "'") && strings.HasSuffix(raw, "'") && len(raw) >= 2 {
		return raw[1 : len(raw)-1], nil
	}
	var val any
	if err := json.Unmarshal([]byte(raw), &val); err == nil {
		return val, nil
	}
	// Fallback: bare unquoted string (for simple cases like `res.headers.X-Env == prod`).
	if !strings.HasPrefix(raw, "{") && !strings.HasPrefix(raw, "[") {
		return raw, nil
	}
	return nil, fmt.Errorf("invalid JSON literal")
}

func evalUnary(op string, actual any, exists bool) (bool, string) {
	switch op {
	case "exists":
		if exists {
			return true, ""
		}
		return false, "expected target to exist"
	case "!exists":
		if !exists {
			return true, ""
		}
		return false, "expected target not to exist"
	case "is_null":
		ok := exists && actual == nil
		return ok, ternary(ok, "", "expected null")
	case "is_string":
		_, ok := actual.(string)
		return exists && ok, ternary(exists && ok, "", "expected string")
	case "is_number":
		_, ok := toFloat(actual)
		return exists && ok, ternary(exists && ok, "", "expected number")
	case "is_bool":
		_, ok := actual.(bool)
		return exists && ok, ternary(exists && ok, "", "expected boolean")
	case "is_array":
		_, ok := actual.([]any)
		return exists && ok, ternary(exists && ok, "", "expected array")
	case "is_object":
		_, ok := actual.(map[string]any)
		return exists && ok, ternary(exists && ok, "", "expected object")
	default:
		return false, "unknown unary operator " + op
	}
}

func evalBinary(op string, actual any, exists bool, expected any) (bool, string) {
	switch op {
	case "==":
		if !exists {
			return false, "target does not exist"
		}
		if deepEqualNormalized(actual, expected) {
			return true, ""
		}
		return false, fmt.Sprintf("expected %s, got %s", formatValue(expected, true), formatValue(actual, true))
	case "!=":
		if !exists {
			return true, ""
		}
		if !deepEqualNormalized(actual, expected) {
			return true, ""
		}
		return false, fmt.Sprintf("expected value not equal to %s", formatValue(expected, true))
	case ">", ">=", "<", "<=":
		af, aok := toFloat(actual)
		ef, eok := toFloat(expected)
		if !aok || !eok {
			return false, fmt.Sprintf("cannot compare %T %s %T", actual, op, expected)
		}
		var ok bool
		switch op {
		case ">":
			ok = af > ef
		case ">=":
			ok = af >= ef
		case "<":
			ok = af < ef
		case "<=":
			ok = af <= ef
		}
		if ok {
			return true, ""
		}
		return false, fmt.Sprintf("expected %v %s %v", af, op, ef)
	case "contains", "!contains":
		found := checkContains(actual, expected)
		if op == "contains" {
			return found, ternary(found, "", fmt.Sprintf("expected %s to contain %s", formatValue(actual, true), formatValue(expected, true)))
		}
		return !found, ternary(!found, "", fmt.Sprintf("expected %s not to contain %s", formatValue(actual, true), formatValue(expected, true)))
	case "matches":
		as := fmt.Sprint(actual)
		es := fmt.Sprint(expected)
		re, err := regexp.Compile(es)
		if err != nil {
			return false, fmt.Sprintf("invalid regexp %q: %v", es, err)
		}
		ok := re.MatchString(as)
		return ok, ternary(ok, "", fmt.Sprintf("expected %q to match /%s/", as, es))
	default:
		return false, "unknown operator " + op
	}
}

func checkContains(actual, expected any) bool {
	switch a := actual.(type) {
	case string:
		return strings.Contains(a, fmt.Sprint(expected))
	case []any:
		for _, item := range a {
			if deepEqualNormalized(item, expected) {
				return true
			}
		}
	case map[string]any:
		_, ok := a[fmt.Sprint(expected)]
		return ok
	}
	return false
}

func deepEqualNormalized(a, b any) bool {
	if af, aok := toFloat(a); aok {
		if bf, bok := toFloat(b); bok {
			return math.Abs(af-bf) < 1e-9
		}
	}
	return reflect.DeepEqual(normalizeValue(a), normalizeValue(b))
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case float32:
		return float64(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = normalizeValue(item)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, item := range t {
			out[k] = normalizeValue(item)
		}
		return out
	default:
		return v
	}
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func formatValue(v any, exists bool) string {
	if !exists {
		return "<missing>"
	}
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

func ternary(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
