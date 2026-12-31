package dsl

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

// ParseRequest parses a .ttyreq request file into a domain.Request.
func ParseRequest(content string) (*domain.Request, error) {
	blocks, err := parseBlocks(content)
	if err != nil {
		return nil, err
	}

	req := &domain.Request{
		Method: domain.MethodGET,
		Auth:   domain.AuthConfig{Type: domain.AuthNone},
		Body:   domain.BodyConfig{Type: domain.BodyNone},
	}

	for _, blk := range blocks {
		switch blk.name {
		case "meta":
			m := kvToMap(parseKeyValues(blk.lines))
			req.Name = m["name"]
			req.Description = m["description"]
			if s, ok := m["seq"]; ok {
				if n, convErr := strconv.Atoi(s); convErr == nil {
					req.Seq = n
				}
			}
			if tags, ok := m["tags"]; ok && tags != "" {
				for _, t := range strings.Split(tags, ",") {
					t = strings.TrimSpace(t)
					if t != "" {
						req.Tags = append(req.Tags, t)
					}
				}
			}

		case "http":
			m := kvToMap(parseKeyValues(blk.lines))
			if method, ok := m["method"]; ok && method != "" {
				req.Method = domain.HTTPMethod(strings.ToUpper(method))
			}
			req.URL = m["url"]
			if bodyType, ok := m["body"]; ok && bodyType != "" {
				req.Body.Type = domain.BodyType(strings.ToLower(bodyType))
			}
			if authType, ok := m["auth"]; ok && authType != "" {
				req.Auth.Type = domain.AuthType(strings.ToLower(authType))
			}

		case "params:query":
			req.QueryParams = parseKeyValues(blk.lines)

		case "headers":
			req.Headers = parseKeyValues(blk.lines)

		case "auth":
			m := kvToMap(parseKeyValues(blk.lines))
			if t := strings.ToLower(m["type"]); t != "" {
				req.Auth.Type = domain.AuthType(t)
			}

		case "auth:bearer":
			req.Auth.Type = domain.AuthBearer
			m := kvToMap(parseKeyValues(blk.lines))
			req.Auth.Bearer.Token = m["token"]

		case "auth:basic":
			req.Auth.Type = domain.AuthBasic
			m := kvToMap(parseKeyValues(blk.lines))
			req.Auth.Basic.Username = m["username"]
			req.Auth.Basic.Password = m["password"]

		case "auth:apikey":
			req.Auth.Type = domain.AuthAPIKey
			m := kvToMap(parseKeyValues(blk.lines))
			req.Auth.APIKey.Key = m["key"]
			req.Auth.APIKey.Value = m["value"]
			placement := strings.ToLower(m["placement"])
			if placement == "" {
				placement = "header"
			}
			req.Auth.APIKey.Placement = placement

		case "auth:oauth2":
			req.Auth.Type = domain.AuthOAuth2
			m := kvToMap(parseKeyValues(blk.lines))
			req.Auth.OAuth2.GrantType = m["grant_type"]
			if req.Auth.OAuth2.GrantType == "" {
				req.Auth.OAuth2.GrantType = "client_credentials"
			}
			req.Auth.OAuth2.TokenURL = m["token_url"]
			req.Auth.OAuth2.ClientID = m["client_id"]
			req.Auth.OAuth2.ClientSecret = m["client_secret"]
			req.Auth.OAuth2.Scope = m["scope"]
			req.Auth.OAuth2.Username = m["username"]
			req.Auth.OAuth2.Password = m["password"]
			req.Auth.OAuth2.HeaderPrefix = m["header_prefix"]
			if req.Auth.OAuth2.HeaderPrefix == "" {
				req.Auth.OAuth2.HeaderPrefix = "Bearer"
			}

		case "body:json":
			req.Body.Type = domain.BodyJSON
			req.Body.Content = joinRawLines(blk.lines)

		case "body:xml":
			req.Body.Type = domain.BodyXML
			req.Body.Content = joinRawLines(blk.lines)

		case "body:text":
			req.Body.Type = domain.BodyText
			req.Body.Content = joinRawLines(blk.lines)

		case "body:graphql":
			req.Body.Type = domain.BodyGraphQL
			req.Body.Content = joinRawLines(blk.lines)

		case "body:graphql:vars":
			req.Body.GraphQLVars = joinRawLines(blk.lines)

		case "body:form-urlencoded":
			req.Body.Type = domain.BodyFormURLEncoded
			req.Body.Form = parseKeyValues(blk.lines)

		case "body:multipart":
			req.Body.Type = domain.BodyMultipart
			req.Body.Multipart = parseKeyValues(blk.lines)

		case "vars:pre-request":
			req.PreVars = parseKeyValues(blk.lines)

		case "assert":
			req.Assertions = parseAssertions(blk.lines)

		case "script:pre-request":
			req.Scripts.PreRequest = joinRawLines(blk.lines)

		case "script:post-response":
			req.Scripts.PostResponse = joinRawLines(blk.lines)

		case "tests":
			req.Scripts.Tests = joinRawLines(blk.lines)

		default:
			return nil, fmt.Errorf("%w: unknown request block %q", domain.ErrInvalidFormat, blk.name)
		}
	}

	return req, nil
}

