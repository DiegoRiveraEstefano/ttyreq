# `.ttyreq` File Format Specification

## Overview

`ttyreq` stores workspaces, organizations, projects, environments, secrets, and requests as UTF-8 plain-text `.ttyreq` files.

- Input accepts LF (`\n`) and CRLF (`\r\n`).
- Output uses LF (`\n`), 2-space indentation, a fixed canonical block order, and a single trailing newline.
- Raw multiline blocks store JSON, XML, GraphQL, plain text, and Lua verbatim with no escaping.

## Lexical & Block Grammar

```text
<block-name> {
  <body line>
  <body line>
}
```

- **Opening line**: Must start at column 0 (no leading spaces or tabs) and end with `{` (optional trailing spaces/tabs). `<block-name>` must be non-empty and contain no spaces or tabs.
- **Outside blocks**: Blank lines and lines whose trimmed text starts with `#` are ignored.
- **Closing line**: A block ends **only** on a line that starts at column 0 with `}` (optional trailing whitespace). Indented `}` lines inside JSON or Lua never close the block.
- **Indentation**: On read, the parser strips at most one leading `"  "` or `"\t"` from each line inside a block. On write, the serializer prefixes non-empty lines with `"  "` and leaves empty lines blank.
- **Parse errors** (`ErrInvalidFormat`): indented block header, invalid/empty block name, line outside a block that is not a comment or header, unclosed block, or unknown block name for that file type.

## Block Kinds

| Kind | Parsing Behavior | Blocks |
| --- | --- | --- |
| **Plain key-value** | Splits on first `:` (preserves `:` in values). Trims key and value. Ignores blank lines and `#` comments. Keys are mapped via last-write-wins; `~`-prefixed lines are ignored when mapping and omitted on write. | `meta`, `http`, `auth`, `auth:*`, `workspace`, `logging` |
| **Toggleable key-value** | Splits on first `:` (preserves `:` in values). Preserves order. Prefix with `~` to disable (`Enabled: false`). Ignores blank lines and `#` comments. Lines without `:` parse with empty value. | `params:query`, `headers`, `body:form-urlencoded`, `body:multipart`, `vars`, `vars:pre-request`, `middlewares`, `.secret.ttyreq` `vars:secret` |
| **List** | One trimmed item per line. Ignores blank lines and `#` comments. `assert` also accepts leading `~` to disable an assertion. | `assert`, `<env>.ttyreq` `vars:secret` |
| **Raw multiline** | Preserves text verbatim including `#`, `--`, nested `{}`, and internal blank lines. Trailing empty lines immediately before `}` are trimmed. | `body:json`, `body:xml`, `body:text`, `body:graphql`, `body:graphql:vars`, `script:pre-request`, `script:post-response`, `tests` |

## Request Files (`requests/[<folder>/]<slug>.ttyreq`)

### Canonical Block Order

The parser accepts blocks in any order; the serializer writes non-empty blocks in this exact order (21 valid block names total):

| # | Block | Kind | Required | Summary |
| --- | --- | --- | --- | --- |
| 1 | `meta` | Plain KV | No | Request metadata |
| 2 | `http` | Plain KV | Yes (emitted always) | Method, URL, body type, auth type |
| 3 | `params:query` | Toggleable KV | No | URL query parameters |
| 4 | `headers` | Toggleable KV | No | HTTP request headers |
| 5 | `auth` | Plain KV | No | Emitted only when `type: inherit` |
| 6 | `auth:bearer` | Plain KV | No | Bearer token auth |
| 7 | `auth:basic` | Plain KV | No | HTTP Basic auth |
| 8 | `auth:apikey` | Plain KV | No | API key auth (header or query) |
| 9 | `auth:oauth2` | Plain KV | No | OAuth 2.0 token auth |
| 10 | `body:json` | Raw | No | JSON payload |
| 11 | `body:xml` | Raw | No | XML payload |
| 12 | `body:text` | Raw | No | Plain-text payload |
| 13 | `body:graphql` | Raw | No | GraphQL query |
| 14 | `body:graphql:vars` | Raw | No | GraphQL JSON variables (paired with `body:graphql`) |
| 15 | `body:form-urlencoded` | Toggleable KV | No | Form URL-encoded fields |
| 16 | `body:multipart` | Toggleable KV | No | Multipart fields and `@file:` uploads |
| 17 | `vars:pre-request` | Toggleable KV | No | Request-scoped variables |
| 18 | `assert` | List | No | Declarative response assertions |
| 19 | `script:pre-request` | Raw | No | Lua script run before HTTP transport |
| 20 | `script:post-response` | Raw | No | Lua script run after HTTP transport |
| 21 | `tests` | Raw | No | Lua test suite (`test()` / `expect()`) |

### `meta` Fields

