package template

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

var placeholderRe = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

// Resolver implements domain.TemplateResolver with static and built-in dynamic variables.
type Resolver struct{}

// NewResolver creates a new TemplateResolver.
func NewResolver() *Resolver {
	return &Resolver{}
}

// Resolve replaces {{var}} and {{$dynamic}} tokens using vars.
// Unresolved tokens are left intact and returned (deduplicated) in unresolved.
func (r *Resolver) Resolve(input string, vars map[string]string) (string, []string) {
	if !strings.Contains(input, "{{") {
		return input, nil
	}
	var unresolved []string
	seen := make(map[string]bool)

	out := placeholderRe.ReplaceAllStringFunc(input, func(match string) string {
		name := strings.TrimSpace(match[2 : len(match)-2])
		if name == "" {
			return match
		}
		if strings.HasPrefix(name, "$") {
			if val, ok := resolveDynamic(name); ok {
				return val
			}
		}
		if vars != nil {
			if val, ok := vars[name]; ok {
				return val
			}
		}
		if !seen[name] {
			seen[name] = true
			unresolved = append(unresolved, name)
		}
		return match
	})

	return out, unresolved
}

func resolveDynamic(name string) (string, bool) {
	switch name {
	case "$uuid":
		return newUUIDv4(), true
	case "$timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "$timestampMs":
		return strconv.FormatInt(time.Now().UnixMilli(), 10), true
	case "$isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), true
	case "$randomInt":
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			return strconv.FormatInt(time.Now().UnixNano()%1000000, 10), true
		}
		return n.String(), true
	}
	if strings.HasPrefix(name, "$env.") {
		envKey := strings.TrimPrefix(name, "$env.")
		if envKey != "" {
			if val, ok := os.LookupEnv(envKey); ok {
				return val, true
			}
		}
		return "", false
	}
	return "", false
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ResolveRequest produces a ResolvedRequest with all placeholders interpolated.
func (r *Resolver) ResolveRequest(req *domain.Request, vars map[string]string) (*domain.ResolvedRequest, error) {
	seen := make(map[string]bool)
	var unresolved []string
	resolve := func(s string) string {
		out, missing := r.Resolve(s, vars)
		for _, m := range missing {
			if !seen[m] {
				seen[m] = true
				unresolved = append(unresolved, m)
			}
		}
		return out
	}

	method := req.Method
	if method == "" {
		method = domain.MethodGET
	}

	resolved := &domain.ResolvedRequest{
		Method:         method,
		URL:            resolve(req.URL),
		Headers:        make(map[string]string),
		Query:          make(map[string]string),
		Body:           resolve(req.Body.Content),
		BodyType:       req.Body.Type,
		GraphQLVars:    resolve(req.Body.GraphQLVars),
		UnresolvedVars: nil,
	}

	for _, kv := range req.QueryParams {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		resolved.Query[resolve(kv.Key)] = resolve(kv.Value)
	}
	for _, kv := range req.Headers {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		resolved.Headers[resolve(kv.Key)] = resolve(kv.Value)
	}
	for _, kv := range req.Body.Form {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		resolved.Form = append(resolved.Form, domain.KeyValue{
			Key:     resolve(kv.Key),
			Value:   resolve(kv.Value),
			Enabled: true,
		})
	}
	for _, kv := range req.Body.Multipart {
		if !kv.Enabled || kv.Key == "" {
			continue
		}
		resolved.Multipart = append(resolved.Multipart, domain.KeyValue{
			Key:     resolve(kv.Key),
			Value:   resolve(kv.Value),
			Enabled: true,
		})
	}

	auth := req.Auth
	switch auth.Type {
	case domain.AuthBearer:
		auth.Bearer.Token = resolve(auth.Bearer.Token)
	case domain.AuthBasic:
		auth.Basic.Username = resolve(auth.Basic.Username)
		auth.Basic.Password = resolve(auth.Basic.Password)
	case domain.AuthAPIKey:
		auth.APIKey.Key = resolve(auth.APIKey.Key)
		auth.APIKey.Value = resolve(auth.APIKey.Value)
	case domain.AuthOAuth2:
		auth.OAuth2.GrantType = resolve(auth.OAuth2.GrantType)
		auth.OAuth2.TokenURL = resolve(auth.OAuth2.TokenURL)
		auth.OAuth2.ClientID = resolve(auth.OAuth2.ClientID)
		auth.OAuth2.ClientSecret = resolve(auth.OAuth2.ClientSecret)
		auth.OAuth2.Scope = resolve(auth.OAuth2.Scope)
		auth.OAuth2.Username = resolve(auth.OAuth2.Username)
		auth.OAuth2.Password = resolve(auth.OAuth2.Password)
		auth.OAuth2.HeaderPrefix = resolve(auth.OAuth2.HeaderPrefix)
	}
	resolved.Auth = auth
	resolved.UnresolvedVars = unresolved
	return resolved, nil
}
