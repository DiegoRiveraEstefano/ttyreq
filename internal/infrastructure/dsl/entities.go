package dsl

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

// ParseWorkspace parses ttyreq.ttyreq into a domain.Workspace.
func ParseWorkspace(content string) (*domain.Workspace, error) {
	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}
	ws := &domain.Workspace{
		Version: "1",
		Logging: domain.DefaultLoggingConfig(),
	}
	for _, blk := range blocks {
		switch blk.name {
		case "workspace":
			m := kvToMap(parseKeyValues(blk.lines))
			ws.Name = m["name"]
			if v := m["version"]; v != "" {
				ws.Version = v
			}
			ws.ActiveOrg = m["active_org"]
			ws.ActiveProject = m["active_project"]
			ws.ActiveEnv = m["active_env"]
		case "logging":
			m := kvToMap(parseKeyValues(blk.lines))
			if v, ok := m["enabled"]; ok {
				ws.Logging.Enabled = strings.EqualFold(v, "true")
			}
			if d := m["dir"]; d != "" {
				ws.Logging.Dir = d
			}
			if maxS := m["max_body_bytes"]; maxS != "" {
				if n, convErr := strconv.Atoi(maxS); convErr == nil && n > 0 {
					ws.Logging.MaxBodyBytes = n
				}
			}
		default:
			return nil, fmt.Errorf("%w: unknown workspace block %q", domain.ErrInvalidFormat, blk.name)
		}
	}
	return ws, nil
}

// FormatWorkspace serializes a domain.Workspace into ttyreq.ttyreq format.
func FormatWorkspace(ws *domain.Workspace) string {
	var b strings.Builder
	version := ws.Version
	if version == "" {
		version = "1"
	}
	meta := []domain.KeyValue{
		{Key: "name", Value: ws.Name, Enabled: true},
		{Key: "version", Value: version, Enabled: true},
	}
	if ws.ActiveOrg != "" {
		meta = append(meta, domain.KeyValue{Key: "active_org", Value: ws.ActiveOrg, Enabled: true})
	}
	if ws.ActiveProject != "" {
		meta = append(meta, domain.KeyValue{Key: "active_project", Value: ws.ActiveProject, Enabled: true})
	}
	if ws.ActiveEnv != "" {
		meta = append(meta, domain.KeyValue{Key: "active_env", Value: ws.ActiveEnv, Enabled: true})
	}
	writePlainKVBlock(&b, "workspace", meta)

	logDir := ws.Logging.Dir
	if logDir == "" {
		logDir = domain.DefaultLoggingConfig().Dir
	}
	maxBytes := ws.Logging.MaxBodyBytes
	if maxBytes <= 0 {
		maxBytes = domain.DefaultLoggingConfig().MaxBodyBytes
	}
	writePlainKVBlock(&b, "logging", []domain.KeyValue{
		{Key: "enabled", Value: strconv.FormatBool(ws.Logging.Enabled), Enabled: true},
		{Key: "dir", Value: logDir, Enabled: true},
		{Key: "max_body_bytes", Value: strconv.Itoa(maxBytes), Enabled: true},
	})
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// ParseOrganization parses org.ttyreq into a domain.Organization.
func ParseOrganization(content string) (*domain.Organization, error) {
	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}
	org := &domain.Organization{}
	for _, blk := range blocks {
		switch blk.name {
		case "meta":
			m := kvToMap(parseKeyValues(blk.lines))
			org.Name = m["name"]
			org.Description = m["description"]
		case "vars":
			org.Variables = parseKeyValues(blk.lines)
		case "middlewares":
			org.Middlewares = parseMiddlewares(blk.lines, "org")
		default:
			return nil, fmt.Errorf("%w: unknown org block %q", domain.ErrInvalidFormat, blk.name)
		}
	}
	return org, nil
}

