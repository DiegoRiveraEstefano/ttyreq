package httpclient

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

func TestExecuteMethodsAuthAndBodies(t *testing.T) {
	var oauthCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			oauthCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"tok-123","token_type":"Bearer","expires_in":3600}`))
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Echo-Auth", r.Header.Get("Authorization"))
			w.Header().Set("X-Echo-Key", r.Header.Get("X-API-Key"))
			_ = json.NewEncoder(w).Encode(map[string]any{
				"method":       r.Method,
				"query":        r.URL.RawQuery,
				"content_type": r.Header.Get("Content-Type"),
				"body":         string(body),
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(5 * time.Second)
	ctx := context.Background()

	// Bearer + JSON
	res, err := c.Execute(ctx, &domain.ResolvedRequest{
		Method:   domain.MethodPOST,
		URL:      srv.URL + "/echo",
		Query:    map[string]string{"a": "1"},
		BodyType: domain.BodyJSON,
		Body:     `{"hi":"there"}`,
		Auth:     domain.AuthConfig{Type: domain.AuthBearer, Bearer: domain.BearerAuth{Token: "b1"}},
	})
	if err != nil {
		t.Fatalf("bearer json: %v", err)
	}
	if res.StatusCode != 200 || res.Headers["X-Echo-Auth"][0] != "Bearer b1" {
		t.Fatalf("unexpected bearer response: %+v", res)
	}

	// Basic auth
	res, err = c.Execute(ctx, &domain.ResolvedRequest{
		Method: domain.MethodGET,
		URL:    srv.URL + "/echo",
		Auth:   domain.AuthConfig{Type: domain.AuthBasic, Basic: domain.BasicAuth{Username: "u", Password: "p"}},
	})
	if err != nil || !strings.HasPrefix(res.Headers["X-Echo-Auth"][0], "Basic ") {
		t.Fatalf("unexpected basic response: %+v, err=%v", res, err)
	}

	// API Key in query + form body
	res, err = c.Execute(ctx, &domain.ResolvedRequest{
		Method:   domain.MethodPOST,
		URL:      srv.URL + "/echo",
		BodyType: domain.BodyFormURLEncoded,
		Form:     []domain.KeyValue{{Key: "k", Value: "v", Enabled: true}},
		Auth:     domain.AuthConfig{Type: domain.AuthAPIKey, APIKey: domain.APIKeyAuth{Key: "api_key", Value: "xyz", Placement: "query"}},
	})
	if err != nil || !strings.Contains(string(res.Body), "api_key=xyz") || !strings.Contains(string(res.Body), "k=v") {
		t.Fatalf("unexpected apikey/form response: body=%s err=%v", string(res.Body), err)
	}

	// Multipart with file upload
	tmpFile := filepath.Join(t.TempDir(), "hello.txt")
	if err := os.WriteFile(tmpFile, []byte("file-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = c.Execute(ctx, &domain.ResolvedRequest{
		Method:   domain.MethodPUT,
		URL:      srv.URL + "/echo",
		BodyType: domain.BodyMultipart,
		Multipart: []domain.KeyValue{
			{Key: "note", Value: "abc", Enabled: true},
			{Key: "upload", Value: "@file:" + tmpFile, Enabled: true},
		},
	})
	if err != nil || !strings.Contains(string(res.Body), "file-bytes") {
		t.Fatalf("unexpected multipart response: body=%s err=%v", string(res.Body), err)
	}

	// OAuth2 token acquisition + caching across 2 calls.
	oauthCfg := domain.AuthConfig{
		Type: domain.AuthOAuth2,
		OAuth2: domain.OAuth2Auth{
			GrantType:    "client_credentials",
			TokenURL:     srv.URL + "/token",
			ClientID:     "cid",
			ClientSecret: "csec",
			HeaderPrefix: "Bearer",
		},
	}
	for i := 0; i < 2; i++ {
		res, err = c.Execute(ctx, &domain.ResolvedRequest{
			Method: domain.MethodGET,
			URL:    srv.URL + "/echo",
			Auth:   oauthCfg,
		})
		if err != nil || res.Headers["X-Echo-Auth"][0] != "Bearer tok-123" {
			t.Fatalf("oauth2 call %d failed: %+v, err=%v", i, res, err)
		}
	}
	if oauthCalls.Load() != 1 {
		t.Fatalf("expected OAuth2 token cached (1 call), got %d", oauthCalls.Load())
	}
}
