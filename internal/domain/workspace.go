package domain

// LoggingConfig configures automatic response snapshot logging.
type LoggingConfig struct {
	Enabled      bool
	Dir          string
	MaxBodyBytes int
}

// DefaultLoggingConfig returns sensible defaults for response logging.
func DefaultLoggingConfig() LoggingConfig {
	return LoggingConfig{
		Enabled:      false,
		Dir:          "logs/responses",
		MaxBodyBytes: 1048576, // 1 MiB
	}
}

// Workspace represents the root ttyreq directory loaded from disk.
type Workspace struct {
	RootDir       string
	Name          string
	Version       string
	ActiveOrg     string
	ActiveProject string
	ActiveEnv     string
	Logging       LoggingConfig
}

// MiddlewareRef references a Lua middleware script attached to an org or project.
type MiddlewareRef struct {
	Name       string
	Phase      string // "around" | "request" | "response"
	ScriptPath string // relative to org or project dir, e.g. "scripts/auth-sign.lua"
	Scope      string // "org" | "project"
	Enabled    bool
}

// LoadedMiddleware is a middleware definition paired with its loaded Lua source.
type LoadedMiddleware struct {
	Ref     MiddlewareRef
	Content string
}

// ScriptFile represents a Lua script stored on disk under an org or project.
type ScriptFile struct {
	Scope       string // "org" | "project"
	OrgSlug     string
	ProjectSlug string
	Name        string
	RelPath     string
	Content     string
}

// Organization is a top-level grouping above projects (not a multi-tenant boundary).
type Organization struct {
	Slug        string
	Name        string
	Description string
	Variables   []KeyValue
	Middlewares []MiddlewareRef
}

// Project groups requests, environments, defaults, and project-scoped middlewares.
type Project struct {
	OrgSlug        string
	Slug           string
	Name           string
	Description    string
	Variables      []KeyValue
	DefaultHeaders []KeyValue
	DefaultAuth    AuthConfig
	Middlewares    []MiddlewareRef
}

// Environment stores variable sets for a project.
// Secret key names are listed in SecretKeys and tracked in <env>.ttyreq,
// while their actual values are stored in <env>.secret.ttyreq (gitignored).
type Environment struct {
	OrgSlug     string
	ProjectSlug string
	Slug        string
	Name        string
	Variables   []KeyValue
	SecretKeys  []string
}