// FormatRequest serializes a domain.Request into canonical, Git-friendly .ttyreq DSL.
func FormatRequest(req *domain.Request) string {
	var b strings.Builder

	meta := []domain.KeyValue{}
	if req.Name != "" {
		meta = append(meta, domain.KeyValue{Key: "name", Value: req.Name, Enabled: true})
	}
	if req.Description != "" {
		meta = append(meta, domain.KeyValue{Key: "description", Value: req.Description, Enabled: true})
	}
	if req.Seq > 0 {
		meta = append(meta, domain.KeyValue{Key: "seq", Value: strconv.Itoa(req.Seq), Enabled: true})
	}
	if len(req.Tags) > 0 {
		meta = append(meta, domain.KeyValue{Key: "tags", Value: strings.Join(req.Tags, ", "), Enabled: true})
	}
	writePlainKVBlock(&b, "meta", meta)

	method := req.Method
	if method == "" {
		method = domain.MethodGET
	}
	httpKVs := []domain.KeyValue{
		{Key: "method", Value: string(method), Enabled: true},
		{Key: "url", Value: req.URL, Enabled: true},
	}
	bodyType := req.Body.Type
	if bodyType == "" {
		bodyType = domain.BodyNone
	}
	if bodyType != domain.BodyNone {
		httpKVs = append(httpKVs, domain.KeyValue{Key: "body", Value: string(bodyType), Enabled: true})
	}
	authType := req.Auth.Type
	if authType == "" {
		authType = domain.AuthNone
	}
	if authType != domain.AuthNone {
		httpKVs = append(httpKVs, domain.KeyValue{Key: "auth", Value: string(authType), Enabled: true})
	}
	writePlainKVBlock(&b, "http", httpKVs)

	writeKVBlock(&b, "params:query", req.QueryParams)
	writeKVBlock(&b, "headers", req.Headers)

	writeAuthBlocks(&b, req.Auth)
	writeBodyBlocks(&b, req.Body)

	writeKVBlock(&b, "vars:pre-request", req.PreVars)

	if len(req.Assertions) > 0 {
		b.WriteString("assert {\n")
		for _, a := range req.Assertions {
			expr := strings.TrimSpace(a.Expression)
			if expr == "" {
				continue
			}
			b.WriteString("  ")
			if !a.Enabled {
				b.WriteByte('~')
			}
			b.WriteString(expr)
			b.WriteByte('\n')
		}
		b.WriteString("}\n\n")
	}

	writeRawBlock(&b, "script:pre-request", req.Scripts.PreRequest)
	writeRawBlock(&b, "script:post-response", req.Scripts.PostResponse)
	writeRawBlock(&b, "tests", req.Scripts.Tests)

	return strings.TrimRight(b.String(), "\n") + "\n"
}

func writeAuthBlocks(b *strings.Builder, auth domain.AuthConfig) {
	switch auth.Type {
	case "", domain.AuthNone:
		return
	case domain.AuthInherit:
		writePlainKVBlock(b, "auth", []domain.KeyValue{
			{Key: "type", Value: string(domain.AuthInherit), Enabled: true},
		})
	case domain.AuthBearer:
		writePlainKVBlock(b, "auth:bearer", []domain.KeyValue{
			{Key: "token", Value: auth.Bearer.Token, Enabled: true},
		})
	case domain.AuthBasic:
		writePlainKVBlock(b, "auth:basic", []domain.KeyValue{
			{Key: "username", Value: auth.Basic.Username, Enabled: true},
			{Key: "password", Value: auth.Basic.Password, Enabled: true},
		})
	case domain.AuthAPIKey:
		placement := auth.APIKey.Placement
		if placement == "" {
			placement = "header"
		}
		writePlainKVBlock(b, "auth:apikey", []domain.KeyValue{
			{Key: "key", Value: auth.APIKey.Key, Enabled: true},
			{Key: "value", Value: auth.APIKey.Value, Enabled: true},
			{Key: "placement", Value: placement, Enabled: true},
		})
	case domain.AuthOAuth2:
		grant := auth.OAuth2.GrantType
		if grant == "" {
			grant = "client_credentials"
		}
		prefix := auth.OAuth2.HeaderPrefix
		if prefix == "" {
			prefix = "Bearer"
		}
		kvs := []domain.KeyValue{
			{Key: "grant_type", Value: grant, Enabled: true},
			{Key: "token_url", Value: auth.OAuth2.TokenURL, Enabled: true},
			{Key: "client_id", Value: auth.OAuth2.ClientID, Enabled: true},
			{Key: "client_secret", Value: auth.OAuth2.ClientSecret, Enabled: true},
		}
		if auth.OAuth2.Scope != "" {
			kvs = append(kvs, domain.KeyValue{Key: "scope", Value: auth.OAuth2.Scope, Enabled: true})
		}
		if auth.OAuth2.Username != "" {
			kvs = append(kvs, domain.KeyValue{Key: "username", Value: auth.OAuth2.Username, Enabled: true})
		}
		if auth.OAuth2.Password != "" {
			kvs = append(kvs, domain.KeyValue{Key: "password", Value: auth.OAuth2.Password, Enabled: true})
		}
		kvs = append(kvs, domain.KeyValue{Key: "header_prefix", Value: prefix, Enabled: true})
		writePlainKVBlock(b, "auth:oauth2", kvs)
	}
}

func writeBodyBlocks(b *strings.Builder, body domain.BodyConfig) {
	switch body.Type {
	case "", domain.BodyNone:
		return
	case domain.BodyJSON:
		writeRawBlock(b, "body:json", body.Content)
	case domain.BodyXML:
		writeRawBlock(b, "body:xml", body.Content)
	case domain.BodyText:
		writeRawBlock(b, "body:text", body.Content)
	case domain.BodyGraphQL:
		writeRawBlock(b, "body:graphql", body.Content)
		writeRawBlock(b, "body:graphql:vars", body.GraphQLVars)
	case domain.BodyFormURLEncoded:
		writeKVBlock(b, "body:form-urlencoded", body.Form)
	case domain.BodyMultipart:
		writeKVBlock(b, "body:multipart", body.Multipart)
	}
}
