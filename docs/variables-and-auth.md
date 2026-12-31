# Variables & Authentication

## Variable Syntax

Reference variables with double braces (whitespace inside braces is trimmed):

```text
{{base_url}}/api/{{ api_version }}/users
```

Interpolation applies to:

- Request URL
- Enabled query parameters (keys and values)
- Enabled headers (keys and values)
- Auth fields (`token`, `username`, `password`, `key`, `value`, `token_url`, `client_id`, `client_secret`, `scope`, `header_prefix`)
- Request body (`content`, `graphql` variables, `form-urlencoded`, `multipart`)
- Right-hand side of declarative assertions

Unresolved variables remain unchanged as `{{name}}` and are listed under **Unresolved vars** in the Response **Logs** tab.

## Precedence Order

Later sources override earlier ones:

1. Organization `vars`
2. Project `vars`
3. Environment `vars`
4. Environment secrets (`<env>.secret.ttyreq`)
5. Request `vars:pre-request`
6. Runtime mutations from `vars.set()` / `env.set()` in Lua scripts

## Dynamic Built-in Variables

| Variable | Output |
| --- | --- |
| `{{$uuid}}` | Random UUID v4. |
| `{{$timestamp}}` | Current Unix timestamp in seconds. |
| `{{$timestampMs}}` | Current Unix timestamp in milliseconds. |
| `{{$isoTimestamp}}` | Current UTC time in RFC3339 format. |
| `{{$randomInt}}` | Random integer in `[0, 999999]`. |
| `{{$env.VAR_NAME}}` | Process environment variable `VAR_NAME`. |

## Secret Variables

- Secret key names are stored in `vars:secret` inside `environments/<env>.ttyreq` and committed to Git.
- Secret values are stored in `environments/<env>.secret.ttyreq` with file permissions `0600` and excluded via `.gitignore`.
- In the Environment Variables modal (`E` -> `v`), press `s` to toggle whether a variable is secret and `t` to mask or reveal secret values.

## Authentication Modes

Set auth per request in the **Auth** tab (`t` cycles type, `e` edits fields) or as project default auth in `project.ttyreq`.

| Mode | Behavior |
| --- | --- |
| `none` | Adds no auth header or parameter. |
| `inherit` | Uses the active project's default auth config. |
| `bearer` | Sets `Authorization: Bearer <token>`. |
| `basic` | Sets HTTP Basic Auth header using `username` and `password`. |
| `apikey` | Adds `<key>: <value>` as a header (`placement: header`) or query param (`placement: query`). |
| `oauth2` | Fetches an access token via `POST` `application/x-www-form-urlencoded`, caches it in memory with a 30-second expiry margin, and sets `Authorization: <header_prefix> <access_token>`. |

### OAuth 2.0 Notes

- Supported `grant_type` values: `client_credentials` (default) and `password`.
- Default `header_prefix` is `Bearer`.
- `token_url` is required. `scope`, `username`, and `password` are optional (`username`/`password` apply when `grant_type: password`).