// FormatOrganization serializes a domain.Organization into org.ttyreq format.
func FormatOrganization(org *domain.Organization) string {
	var b strings.Builder
	meta := []domain.KeyValue{}
	if org.Name != "" {
		meta = append(meta, domain.KeyValue{Key: "name", Value: org.Name, Enabled: true})
	}
	if org.Description != "" {
		meta = append(meta, domain.KeyValue{Key: "description", Value: org.Description, Enabled: true})
	}
	writePlainKVBlock(&b, "meta", meta)
	writeKVBlock(&b, "vars", org.Variables)
	writeMiddlewaresBlock(&b, org.Middlewares)
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// ParseProject parses project.ttyreq into a domain.Project.
func ParseProject(content string) (*domain.Project, error) {
	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}
	proj := &domain.Project{
		DefaultAuth: domain.AuthConfig{Type: domain.AuthNone},
	}
	for _, blk := range blocks {
		switch blk.name {
		case "meta":
			m := kvToMap(parseKeyValues(blk.lines))
			proj.Name = m["name"]
			proj.Description = m["description"]
		case "vars":
			proj.Variables = parseKeyValues(blk.lines)
		case "headers":
			proj.DefaultHeaders = parseKeyValues(blk.lines)
		case "auth":
			m := kvToMap(parseKeyValues(blk.lines))
			if t := strings.ToLower(m["type"]); t != "" {
				proj.DefaultAuth.Type = domain.AuthType(t)
			}
		case "auth:bearer":
			proj.DefaultAuth.Type = domain.AuthBearer
			m := kvToMap(parseKeyValues(blk.lines))
			proj.DefaultAuth.Bearer.Token = m["token"]
		case "auth:basic":
			proj.DefaultAuth.Type = domain.AuthBasic
			m := kvToMap(parseKeyValues(blk.lines))
			proj.DefaultAuth.Basic.Username = m["username"]
			proj.DefaultAuth.Basic.Password = m["password"]
		case "auth:apikey":
			proj.DefaultAuth.Type = domain.AuthAPIKey
			m := kvToMap(parseKeyValues(blk.lines))
			proj.DefaultAuth.APIKey.Key = m["key"]
			proj.DefaultAuth.APIKey.Value = m["value"]
			proj.DefaultAuth.APIKey.Placement = m["placement"]
			if proj.DefaultAuth.APIKey.Placement == "" {
				proj.DefaultAuth.APIKey.Placement = "header"
			}
		case "auth:oauth2":
			proj.DefaultAuth.Type = domain.AuthOAuth2
			m := kvToMap(parseKeyValues(blk.lines))
			proj.DefaultAuth.OAuth2.GrantType = m["grant_type"]
			if proj.DefaultAuth.OAuth2.GrantType == "" {
				proj.DefaultAuth.OAuth2.GrantType = "client_credentials"
			}
			proj.DefaultAuth.OAuth2.TokenURL = m["token_url"]
			proj.DefaultAuth.OAuth2.ClientID = m["client_id"]
			proj.DefaultAuth.OAuth2.ClientSecret = m["client_secret"]
			proj.DefaultAuth.OAuth2.Scope = m["scope"]
			proj.DefaultAuth.OAuth2.Username = m["username"]
			proj.DefaultAuth.OAuth2.Password = m["password"]
			proj.DefaultAuth.OAuth2.HeaderPrefix = m["header_prefix"]
			if proj.DefaultAuth.OAuth2.HeaderPrefix == "" {
				proj.DefaultAuth.OAuth2.HeaderPrefix = "Bearer"
			}
		case "middlewares":
			proj.Middlewares = parseMiddlewares(blk.lines, "project")
		default:
			return nil, fmt.Errorf("%w: unknown project block %q", domain.ErrInvalidFormat, blk.name)
		}
	}
	return proj, nil
}

