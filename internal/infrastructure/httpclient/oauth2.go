package httpclient

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/DiegoRiveraEstefano/ttyreq/internal/domain"
)

type cachedToken struct {
	accessToken string
	tokenType   string
	expiresAt   time.Time
}

type oauth2TokenCache struct {
	mu     sync.Mutex
	tokens map[string]cachedToken
}

func newOAuth2TokenCache() *oauth2TokenCache {
	return &oauth2TokenCache{
		tokens: make(map[string]cachedToken),
	}
}

func (c *oauth2TokenCache) key(cfg domain.OAuth2Auth) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s", cfg.TokenURL, cfg.GrantType, cfg.ClientID, cfg.Scope, cfg.Username)
}

func (c *oauth2TokenCache) getToken(ctx context.Context, client *http.Client, cfg domain.OAuth2Auth) (token, prefix string, err error) {
	prefix = cfg.HeaderPrefix
	if prefix == "" {
		prefix = "Bearer"
	}

	k := c.key(cfg)
	c.mu.Lock()
	if cached, ok := c.tokens[k]; ok && time.Now().Add(30*time.Second).Before(cached.expiresAt) {
		c.mu.Unlock()
		return cached.accessToken, prefix, nil
	}
	c.mu.Unlock()

	if cfg.TokenURL == "" {
		return "", "", fmt.Errorf("%w: oauth2 token_url is required", domain.ErrValidation)
	}

	form := url.Values{}
	grant := cfg.GrantType
	if grant == "" {
		grant = "client_credentials"
	}
	form.Set("grant_type", grant)
	if cfg.ClientID != "" {
		form.Set("client_id", cfg.ClientID)
	}
	if cfg.ClientSecret != "" {
		form.Set("client_secret", cfg.ClientSecret)
	}
	if cfg.Scope != "" {
		form.Set("scope", cfg.Scope)
	}
	if grant == "password" {
		if cfg.Username != "" {
			form.Set("username", cfg.Username)
		}
		if cfg.Password != "" {
			form.Set("password", cfg.Password)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("oauth2 token request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("oauth2 token endpoint returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", fmt.Errorf("invalid oauth2 token response: %w", err)
	}
	if parsed.AccessToken == "" {
		return "", "", fmt.Errorf("oauth2 response missing access_token")
	}

	expiresIn := parsed.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	c.mu.Lock()
	c.tokens[k] = cachedToken{
		accessToken: parsed.AccessToken,
		tokenType:   parsed.TokenType,
		expiresAt:   time.Now().Add(time.Duration(expiresIn) * time.Second),
	}
	c.mu.Unlock()
	return parsed.AccessToken, prefix, nil
}