| Field | Default | Notes |
| --- | --- | --- |
| `name` | request slug | Display name in TUI sidebar (omitted if empty on write). |
| `description` | `""` | Optional single-line description. |
| `seq` | `0` | Integer sort order within a folder (emitted only if `> 0`). |
| `tags` | `[]` | Comma-separated tags (whitespace trimmed). |

### `http` Fields

| Field | Default | Notes |
| --- | --- | --- |
| `method` | `GET` | Uppercased on parse (`GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`). |
| `url` | `""` | Target URL (supports `{{var}}` interpolation). |
| `body` | `none` | Emitted only when not `none`. A `body:*` block also sets the body type on parse. |
| `auth` | `none` | Emitted only when not `none`. An `auth:*` block also sets the auth type on parse. |

### `auth` and `auth:*` Fields

| Block | Fields & Defaults |
| --- | --- |
| `auth` | `type` (`none`, `inherit`, `bearer`, `basic`, `apikey`, `oauth2`; serializer emits this block only for `inherit`). |
| `auth:bearer` | `token`. |
| `auth:basic` | `username`, `password`. |
| `auth:apikey` | `key`, `value`, `placement` (`header` default, or `query`). |
| `auth:oauth2` | `grant_type` (`client_credentials` default, or `password`), `token_url`, `client_id`, `client_secret`, `scope` (optional), `username` (optional), `password` (optional), `header_prefix` (`Bearer` default). |

### `body:*` Blocks

| Block | Kind | Default `Content-Type` (if unset) | Notes |
| --- | --- | --- | --- |
| `body:json` | Raw | `application/json` | Preserves nested braces when indented. |
| `body:xml` | Raw | `application/xml` | Raw XML text. |
| `body:text` | Raw | `text/plain; charset=utf-8` | Preserves internal blank lines. |
| `body:graphql` | Raw | `application/json` | Serialized as `{"query": ..., "variables": ...}`. |
| `body:graphql:vars` | Raw | — | Optional JSON variables object paired with `body:graphql`. |
| `body:form-urlencoded` | Toggleable KV | `application/x-www-form-urlencoded` | Supports `~` to disable fields. |
| `body:multipart` | Toggleable KV | `multipart/form-data; boundary=...` | Prefix a value with `@file:/path/to/file` to upload file bytes. |

### `vars:pre-request`, `assert`, Scripts, and `tests`

- `vars:pre-request`: request-scoped variables; override org, project, and environment variables (see [Variables & Authentication](variables-and-auth.md)).
- `assert`: one declarative expression per line; `~` disables a check without removing it (see [Testing & Assertions](testing-and-assertions.md)).
- `script:pre-request`, `script:post-response`, `tests`: raw Lua source executed in a sandbox (see [Scripting & Middlewares](scripting-and-middlewares.md)).

### Request Examples

#### Minimal `GET`

```text
meta {
  name: Health Check
}

http {
  method: GET
  url: {{base_url}}/health
}
```

#### Full `POST` JSON

```text
meta {
  name: Create User
  description: Creates a user record
  seq: 1
  tags: users, write
}

http {
  method: POST
  url: {{base_url}}/users
  body: json
  auth: bearer
}

params:query {
  dry_run: false
  ~debug: true
}

headers {
  Content-Type: application/json
  X-Request-ID: {{$uuid}}
}

auth:bearer {
  token: {{api_token}}
}

body:json {
  {
    "name": "Ada",
    "meta": {
      "role": "admin"
    }
  }
}

vars:pre-request {
  expected_role: admin
}

assert {
  res.status == 201
  res.body.meta.role == "{{expected_role}}"
  ~res.time < 500
}

script:pre-request {
  req.set_header("X-Timestamp", tostring(os.time()))
}

script:post-response {
  if res.status == 201 and res.json then
    env.set("last_user_id", tostring(res.json.id))
  end
}

tests {
  test("creates user", function()
    expect(res.status):to_equal(201)
  end)
}
```

#### GraphQL

```text
meta {
  name: Get Viewer
}

http {
  method: POST
  url: {{base_url}}/graphql
  body: graphql
}

body:graphql {
  query Viewer($limit: Int!) {
    viewer {
      id
      items(limit: $limit) {
        name
      }
    }
  }
}

body:graphql:vars {
  {
    "limit": 10
  }
}
```

#### Multipart Upload

```text
meta {
  name: Upload Avatar
}

http {
  method: POST
  url: {{base_url}}/upload
  body: multipart
}

body:multipart {
  label: profile
  file: @file:/tmp/avatar.png
  ~unused: skip
}
```

#### OAuth 2.0 (`client_credentials`)

```text
meta {
  name: List Invoices
}

http {
  method: GET
  url: {{base_url}}/invoices
  auth: oauth2
}

auth:oauth2 {
  grant_type: client_credentials
  token_url: https://auth.example.com/oauth/token
  client_id: {{client_id}}
  client_secret: {{client_secret}}
  scope: invoices:read
  header_prefix: Bearer
}
```

