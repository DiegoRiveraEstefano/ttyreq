# ttyreq

Cliente de APIs en terminal (TUI) estilo Bruno/Postman escrito en Go con **Bubble Tea v2**, **Bubbles v2**, **Lip Gloss v2** y scripting sandboxed en **Lua (gopher-lua)**.

Diseñado con **Clean Architecture** y almacenamiento en archivos de texto plano enriquecidos (`.ttyreq`) amigables para **Git**.

## Características principales

- **Formato `.ttyreq` Git-friendly**: bloques declarativos inspirados en Bruno (`meta`, `http`, `params:query`, `headers`, `auth*`, `body:*`, `vars:pre-request`, `assert`, `script:pre-request`, `script:post-response`, `tests`) con serialización determinista y sin escapar JSON ni Lua.
- **Organización jerárquica**: `Workspace → Organization → Project → Environment / Requests / Scripts`. Las organizaciones agrupan proyectos (sin ser tenants).
- **Variables y secretos**:
  - Herencia: `Org < Project < Environment < Secrets < Request pre-request`.
  - Variables dinámicas: `{{$uuid}}`, `{{$timestamp}}`, `{{$timestampMs}}`, `{{$isoTimestamp}}`, `{{$randomInt}}`, `{{$env.VAR}}`.
  - Los nombres de variables secretas se versionan en `<env>.ttyreq` (`vars:secret`), mientras que sus valores viven en `<env>.secret.ttyreq` (permisos `0600` y gitignored).
- **Autenticación**: `none`, `inherit` (hereda del proyecto), `bearer`, `basic`, `apikey` (`header` o `query`) y `oauth2` (`client_credentials` / `password` con caché en memoria).
- **Tipos de body**: `none`, `json`, `text`, `xml`, `graphql` (query + variables), `form-urlencoded`, `multipart` (soporta `@file:/ruta`).
- **Aserciones declarativas (`assert`)**:
  - Ejemplos: `res.status == 200`, `res.body == {"ok": true}`, `res.body.items[0].name == "Ada"`, `len(res.body.items) >= 2`, `res.headers["Content-Type"] contains "application/json"`, `res.body.id exists`, `res.body.name matches "^A"`.
- **Motor de scripts Lua sandboxed (`gopher-lua`)**:
  - Sin acceso a `io`, `package` ni `os.execute`; `os` limitado a `time()`, `date()`, `clock()`; timeout configurable por script.
  - Helpers integrados: `json.encode/decode`, `base64.encode/decode`, `crypto.sha256/md5/hmac_sha256`, `env.get/set/all`, `vars.get/set`, `log(...)`, `console.log(...)`.
  - **Middlewares e Interceptors** a nivel de Organización y Proyecto:
    - `function intercept(req, next)` (estilo Axios/Express: permite modificar `req`, reintentar, transformar `res` o devolver un mock).
    - `function on_request(req, ctx)` / `function on_response(req, res, ctx)`.
  - **Tests Lua** con `test(name, fn)`, `expect(val):to_equal(...)`, `:to_contain(...)`, `:to_have_length(...)`, `:to_match(...)`, `assert_eq`, `assert_true`.
- **Buscador y filtros**: búsqueda instantánea por texto y `#tag`, más filtro por método HTTP.
- **Operaciones**: crear, editar, clonar, renombrar, mover (entre carpetas, proyectos u organizaciones) y eliminar requests.
- **Logs de respuestas**: guardado automático opcional (`L`) o manual (`w`) en `<workspace>/logs/responses/YYYY-MM-DD/*.json` con índice `history.jsonl` e historial inspeccionable dentro de la TUI.

## Estructura del workspace

```text
<workspace>/
  ttyreq.ttyreq
  logs/responses/
    history.jsonl
    2026-12-31/*.json
  orgs/<org-slug>/
    org.ttyreq
    scripts/*.lua
    projects/<project-slug>/
      project.ttyreq
      scripts/*.lua
      environments/<env-slug>.ttyreq
      environments/<env-slug>.secret.ttyreq   # gitignored (0600)
      requests/<folder>/<request-slug>.ttyreq
```

