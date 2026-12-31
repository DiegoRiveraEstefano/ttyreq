# Scripting & Middlewares

`ttyreq` embeds a sandboxed Lua VM (`gopher-lua`) for request lifecycle hooks, test suites, and reusable organization/project middlewares.

## Execution Pipeline

1. Merge variables (`org < project < env < secrets < request pre-vars`).
2. Merge project default headers and resolve `auth: inherit`.
3. Interpolate `{{vars}}`.
4. Run `script:pre-request` (may mutate `req`, `env`, or `vars`), then re-resolve `{{vars}}`.
5. Run enabled **Organization** middlewares in configured order.
6. Run enabled **Project** middlewares in configured order.
7. Execute HTTP request (unless a middleware short-circuits it).
8. Run `script:post-response`.
9. Evaluate declarative `assert` expressions.
10. Run Lua `tests`.
11. Save response snapshot if auto-logging (`L` or `--log`) is enabled.

Any variable written with `env.set(key, value)` is persisted back to the active environment when execution completes in the TUI.

## Sandbox Rules

- Enabled standard libraries: `base`, `table`, `string`, `math`.
- Blocked globals: `io`, `package`, `dofile`, `loadfile`, `load`, `loadstring`.
- Restricted `os`: only `os.time()`, `os.date([fmt])`, and `os.clock()` are available.
- Per-script timeout: 5 seconds (`ErrScriptTimeout`).
- Each middleware executes in its own isolated Lua state.

## Built-in Lua API

### `req`

- Fields: `method`, `url`, `body`, `headers` (table), `query` (table).
- Methods:
  - `req.set_header(key, value)`
  - `req.get_header(key)` (case-insensitive)
  - `req.set_query(key, value)`
  - `req.abort([reason])` (stops execution immediately)

### `res` (post-response, tests, and after `next(req)`)

- Fields: `status` (number), `status_text` (string), `time` (ms), `size` (bytes), `body` (string), `headers` (table), `json` (decoded table or `nil`).
- Methods:
  - `res.get_header(name)` (case-insensitive)

### Variables & Logging

- `env.get(key)`, `env.set(key, value)`, `env.all()`
- `vars.get(key)`, `vars.set(key, value)` (request-scoped only)
- `log(...)`, `print(...)`, `console.log(...)` (recorded in the Response **Logs** tab and CLI output)

### Utilities

- `json.encode(value)` / `json.decode(str)` (returns `nil, err` on failure)
- `base64.encode(str)` / `base64.decode(str)` (returns `nil, err` on failure)
- `crypto.sha256(str)` (hex digest)
- `crypto.md5(str)` (hex digest)
- `crypto.hmac_sha256(key, data)` (hex digest)

## Middlewares & Interceptors

Attach Lua scripts in `org.ttyreq` or `project.ttyreq`, or manage them in the TUI with `M`.

A middleware script supports two styles:

### 1. Interceptor: `intercept(req, next)`

Calls `next(req)` to invoke the next middleware or HTTP transport. Can mutate `req`, retry, transform `res`, or return a mock table without calling `next`.

**Logging and header injection:**

```lua
function intercept(req, next)
  local start = os.clock()
  req.set_header("X-Client", "ttyreq")
  log("-> " .. req.method .. " " .. req.url)

  local res = next(req)
  local elapsed_ms = math.floor((os.clock() - start) * 1000)
  log("<- " .. tostring(res.status) .. " (" .. tostring(elapsed_ms) .. "ms)")
  return res
end
```

**Retry on HTTP 503:**

```lua
function intercept(req, next)
  local res = next(req)
  if res.status == 503 then
    log("retrying after 503")
    res = next(req)
  end
  return res
end
```

**HMAC request signing:**

```lua
function intercept(req, next)
  local secret = env.get("signing_secret")
  if secret then
    req.set_header("X-Signature", crypto.hmac_sha256(secret, req.body))
  end
  return next(req)
end
```

**Short-circuit mock response:**

```lua
function intercept(req, next)
  return {
    status = 200,
    headers = { ["Content-Type"] = "application/json", ["X-Mock"] = "true" },
    body = json.encode({ mocked = true })
  }
end
```

### 2. Hooks: `on_request(req, ctx)` and `on_response(req, res, ctx)`

`ctx` contains `ctx.name`, `ctx.scope` (`"org"` or `"project"`), and `ctx.phase`.

```lua
function on_request(req, ctx)
  req.set_header("X-Middleware", ctx.scope .. "/" .. ctx.name)
end

function on_response(req, res, ctx)
  log(ctx.name .. " observed status " .. tostring(res.status))
end
```
