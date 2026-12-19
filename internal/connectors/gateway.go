package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	ErrGatewayDisabled = errors.New("connector is not approved and enabled")
	ErrUnsafeTarget    = errors.New("connector target must be a relative path on the configured HTTPS host")
)

type ProviderConfig struct {
	Name         string
	BaseURL      string
	TokenURL     string
	ClientID     string
	ClientSecret string
	Enabled      bool
	Approved     bool
	HTTPClient   *http.Client
}
type GatewayResponse struct {
	StatusCode int
	Body       []byte
}
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}
type tokenCache struct {
	value   string
	expires time.Time
}
type Gateway struct {
	cfg      ProviderConfig
	base     *url.URL
	tokenURL *url.URL
	client   *http.Client
	mu       sync.Mutex
	cached   tokenCache
}

func NewGateway(cfg ProviderConfig) (*Gateway, error) {
	if strings.TrimSpace(cfg.Name) == "" || cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("provider identity and OAuth credentials are required")
	}
	base, err := url.ParseRequestURI(cfg.BaseURL)
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("provider base URL must be HTTPS and contain no query or fragment")
	}
	token, err := url.ParseRequestURI(cfg.TokenURL)
	if err != nil || token.Scheme != "https" || token.Host == "" || token.User != nil || token.Fragment != "" {
		return nil, errors.New("provider token URL must be HTTPS and contain no fragment")
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/"
	client := &http.Client{Timeout: 10 * time.Second}
	if cfg.HTTPClient != nil {
		clone := *cfg.HTTPClient
		client = &clone
	}
	// Provider redirects are never followed: a redirect could otherwise turn a trusted
	// connector request into an unreviewed destination or credential-forwarding path.
	client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	// Treat BaseURL as a directory prefix, whether or not its configured path ends in '/'.
	if !strings.HasSuffix(base.Path, "/") {
		base.Path += "/"
	}
	return &Gateway{cfg: cfg, base: base, tokenURL: token, client: client}, nil
}

func (g *Gateway) Do(ctx context.Context, method, path, requestID, idempotencyKey string, body []byte) (GatewayResponse, error) {
	if !g.cfg.Enabled || !g.cfg.Approved {
		return GatewayResponse{}, ErrGatewayDisabled
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return GatewayResponse{}, errors.New("unsupported connector HTTP method")
	}
	if len(body) > 1<<20 {
		return GatewayResponse{}, errors.New("connector request body exceeds 1 MiB")
	}
	rel, err := url.ParseRequestURI(path)
	if err != nil || rel.IsAbs() || rel.Host != "" || rel.User != nil || rel.Fragment != "" || !strings.HasPrefix(rel.Path, "/") || strings.HasPrefix(rel.Path, "//") || strings.Contains(rel.Path, "\\") || strings.Contains(rel.Path, "..") || strings.Contains(path, "\\") {
		return GatewayResponse{}, ErrUnsafeTarget
	}
	target := g.base.ResolveReference(&url.URL{Path: strings.TrimPrefix(rel.Path, "/"), RawQuery: rel.RawQuery})
	if target.Scheme != "https" || !strings.EqualFold(target.Host, g.base.Host) {
		return GatewayResponse{}, ErrUnsafeTarget
	}
	token, err := g.accessToken(ctx)
	if err != nil {
		return GatewayResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), bytes.NewReader(body))
	if err != nil {
		return GatewayResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Request-ID", requestID)
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return GatewayResponse{}, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil {
		return GatewayResponse{}, err
	}
	if len(data) > 2<<20 {
		return GatewayResponse{}, errors.New("connector response exceeds 2 MiB")
	}
	result := GatewayResponse{StatusCode: resp.StatusCode, Body: data}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return result, fmt.Errorf("provider %s returned HTTP %d", g.cfg.Name, resp.StatusCode)
	}
	return result, nil
}

func (g *Gateway) accessToken(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cached.value != "" && time.Now().Add(30*time.Second).Before(g.cached.expires) {
		return g.cached.value, nil
	}
	form := url.Values{"grant_type": {"client_credentials"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(g.cfg.ClientID, g.cfg.ClientSecret)
	resp, err := g.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("provider %s OAuth token endpoint returned HTTP %d", g.cfg.Name, resp.StatusCode)
	}
	var token tokenResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&token); err != nil {
		return "", err
	}
	if token.AccessToken == "" || !strings.EqualFold(token.TokenType, "Bearer") {
		return "", errors.New("provider returned an invalid bearer token response")
	}
	ttl := time.Duration(token.ExpiresIn) * time.Second
	if ttl <= 0 || ttl > 24*time.Hour {
		ttl = 5 * time.Minute
	}
	g.cached = tokenCache{value: token.AccessToken, expires: time.Now().Add(ttl)}
	return token.AccessToken, nil
}