// FormatProject serializes a domain.Project into project.ttyreq format.
func FormatProject(proj *domain.Project) string {
	var b strings.Builder
	meta := []domain.KeyValue{}
	if proj.Name != "" {
		meta = append(meta, domain.KeyValue{Key: "name", Value: proj.Name, Enabled: true})
	}
	if proj.Description != "" {
		meta = append(meta, domain.KeyValue{Key: "description", Value: proj.Description, Enabled: true})
	}
	writePlainKVBlock(&b, "meta", meta)
	writeKVBlock(&b, "vars", proj.Variables)
	writeKVBlock(&b, "headers", proj.DefaultHeaders)
	writeAuthBlocks(&b, proj.DefaultAuth)
	writeMiddlewaresBlock(&b, proj.Middlewares)
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// ParseEnvironment parses <env>.ttyreq into a domain.Environment.
func ParseEnvironment(content string) (*domain.Environment, error) {
	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}
	env := &domain.Environment{}
	for _, blk := range blocks {
		switch blk.name {
		case "meta":
			m := kvToMap(parseKeyValues(blk.lines))
			env.Name = m["name"]
		case "vars":
			env.Variables = parseKeyValues(blk.lines)
		case "vars:secret":
			env.SecretKeys = parseList(blk.lines)
		default:
			return nil, fmt.Errorf("%w: unknown environment block %q", domain.ErrInvalidFormat, blk.name)
		}
	}
	return env, nil
}

// FormatEnvironment serializes non-secret environment variables and secret key names.
// Actual secret values are written separately via FormatSecrets.
func FormatEnvironment(env *domain.Environment) string {
	var b strings.Builder
	if env.Name != "" {
		writePlainKVBlock(&b, "meta", []domain.KeyValue{
			{Key: "name", Value: env.Name, Enabled: true},
		})
	}
	var plainVars []domain.KeyValue
	secretSet := make(map[string]bool)
	for _, k := range env.SecretKeys {
		secretSet[k] = true
	}
	var secretKeys []string
	seenSecret := make(map[string]bool)
	for _, kv := range env.Variables {
		if kv.Secret {
			if kv.Key != "" && !seenSecret[kv.Key] {
				secretKeys = append(secretKeys, kv.Key)
				seenSecret[kv.Key] = true
			}
			continue
		}
		if !secretSet[kv.Key] {
			plainVars = append(plainVars, kv)
		}
	}
	for _, k := range env.SecretKeys {
		if k != "" && !seenSecret[k] {
			secretKeys = append(secretKeys, k)
			seenSecret[k] = true
		}
	}
	writeKVBlock(&b, "vars", plainVars)
	writeListBlock(&b, "vars:secret", secretKeys)
	if b.Len() == 0 {
		return "vars {\n}\n"
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// ParseSecrets parses <env>.secret.ttyreq into a slice of secret KeyValue entries.
func ParseSecrets(content string) ([]domain.KeyValue, error) {
	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}
	var out []domain.KeyValue
	for _, blk := range blocks {
		if blk.name == "vars:secret" {
			kvs := parseKeyValues(blk.lines)
			for i := range kvs {
				kvs[i].Secret = true
			}
			out = append(out, kvs...)
		}
	}
	return out, nil
}

// FormatSecrets serializes secret environment variable values for <env>.secret.ttyreq.
func FormatSecrets(secrets []domain.KeyValue) string {
	var b strings.Builder
	writeKVBlock(&b, "vars:secret", secrets)
	if b.Len() == 0 {
		return ""
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func parseMiddlewares(lines []string, scope string) []domain.MiddlewareRef {
	kvs := parseKeyValues(lines)
	out := make([]domain.MiddlewareRef, 0, len(kvs))
	for _, kv := range kvs {
		phase := "around"
		scriptPath := kv.Value
		if parts := strings.SplitN(kv.Value, "|", 2); len(parts) == 2 {
			phase = strings.ToLower(strings.TrimSpace(parts[0]))
			scriptPath = strings.TrimSpace(parts[1])
		}
		if phase == "" {
			phase = "around"
		}
		out = append(out, domain.MiddlewareRef{
			Name:       kv.Key,
			Phase:      phase,
			ScriptPath: scriptPath,
			Scope:      scope,
			Enabled:    kv.Enabled,
		})
	}
	return out
}

func writeMiddlewaresBlock(b *strings.Builder, mws []domain.MiddlewareRef) {
	if len(mws) == 0 {
		return
	}
	kvs := make([]domain.KeyValue, 0, len(mws))
	for _, mw := range mws {
		phase := mw.Phase
		if phase == "" {
			phase = "around"
		}
		kvs = append(kvs, domain.KeyValue{
			Key:     mw.Name,
			Value:   phase + " | " + mw.ScriptPath,
			Enabled: mw.Enabled,
		})
	}
	writeKVBlock(b, "middlewares", kvs)
}
