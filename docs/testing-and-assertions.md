# Testing & Assertions

Every request supports two testing mechanisms: declarative `assert` expressions and Lua `tests` scripts.

## Declarative Assertions (`assert`)

Add one expression per line in the `assert` block (or in the TUI **Asserts** tab). Prefix a line with `~` to disable it.

```text
assert {
  res.status == 200
  res.time < 500
  res.headers["Content-Type"] contains "application/json"
  res.body == {"ok": true, "role": "admin"}
  res.body.items[0].name == "{{expected_name}}"
  len(res.body.items) >= 2
  res.body.error !exists
  ~res.size < 4096
}
```

### Supported Targets

| Target | Value |
| --- | --- |
| `res.status` | HTTP status code (number). |
| `res.time` | Response duration in milliseconds (number). |
| `res.size` | Response body length in bytes (number). |
| `res.raw` | Raw response body as string. |
| `res.headers["Name"]` / `res.headers.Name` | Case-insensitive header lookup (multi-values joined with `", "`). |
| `res.body` | Parsed JSON root, or raw string if body is not valid JSON. |
| `res.body.a.b[0]` / `res.body["key"]` | Nested JSON object/array traversal. |
| `len(<target>)` | Length of a string, JSON array, or JSON object. |

### Binary Operators

| Operator | Behavior |
| --- | --- |
| `==` / `!=` | Deep structural equality for JSON objects/arrays; normalized float comparison for numbers. |
| `>` / `>=` / `<` / `<=` | Numeric comparison. |
| `contains` / `!contains` | Substring check on strings, element equality check on arrays, key check on objects. |
| `matches` | Go regular expression match against target string. |

Right-hand values are parsed as JSON literals (or single-quoted/bare strings) and support `{{var}}` interpolation.

### Unary Operators

| Operator | Passes when |
| --- | --- |
| `exists` / `!exists` | Target is present / absent. |
| `is_null` | Target exists and is JSON `null`. |
| `is_string` | Target exists and is a string. |
| `is_number` | Target exists and is a number. |
| `is_bool` | Target exists and is a boolean. |
| `is_array` | Target exists and is a JSON array. |
| `is_object` | Target exists and is a JSON object. |

## Lua Tests (`tests`)

Use the `tests` block (or **Scripts -> 3:Tests (Lua)** tab) for custom assertions and logic. Each `test(name, fn)` runs independently so failures do not stop remaining tests.

```lua
test("returns valid user list", function()
  expect(res.status):to_equal(200)
  expect(res.get_header("Content-Type")):to_contain("application/json")
  expect(res.json.items):to_have_length(3)
  expect(res.json.items[1].email):to_match("@example%.com$")
  assert_eq(res.json.ok, true)
  assert_true(res.time < 1000, "response took too long")
end)
```

### `expect(actual)` Matchers

| Matcher | Check |
| --- | --- |
| `:to_equal(expected)` | Deep equality (tables, arrays, strings, booleans, numbers). |
| `:to_not_equal(expected)` | Inequality. |
| `:to_contain(needle)` | Substring, array element, or table key presence. |
| `:to_be_truthy()` / `:to_be_falsy()` | Lua truthiness. |
| `:to_be_gt(n)` / `:to_be_gte(n)` | Numeric greater-than / greater-or-equal. |
| `:to_be_lt(n)` / `:to_be_lte(n)` | Numeric less-than / less-or-equal. |
| `:to_have_length(n)` | Length of string, array, or object equals `n`. |
| `:to_match(pattern)` | Go regular expression match. |

### Shorthands

- `assert_eq(actual, expected, [message])`
- `assert_true(condition, [message])`

Note: Lua arrays are 1-indexed (`res.json.items[1]`), while declarative `assert` JSON paths are 0-indexed (`res.body.items[0]`).
