# Getting Started & CLI

## Prerequisites

- Go 1.27 or newer (matching `go.mod`).

## Build

```bash
go build -o ./bin/ttyreq ./cmd/ttyreq
```

Check version:

```bash
./bin/ttyreq --version
```

## Workspace Discovery

`ttyreq` resolves the workspace directory in this order:

1. `--dir <path>` flag.
2. `TTYREQ_DIR` environment variable.
3. Nearest directory containing `ttyreq.ttyreq`, searching upward from the current directory and stopping at `.git` or filesystem root.
4. `~/.ttyreq`.

## Initialize a Workspace

```bash
./bin/ttyreq --init --dir ./api-tests
```

If `--dir` is omitted with `--init`, `ttyreq` initializes the current working directory.

An empty workspace is seeded with:

- Organization `default` (`orgs/default/org.ttyreq`)
- Org middleware `orgs/default/scripts/request-logger.lua`
- Project `starter` (`orgs/default/projects/starter/project.ttyreq`)
- Environment `dev` (`dev.ttyreq` and `dev.secret.ttyreq`)
- Sample requests `examples/health-get` and `examples/echo-post`

## Directory Structure

```text
<workspace>/
  ttyreq.ttyreq
  logs/responses/
    history.jsonl
    YYYY-MM-DD/<HHMMSS.mmm>_<METHOD>_<slug>_<status>.json
  orgs/<org-slug>/
    org.ttyreq
    scripts/*.lua
    projects/<project-slug>/
      project.ttyreq
      scripts/*.lua
      environments/<env-slug>.ttyreq
      environments/<env-slug>.secret.ttyreq
      requests/<folder>/<request-slug>.ttyreq
```

## Git Workflow

- Commit: `ttyreq.ttyreq`, `org.ttyreq`, `project.ttyreq`, `environments/<env>.ttyreq`, `requests/**/*.ttyreq`, and `scripts/*.lua`.
- Ignore: `*.secret.ttyreq` (secret values, created with mode `0600`) and `logs/`.

Example `.gitignore` entries for a workspace repository:

```gitignore
*.secret.ttyreq
logs/
```

## CLI Flags

| Flag | Description |
| --- | --- |
| `--dir <path>` | Workspace directory path. |
| `--init` | Initialize starter workspace and exit. |
| `--run <rel-id>` | Execute a request headlessly (e.g. `examples/health-get`). |
| `--org <slug>` | Organization slug override for `--run`. |
| `--project <slug>` | Project slug override for `--run`. |
| `--env <slug>` | Environment slug override for `--run`. |
| `--log` | Save a response snapshot log during `--run`. |
| `--version` | Print version and exit. |

When `--init` and `--run` are omitted, `ttyreq` opens the interactive TUI.

## Headless Execution (CI)

```bash
./bin/ttyreq --dir ./api-tests --org default --project starter --env dev --run examples/echo-post --log
```

Exit codes:

- `0`: Request succeeded and all enabled assertions and Lua tests passed.
- `1`: Request failed, errored, or one or more assertions/tests failed.