Precedencia de descubrimiento: `--dir` → `$TTYREQ_DIR` → directorio actual/ancestros con `ttyreq.ttyreq` → `~/.ttyreq`.

## Ejemplo `.ttyreq`

```text
meta {
  name: Echo POST
  tags: demo, post, json
}

http {
  method: POST
  url: {{base_url}}/post
  body: json
  auth: bearer
}

headers {
  Content-Type: application/json
}

auth:bearer {
  token: {{sample_token}}
}

body:json {
  {
    "hello": "ttyreq",
    "timestamp": "{{$isoTimestamp}}"
  }
}

assert {
  res.status == 200
  res.body.json.hello == "ttyreq"
}

script:post-response {
  if res.status == 200 and res.json then
    env.set("last_echo", res.json.json.hello)
  end
}

tests {
  test("returns posted json", function()
    expect(res.status):to_equal(200)
    expect(res.json.json.hello):to_equal("ttyreq")
  end)
}
```

## Arquitectura Clean

```text
cmd/ttyreq/                  # Entrypoint CLI + lanzamiento de TUI
internal/
  domain/                    # Entidades, errores y puertos (Go puro)
  application/               # WorkspaceService, RequestService, ExecutionService
  infrastructure/
    dsl/                     # Parser/serializador .ttyreq
    storage/                 # Repositorio en filesystem + descubrimiento
    template/                # Interpolación {{var}} y {{$dynamic}}
    httpclient/              # Transporte HTTP + auth + caché OAuth2
    assertions/              # Evaluador de aserciones declarativas
    scripting/               # Motor Lua sandboxed + middlewares + expect DSL
    logger/                  # Persistencia de snapshots JSON + history.jsonl
  tui/                       # Interfaz Bubble Tea v2 / Bubbles v2 / Lip Gloss v2
```

## Uso

```bash
# Compilar
go build -o ./bin/ttyreq ./cmd/ttyreq

# Abrir TUI (auto-inicializa workspace starter si está vacío)
./bin/ttyreq

# Usar un directorio específico (ej. dentro de un repo Git)
./bin/ttyreq --dir ./api-tests

# Inicializar workspace starter y salir
./bin/ttyreq --init --dir ./api-tests

# Ejecutar una request en modo headless (ideal para CI)
./bin/ttyreq --dir ./api-tests --run examples/health-get --env dev --log
```

## Atajos principales de la TUI

| Tecla | Acción |
| --- | --- |
| `ctrl+r` | Enviar request activa |
| `ctrl+x` | Cancelar request en curso |
| `ctrl+s` | Guardar request activa (`.ttyreq`) |
| `tab` / `shift+tab` | Cambiar foco entre paneles (`Sidebar` / `Request` / `Response`) |
| `ctrl+1` / `ctrl+2` / `ctrl+3` | Saltar directo a panel |
| `O` / `P` / `E` / `M` | Gestionar Orgs / Projects / Environments / Middlewares Lua |
| `L` | Activar/desactivar auto-log de respuestas |
| `w` | Guardar snapshot de la respuesta actual |
| `/` / `f` | Buscar (texto y `#tag`) / filtrar por método HTTP |
| `n` / `c` / `m` / `r` / `d` | Nueva / clonar / mover / renombrar / eliminar request |
| `[` / `]` | Cambiar pestañas en Request / Response |
| `v` / `u` | Ciclar método HTTP / editar URL |
| `t` | Ciclar tipo de Auth o Body |
| `ctrl+p` | Formatear JSON |
| `p` | Alternar respuesta pretty / raw |
| `esc` | Salir de modo edición / cerrar modal |
| `?` | Ayuda |
| `ctrl+q` | Salir |

## Desarrollo y tests

```bash
go vet ./...
go test -race ./...
```
