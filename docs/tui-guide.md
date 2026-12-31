# TUI Guide

## Layout

- **Top bar**: active organization (`O`), project (`P`), environment (`E`), middleware shortcut (`M`), and auto-log indicator (`L`).
- **Sidebar**: search box, method filter badge, and folder-grouped request list (`*` marks unsaved changes).
- **Request pane**: method badge, URL bar, and tabs: `Params`, `Headers`, `Auth`, `Body`, `Asserts`, `Scripts`, `Meta`.
- **Response pane**: status badge, latency, size, test summary, and tabs: `Body`, `Headers`, `Tests`, `Logs`, `Saved`.
- **Status bar**: key hints or latest execution/save toast.

When terminal width is `>= 110` columns, Request and Response panes render side by side; narrower terminals stack them vertically.

## Common Workflows

- **Search & filter**: In the Sidebar, press `/` to filter by name, URL, folder, or `#tag` (e.g. `users #smoke`). Press `Enter` to keep the filter or `Esc` to clear it. Press `f` to cycle the HTTP method filter.
- **Manage requests**: In the Sidebar, press `n` (new), `c` (clone), `m` (move across folders, projects, or orgs), `r` (rename), or `d` (delete).
- **Edit & send**: Press `Enter` or `Tab` to focus the Request pane, `v` to cycle method, `u` to edit URL, `[` / `]` to switch tabs, `ctrl+s` to save, and `ctrl+r` to send (`ctrl+x` cancels an in-flight request).
- **Manage orgs, projects, envs, secrets**: Press `O`, `P`, or `E` to open the modal. Press `n` to create, `Enter` to switch, `v` to edit variables (`s` marks a secret and `t` toggles masking inside Environments), `h` in Projects to edit default headers, and `d` to delete.
- **Manage Lua middlewares**: Press `M`. Press `Tab`/`s` to switch between `org` and `project` scope, `n` to create a script from a starter `intercept(req, next)` template, `Space` to enable/disable, `e`/`Enter` to edit Lua code (`ctrl+s` saves), and `d` to delete.
- **Save and browse response logs**: Press `L` to toggle automatic logging, or `w` to save the current response immediately. In the Response **Saved** tab, press `Enter` to preview a historical snapshot or `R` to refresh the list.

## Keybindings

### Global

| Key | Action |
| --- | --- |
| `ctrl+r` | Send active request. |
| `ctrl+x` | Cancel in-flight request. |
| `ctrl+s` | Save active request (`.ttyreq`). |
| `tab` / `shift+tab` | Cycle pane focus (when not editing text). |
| `ctrl+1` / `ctrl+2` / `ctrl+3` | Jump to Sidebar / Request / Response pane. |
| `O` / `P` / `E` / `M` | Open Orgs / Projects / Environments / Middlewares modal. |
| `L` | Toggle automatic response logging. |
| `w` | Save current response snapshot to disk. |
| `?` | Toggle help overlay. |
| `ctrl+q` / `ctrl+c` | Quit. |

### Sidebar

| Key | Action |
| --- | --- |
| `j` / `k` or arrows | Move selection. |
| `enter` | Focus Request pane. |
| `/` | Search by text or `#tag`. |
| `f` | Cycle HTTP method filter (`ALL`, `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD`, `OPTIONS`). |
| `n` / `c` / `m` / `r` / `d` | New / clone / move / rename / delete request. |

### Request Pane

| Key | Action |
| --- | --- |
| `[` / `]` | Switch request tab. |
| `v` | Cycle HTTP method. |
| `u` | Edit URL bar (`enter`/`esc` finishes). |
| `t` | Cycle Auth type (`Auth` tab) or Body type (`Body` tab). |
| `e` / `enter` | Edit Auth fields, Body textarea, Assertion, or Lua script. |
| `g` | Edit GraphQL variables (`Body` tab when type is `graphql`). |
| `ctrl+p` | Pretty-format JSON body. |
| `1` / `2` / `3` | Switch script sub-tab (`Pre-Request`, `Post-Response`, `Tests`). |
| `i` | Edit Name, Folder, Tags, Description (`Meta` tab). |
| `esc` | Exit text editing mode. |

### Key-Value & Assertion Editors

| Key | Action |
| --- | --- |
| `j` / `k` or arrows | Select row. |
| `a` | Add entry. |
| `e` / `enter` | Edit selected entry (`tab` switches Key/Value, `enter` saves). |
| `space` | Enable/disable entry (`~` prefix in `.ttyreq`). |
| `x` / `backspace` / `delete` | Delete selected entry. |
| `s` / `t` | Toggle secret flag / reveal masked values (Environments modal only). |

### Response Pane

| Key | Action |
| --- | --- |
| `[` / `]` | Switch response tab. |
| `j` / `k` / arrows / `pgup` / `pgdn` | Scroll viewport or move in `Saved` list. |
| `p` | Toggle pretty / raw JSON formatting. |
| `enter` / `R` | Preview selected snapshot / refresh list (`Saved` tab). |
| `w` | Save current response snapshot. |