## Workspace & Entity Files

### `ttyreq.ttyreq`

Valid blocks: `workspace` (Plain KV), `logging` (Plain KV).

| Block | Field | Default | Notes |
| --- | --- | --- | --- |
| `workspace` | `name` | root directory basename | Workspace display name. |
| `workspace` | `version` | `1` | Format version string. |
| `workspace` | `active_org` | `""` | Last active org slug (omitted if empty). |
| `workspace` | `active_project` | `""` | Last active project slug (omitted if empty). |
| `workspace` | `active_env` | `""` | Last active environment slug (omitted if empty). |
| `logging` | `enabled` | `false` | `true` enables automatic response logging. |
| `logging` | `dir` | `logs/responses` | Relative to workspace root (or absolute path). |
| `logging` | `max_body_bytes` | `1048576` | Truncation limit per saved response body (1 MiB). |

```text
workspace {
  name: my-workspace
  version: 1
  active_org: default
  active_project: starter
  active_env: dev
}

logging {
  enabled: false
  dir: logs/responses
  max_body_bytes: 1048576
}
```

### `orgs/<org-slug>/org.ttyreq`

Valid blocks: `meta` (Plain KV: `name`, `description`), `vars` (Toggleable KV), `middlewares` (Toggleable KV).

Middleware entry syntax:

```text
[~]<name>: <phase> | <script-path>
```

- Leading `~` disables the middleware without removing it.
- `<phase>`: `around` (default if `|` is omitted or empty), `request`, or `response`.
- `<script-path>`: relative to the org directory (e.g. `scripts/request-logger.lua`).

```text
meta {
  name: Acme Corp
  description: Core services
}

vars {
  org_id: acme
}

middlewares {
  request-logger: around | scripts/request-logger.lua
  ~disabled-mw: request | scripts/disabled.lua
}
```

### `orgs/<org-slug>/projects/<project-slug>/project.ttyreq`

Valid blocks: `meta` (Plain KV: `name`, `description`), `vars` (Toggleable KV), `headers` (Toggleable KV — merged into requests when absent), `auth` / `auth:bearer` / `auth:basic` / `auth:apikey` / `auth:oauth2` (inherited when a request uses `auth: inherit`), and `middlewares` (Toggleable KV, paths relative to the project directory).

```text
meta {
  name: Billing API
  description: Payments and invoices
}

vars {
  api_version: v2
}

headers {
  Accept: application/json
}

auth:bearer {
  token: {{api_token}}
}

middlewares {
  signer: request | scripts/signer.lua
}
```

### `environments/<env-slug>.ttyreq`

Valid blocks: `meta` (Plain KV: `name`), `vars` (Toggleable KV — non-secret variables only), `vars:secret` (List — key names only).

When an environment has no name, variables, or secret keys, the serializer emits:

```text
vars {
}
```

Example with both plain and secret variables:

```text
meta {
  name: Development
}

vars {
  base_url: http://localhost:8080
}

vars:secret {
  api_token
}
```

### `environments/<env-slug>.secret.ttyreq`

Valid block: `vars:secret` (Toggleable KV — key and secret value pairs).

- Written with mode `0600` only when at least one secret value exists; removed automatically when no secrets remain.
- Should be gitignored (`*.secret.ttyreq`).
- Secret key names remain tracked in `<env-slug>.ttyreq`.

```text
vars:secret {
  api_token: your-secret-value
}
```

## Paths, Ordering & Hand-Editing Notes

- **Slugs**: generated by lowercasing, replacing spaces with `-`, replacing characters outside `[a-z0-9_-]` with `-`, and trimming leading/trailing `-` and `_` (empty input becomes `item`). Slugs and relative paths must not contain `..` traversal segments or absolute paths.
- **Folders**: subdirectories under `requests/` map directly to folder groups in the TUI sidebar (e.g. `requests/users/admin/list.ttyreq` -> ID `users/admin/list`).
- **Sidebar sort order**: requests are ordered by `folder` (ascending), then `seq` (ascending), then `slug` (ascending).
- **Re-serialization on save**: saving from the TUI rewrites blocks in canonical order, omits empty optional blocks, strips `#` comments from key-value and list blocks, and preserves raw block contents verbatim (apart from trimming trailing empty lines before `}`).
- **Common pitfalls**:
  - An unindented `}` at column 0 inside `body:json` or a Lua script closes the block prematurely. Always indent block contents by at least 2 spaces.
  - Putting secret values inside `<env>.ttyreq` instead of `<env>.secret.ttyreq` exposes them in Git; mark them as secret via `vars:secret` (or `s` in the TUI Environments modal).
  - Duplicate keys in plain key-value blocks (`meta`, `http`, `auth*`, `workspace`, `logging`) keep only the last enabled value.
