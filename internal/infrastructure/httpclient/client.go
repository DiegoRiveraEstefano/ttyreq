package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

// Client implements domain.HTTPExecutor over net/http.
type Client struct {
	httpClient *http.Client
	oauthCache *oauth2TokenCache
}

// NewClient constructs an HTTP executor with a sensible default timeout.
func NewClient(timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		httpClient: &http.Client{Timeout: timeout},
		oauthCache: newOAuth2TokenCache(),
	}
}

// Execute sends the resolved HTTP request and returns a structured domain.Response.
func (c *Client) Execute(ctx context.Context, req *domain.ResolvedRequest) (*domain.Response, error) {
	if strings.TrimSpace(req.URL) == "" {
		return nil, fmt.Errorf("%w: request URL is empty", domain.ErrValidation)
	}

	parsedURL, err := url.Parse(req.URL)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid URL %q: %v", domain.ErrValidation, req.URL, err)
	}
	if parsedURL.Scheme == "" {
		return nil, fmt.Errorf("%w: URL %q must include scheme (http:// or https://)", domain.ErrValidation, req.URL)
	}

	q := parsedURL.Query()
	for k, v := range req.Query {
		q.Set(k, v)
	}

	// API Key in query must be applied before encoding RawQuery.
	if req.Auth.Type == domain.AuthAPIKey && strings.EqualFold(req.Auth.APIKey.Placement, "query") && req.Auth.APIKey.Key != "" {
		q.Set(req.Auth.APIKey.Key, req.Auth.APIKey.Value)
	}
	parsedURL.RawQuery = q.Encode()

	bodyReader, contentType, err := buildBody(req)
	if err != nil {
		return nil, err
	}

	method := string(req.Method)
	if method == "" {
		method = http.MethodGet
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, err
	}

	for k, v := range req.Headers {
		if k != "" {
			httpReq.Header.Set(k, v)
		}
	}
	if contentType != "" && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", contentType)
	}

	if err := c.applyAuth(ctx, httpReq, req.Auth); err != nil {
		return nil, err
	}

	start := time.Now()
	resp, err := c.httpClient.Do(httpReq)
	duration := time.Since(start)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	headers := make(map[string][]string, len(resp.Header))
	for k, v := range resp.Header {
		headers[k] = append([]string(nil), v...)
	}

	return &domain.Response{
		StatusCode:  resp.StatusCode,
		Status:      resp.Status,
		Proto:       resp.Proto,
		Headers:     headers,
		Body:        respBody,
		ContentType: resp.Header.Get("Content-Type"),
		Duration:    duration,
		SizeBytes:   int64(len(respBody)),
		Timestamp:   time.Now(),
	}, nil
}

func (c *Client) applyAuth(ctx context.Context, httpReq *http.Request, auth domain.AuthConfig) error {
	switch auth.Type {
	case "", domain.AuthNone, domain.AuthInherit:
		return nil
	case domain.AuthBearer:
		if auth.Bearer.Token != "" {
			httpReq.Header.Set("Authorization", "Bearer "+auth.Bearer.Token)
		}
	case domain.AuthBasic:
		httpReq.SetBasicAuth(auth.Basic.Username, auth.Basic.Password)
	case domain.AuthAPIKey:
		if !strings.EqualFold(auth.APIKey.Placement, "query") && auth.APIKey.Key != "" {
			httpReq.Header.Set(auth.APIKey.Key, auth.APIKey.Value)
		}
	case domain.AuthOAuth2:
		tok, prefix, err := c.oauthCache.getToken(ctx, c.httpClient, auth.OAuth2)
		if err != nil {
			return err
		}
		httpReq.Header.Set("Authorization", prefix+" "+tok)
	}
	return nil
}

func buildBody(req *domain.ResolvedRequest) (io.Reader, string, error) {
	switch req.BodyType {
	case "", domain.BodyNone:
		if req.Body != "" {
			return strings.NewReader(req.Body), "", nil
		}
		return nil, "", nil
	case domain.BodyJSON:
		return strings.NewReader(req.Body), "application/json", nil
	case domain.BodyXML:
		return strings.NewReader(req.Body), "application/xml", nil
	case domain.BodyText:
		return strings.NewReader(req.Body), "text/plain; charset=utf-8", nil
	case domain.BodyGraphQL:
		payload := map[string]any{"query": req.Body}
		if strings.TrimSpace(req.GraphQLVars) != "" {
			var vars any
			if err := json.Unmarshal([]byte(req.GraphQLVars), &vars); err != nil {
				return nil, "", fmt.Errorf("%w: invalid graphql variables JSON: %v", domain.ErrValidation, err)
			}
			payload["variables"] = vars
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, "", err
		}
		return bytes.NewReader(data), "application/json", nil
	case domain.BodyFormURLEncoded:
		form := url.Values{}
		for _, kv := range req.Form {
			if kv.Enabled && kv.Key != "" {
				form.Add(kv.Key, kv.Value)
			}
		}
		return strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", nil
	case domain.BodyMultipart:
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, kv := range req.Multipart {
			if !kv.Enabled || kv.Key == "" {
				continue
			}
			if strings.HasPrefix(kv.Value, "@file:") {
				filePath := strings.TrimPrefix(kv.Value, "@file:")
				f, err := os.Open(filePath)
				if err != nil {
					return nil, "", fmt.Errorf("open multipart file %q: %w", filePath, err)
				}
				part, err := w.CreateFormFile(kv.Key, filepath.Base(filePath))
				if err != nil {
					_ = f.Close()
					return nil, "", err
				}
				if _, err := io.Copy(part, f); err != nil {
					_ = f.Close()
					return nil, "", err
				}
				_ = f.Close()
			} else {
				if err := w.WriteField(kv.Key, kv.Value); err != nil {
					return nil, "", err
				}
			}
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return &buf, w.FormDataContentType(), nil
	default:
		return strings.NewReader(req.Body), "", nil
	}
}
