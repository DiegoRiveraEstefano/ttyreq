# ttyreq

Git-friendly terminal API client written in Go with Bubble Tea v2 and sandboxed Lua scripting.

## Features

- Plain-text `.ttyreq` file format with deterministic serialization for clean Git diffs.
- Hierarchy: `Workspace -> Organization -> Project -> Environment / Requests / Scripts`.
- Variable interpolation (`{{var}}` and built-in `{{$dynamic}}` helpers) with gitignored secret files.
- Authentication: `none`, `inherit`, `bearer`, `basic`, `apikey` (`header` or `query`), and `oauth2` (`client_credentials`, `password`).
- Body types: `none`, `json`, `text`, `xml`, `graphql`, `form-urlencoded`, and `multipart` (`@file:` uploads).
- Declarative response assertions (`res.status == 200`, `res.body == {...}`) and Lua `test()` / `expect()` suites.
- Sandboxed Lua middlewares and interceptors (`intercept(req, next)`, `on_request`, `on_response`) at organization and project scope.
- Instant search (`#tag`, text) and HTTP method filtering.
- Create, edit, clone, rename, move, and delete requests from the TUI.
- Optional automatic or manual response logging to JSON snapshots and `history.jsonl`.
- Headless CLI execution (`--run`) for scripting and CI.

## Quick Start

```bash
go build -o ./bin/ttyreq ./cmd/ttyreq

# Launch TUI (creates a starter workspace if empty)
./bin/ttyreq

# Initialize a workspace in a specific directory
./bin/ttyreq --init --dir ./api-tests

# Open a specific workspace
./bin/ttyreq --dir ./api-tests

# Run a single request headlessly
./bin/ttyreq --dir ./api-tests --run examples/health-get --env dev --log
```

## Documentation

- [Getting Started & CLI](docs/getting-started.md) — build, workspace discovery, Git workflow, and CLI flags.
- [File Format (`.ttyreq`)](docs/file-format.md) — block syntax and schema for requests, orgs, projects, environments, and workspaces.
- [Variables & Authentication](docs/variables-and-auth.md) — precedence, dynamic variables, secrets, and auth modes.
- [Testing & Assertions](docs/testing-and-assertions.md) — declarative `assert` syntax and Lua `test()` / `expect()` matchers.
- [Scripting & Middlewares](docs/scripting-and-middlewares.md) — execution pipeline, sandbox rules, Lua API, and interceptor examples.
- [TUI Guide](docs/tui-guide.md) — layout, workflows, and complete keybinding reference.

## Development

```bash
go vet ./...
go test -race ./...
```
