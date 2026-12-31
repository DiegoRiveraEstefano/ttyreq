package domain

import "strings"

// HTTPMethod enumerates supported HTTP methods.
type HTTPMethod string

const (
	MethodGET     HTTPMethod = "GET"
	MethodPOST    HTTPMethod = "POST"
	MethodPUT     HTTPMethod = "PUT"
	MethodPATCH   HTTPMethod = "PATCH"
	MethodDELETE  HTTPMethod = "DELETE"
	MethodHEAD    HTTPMethod = "HEAD"
	MethodOPTIONS HTTPMethod = "OPTIONS"
)

// AllHTTPMethods returns HTTP methods in UI cycling order.
func AllHTTPMethods() []HTTPMethod {
	return []HTTPMethod{
		MethodGET,
		MethodPOST,
		MethodPUT,
		MethodPATCH,
		MethodDELETE,
		MethodHEAD,
		MethodOPTIONS,
	}
}

// KeyValue represents an ordered, toggleable key-value pair.
type KeyValue struct {
	Key     string
	Value   string
	Enabled bool
	Secret  bool
}

// AuthType enumerates supported authentication schemes.
type AuthType string

const (
	AuthNone    AuthType = "none"
	AuthInherit AuthType = "inherit"
	AuthBearer  AuthType = "bearer"
	AuthBasic   AuthType = "basic"
	AuthAPIKey  AuthType = "apikey"
	AuthOAuth2  AuthType = "oauth2"
)

// AllAuthTypes returns auth types in UI selection order.
func AllAuthTypes() []AuthType {
	return []AuthType{
		AuthNone,
		AuthInherit,
		AuthBearer,
		AuthBasic,
		AuthAPIKey,
		AuthOAuth2,
	}
}

// BearerAuth holds Bearer token configuration.
type BearerAuth struct {
	Token string
}

// BasicAuth holds HTTP Basic auth credentials.
type BasicAuth struct {
	Username string
	Password string
}

// APIKeyAuth holds API key authentication settings.
type APIKeyAuth struct {
	Key       string
	Value     string
	Placement string // "header" | "query"
}

// OAuth2Auth holds OAuth 2.0 token acquisition settings.
type OAuth2Auth struct {
	GrantType    string // "client_credentials" | "password"
	TokenURL     string
	ClientID     string
	ClientSecret string
	Scope        string
	Username     string
	Password     string
	HeaderPrefix string // defaults to "Bearer"
}

// AuthConfig configures authentication on a project or request.
type AuthConfig struct {
	Type   AuthType
	Bearer BearerAuth
	Basic  BasicAuth
	APIKey APIKeyAuth
	OAuth2 OAuth2Auth
}

// BodyType enumerates supported HTTP request body modes.
type BodyType string

const (
	BodyNone           BodyType = "none"
	BodyJSON           BodyType = "json"
	BodyXML            BodyType = "xml"
	BodyText           BodyType = "text"
	BodyGraphQL        BodyType = "graphql"
	BodyFormURLEncoded BodyType = "form-urlencoded"
	BodyMultipart      BodyType = "multipart"
)

// AllBodyTypes returns body types in UI selection order.
func AllBodyTypes() []BodyType {
	return []BodyType{
		BodyNone,
		BodyJSON,
		BodyText,
		BodyXML,
		BodyGraphQL,
		BodyFormURLEncoded,
		BodyMultipart,
	}
}

// BodyConfig stores the request body payload.
type BodyConfig struct {
	Type        BodyType
	Content     string
	GraphQLVars string
	Form        []KeyValue
	Multipart   []KeyValue // values prefixed with "@file:" upload a file
}

// Assertion represents a declarative response check, e.g. `res.status == 200`.
type Assertion struct {
	Expression string
	Enabled    bool
}

// RequestScripts holds Lua lifecycle scripts embedded in a .ttyreq file.
type RequestScripts struct {
	PreRequest   string
	PostResponse string
	Tests        string
}

// Request is a saved API request stored as a .ttyreq file.
type Request struct {
	OrgSlug     string
	ProjectSlug string
	Folder      string // slash-separated relative folder, "" for root
	Slug        string
	Name        string
	Description string
	Seq         int
	Tags        []string
	Method      HTTPMethod
	URL         string
	QueryParams []KeyValue
	Headers     []KeyValue
	Auth        AuthConfig
	Body        BodyConfig
	PreVars     []KeyValue
	Assertions  []Assertion
	Scripts     RequestScripts
	FilePath    string
}

// RelID returns the request identifier relative to its project (`folder/slug` or `slug`).
func (r *Request) RelID() string {
	folder := strings.Trim(strings.ReplaceAll(r.Folder, "\\", "/"), "/")
	if folder == "" {
		return r.Slug
	}
	return folder + "/" + r.Slug
}

// Clone returns a deep copy of the request.
func (r *Request) Clone() *Request {
	if r == nil {
		return nil
	}
	cp := *r
	cp.Tags = append([]string(nil), r.Tags...)
	cp.QueryParams = append([]KeyValue(nil), r.QueryParams...)
	cp.Headers = append([]KeyValue(nil), r.Headers...)
	cp.Body.Form = append([]KeyValue(nil), r.Body.Form...)
	cp.Body.Multipart = append([]KeyValue(nil), r.Body.Multipart...)
	cp.PreVars = append([]KeyValue(nil), r.PreVars...)
	cp.Assertions = append([]Assertion(nil), r.Assertions...)
	return &cp
}

// RequestFilter specifies search/filter criteria for listing requests.
type RequestFilter struct {
	Query  string
	Method HTTPMethod
	Tag    string
	Folder string
}
