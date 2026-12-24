package kong

import (
	"bytes"
	"context"
	"encoding/base64"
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

// APIError is a non-2xx response from the Kong Admin API.
type APIError struct {
	Method string
	Path   string
	Status int
	Body   string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("kong %s %s: status %d: %s", e.Method, e.Path, e.Status, e.Body)
}

// NotFound reports whether err is a Kong Admin API 404.
func NotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound
}

// Auth holds optional Kong Admin API credentials. Empty fields keep local unauthenticated Kong working.
type Auth struct {
	Token        string
	Username     string
	Password     string
	APIKey       string
	APIKeyHeader string
}

func (a Auth) secrets() []string {
	out := make([]string, 0, 4)
	for _, value := range []string{a.Token, a.Password, a.APIKey} {
		if value != "" {
			out = append(out, value)
		}
	}
	if a.Username != "" && a.Password != "" {
		out = append(out, base64.StdEncoding.EncodeToString([]byte(a.Username+":"+a.Password)))
	}
	return out
}

// Retryable reports whether the status is worth another attempt.
func (e *APIError) Retryable() bool {
	switch e.Status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

const maxKongResponseBytes = 1 << 20

// Client talks to Kong only through the Admin API.
type Client struct {
	mu         sync.RWMutex
	baseURL    string
	httpClient *http.Client
	retries    int
	backoff    time.Duration
	auth       Auth
}

func NewClient(baseURL string) *Client {
	return NewAuthenticatedClient(baseURL, Auth{})
}

func NewAuthenticatedClient(baseURL string, auth Auth) *Client {
	if auth.APIKeyHeader == "" {
		auth.APIKeyHeader = "apikey"
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 10 * time.Second},
		retries:    3,
		backoff:    100 * time.Millisecond,
		auth:       auth,
	}
}

// Configure replaces the Admin URL and credentials used by later requests.
func (c *Client) Configure(baseURL string, auth Auth) {
	if c == nil {
		return
	}
	if auth.APIKeyHeader == "" {
		auth.APIKeyHeader = "apikey"
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.baseURL = strings.TrimRight(baseURL, "/")
	c.auth = auth
}

// Endpoint returns the current Admin URL and credentials.
func (c *Client) Endpoint() (string, Auth) {
	if c == nil {
		return "", Auth{}
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.baseURL, c.auth
}

type Ref struct {
	ID string `json:"id"`
}

type Service struct {
	ID             string   `json:"id,omitempty"`
	Name           string   `json:"name,omitempty"`
	Protocol       string   `json:"protocol,omitempty"`
	Host           string   `json:"host,omitempty"`
	Port           int      `json:"port,omitempty"`
	Path           string   `json:"path,omitempty"`
	ConnectTimeout int      `json:"connect_timeout,omitempty"`
	ReadTimeout    int      `json:"read_timeout,omitempty"`
	WriteTimeout   int      `json:"write_timeout,omitempty"`
	Retries        int      `json:"retries,omitempty"`
	Tags           []string `json:"tags,omitempty"`
}

type Route struct {
	ID        string   `json:"id,omitempty"`
	Name      string   `json:"name,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Methods   []string `json:"methods,omitempty"`
	StripPath *bool    `json:"strip_path,omitempty"`
	Service   *Ref     `json:"service,omitempty"`
	Tags      []string `json:"tags,omitempty"`
}

type Plugin struct {
	ID       string         `json:"id,omitempty"`
	Name     string         `json:"name"`
	Config   map[string]any `json:"config,omitempty"`
	Enabled  *bool          `json:"enabled,omitempty"`
	Service  *Ref           `json:"service,omitempty"`
	Route    *Ref           `json:"route,omitempty"`
	Consumer *Ref           `json:"consumer,omitempty"`
	Tags     []string       `json:"tags,omitempty"`
}

type Consumer struct {
	ID       string   `json:"id,omitempty"`
	Username string   `json:"username,omitempty"`
	CustomID string   `json:"custom_id,omitempty"`
	Tags     []string `json:"tags,omitempty"`
}

type KeyAuth struct {
	ID  string `json:"id,omitempty"`
	Key string `json:"key,omitempty"`
}

type JWTCredential struct {
	ID        string `json:"id,omitempty"`
	Key       string `json:"key,omitempty"`
	Secret    string `json:"secret,omitempty"`
	Algorithm string `json:"algorithm,omitempty"`
}

// ACLGroup is a Kong OSS consumer ACL membership.
type ACLGroup struct {
	ID    string `json:"id,omitempty"`
	Group string `json:"group,omitempty"`
}

// Upstream is a Kong load-balancer Upstream.
type Upstream struct {
	ID               string        `json:"id,omitempty"`
	Name             string        `json:"name,omitempty"`
	Algorithm        string        `json:"algorithm,omitempty"`
	Slots            int           `json:"slots,omitempty"`
	HashOn           string        `json:"hash_on,omitempty"`
	HashOnHeader     string        `json:"hash_on_header,omitempty"`
	HashFallback     string        `json:"hash_fallback,omitempty"`
	HashOnCookie     string        `json:"hash_on_cookie,omitempty"`
	HashOnCookiePath string        `json:"hash_on_cookie_path,omitempty"`
	HostHeader       string        `json:"host_header,omitempty"`
	Healthchecks     *Healthchecks `json:"healthchecks,omitempty"`
	Tags             []string      `json:"tags,omitempty"`
}

// Healthchecks is the Kong Upstream healthchecks record.
type Healthchecks struct {
	Active    *ActiveHealthcheck  `json:"active,omitempty"`
	Passive   *PassiveHealthcheck `json:"passive,omitempty"`
	Threshold float64             `json:"threshold,omitempty"`
}

// ActiveHealthcheck is Kong's active probe configuration.
type ActiveHealthcheck struct {
	Type                   string                `json:"type,omitempty"`
	Timeout                int                   `json:"timeout,omitempty"`
	Concurrency            int                   `json:"concurrency,omitempty"`
	HTTPPath               string                `json:"http_path,omitempty"`
	HTTPSVerifyCertificate *bool                 `json:"https_verify_certificate,omitempty"`
	Healthy                ActiveHealthThreshold `json:"healthy"`
	Unhealthy              ActiveHealthThreshold `json:"unhealthy"`
}

// PassiveHealthcheck is Kong's passive circuit-breaker configuration.
type PassiveHealthcheck struct {
	Type      string                 `json:"type,omitempty"`
	Healthy   PassiveHealthThreshold `json:"healthy"`
	Unhealthy PassiveHealthThreshold `json:"unhealthy"`
}

// ActiveHealthThreshold holds Kong active healthy/unhealthy counters.
type ActiveHealthThreshold struct {
	Interval     int   `json:"interval"`
	Successes    int   `json:"successes,omitempty"`
	HTTPFailures int   `json:"http_failures,omitempty"`
	TCPFailures  int   `json:"tcp_failures,omitempty"`
	Timeouts     int   `json:"timeouts,omitempty"`
	HTTPStatuses []int `json:"http_statuses,omitempty"`
}

// PassiveHealthThreshold holds Kong passive healthy/unhealthy counters.
type PassiveHealthThreshold struct {
	Successes    int   `json:"successes,omitempty"`
	HTTPFailures int   `json:"http_failures,omitempty"`
	TCPFailures  int   `json:"tcp_failures,omitempty"`
	Timeouts     int   `json:"timeouts,omitempty"`
	HTTPStatuses []int `json:"http_statuses,omitempty"`
}

// UpstreamHealth is one row from GET /upstreams/{id}/health.
type UpstreamHealth struct {
	ID       string `json:"id"`
	Target   string `json:"target"`
	Weight   int    `json:"weight"`
	Health   string `json:"health"`
	Upstream *Ref   `json:"upstream,omitempty"`
}

// Target is one backend address on a Kong Upstream.
type Target struct {
	ID       string   `json:"id,omitempty"`
	Target   string   `json:"target,omitempty"`
	Weight   int      `json:"weight,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Upstream *Ref     `json:"upstream,omitempty"`
}

type Status struct {
	Database struct {
		Reachable bool `json:"reachable"`
	} `json:"database"`
}

type listPage[T any] struct {
	Data []T    `json:"data"`
	Next string `json:"next"`
}

func (c *Client) ListServices(ctx context.Context) ([]Service, error) {
	return listAll[Service](c, ctx, "/services")
}

func (c *Client) ListRoutes(ctx context.Context) ([]Route, error) {
	return listAll[Route](c, ctx, "/routes")
}

func (c *Client) ListPlugins(ctx context.Context) ([]Plugin, error) {
	return listAll[Plugin](c, ctx, "/plugins")
}

func (c *Client) ListUpstreams(ctx context.Context) ([]Upstream, error) {
	return listAll[Upstream](c, ctx, "/upstreams")
}

func (c *Client) ListTargets(ctx context.Context, upstreamID string) ([]Target, error) {
	return listAll[Target](c, ctx, "/upstreams/"+url.PathEscape(upstreamID)+"/targets")
}

func (c *Client) ListUpstreamHealth(ctx context.Context, upstreamID string) ([]UpstreamHealth, error) {
	return listAll[UpstreamHealth](c, ctx, "/upstreams/"+url.PathEscape(upstreamID)+"/health")
}

func listAll[T any](c *Client, ctx context.Context, path string) ([]T, error) {
	out := make([]T, 0)
	next := path + "?size=100"
	seen := map[string]bool{}
	for next != "" {
		if seen[next] {
			return nil, fmt.Errorf("kong list %s repeated page %s", path, next)
		}
		seen[next] = true
		var page listPage[T]
		if err := c.do(ctx, http.MethodGet, next, nil, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Data...)
		if len(page.Data) == 0 {
			break
		}
		next = kongNextPath(page.Next)
	}
	return out, nil
}

func kongNextPath(next string) string {
	next = strings.TrimSpace(next)
	if next == "" {
		return ""
	}
	if strings.HasPrefix(next, "http://") || strings.HasPrefix(next, "https://") {
		parsed, err := url.Parse(next)
		if err != nil {
			return ""
		}
		if parsed.RawQuery != "" {
			return parsed.Path + "?" + parsed.RawQuery
		}
		return parsed.Path
	}
	if strings.HasPrefix(next, "/") {
		return next
	}
	return "/" + next
}

func (c *Client) GetService(ctx context.Context, id string) (*Service, error) {
	var out Service
	if err := c.do(ctx, http.MethodGet, "/services/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateService(ctx context.Context, body Service) (*Service, error) {
	var out Service
	if err := c.do(ctx, http.MethodPost, "/services", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateService(ctx context.Context, id string, body Service) (*Service, error) {
	var out Service
	if err := c.do(ctx, http.MethodPatch, "/services/"+url.PathEscape(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteService(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/services/"+url.PathEscape(id), nil, nil)
}

func (c *Client) GetRoute(ctx context.Context, id string) (*Route, error) {
	var out Route
	if err := c.do(ctx, http.MethodGet, "/routes/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateRoute(ctx context.Context, serviceID string, body Route) (*Route, error) {
	var out Route
	path := "/services/" + url.PathEscape(serviceID) + "/routes"
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateRoute(ctx context.Context, id string, body Route) (*Route, error) {
	var out Route
	if err := c.do(ctx, http.MethodPatch, "/routes/"+url.PathEscape(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteRoute(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/routes/"+url.PathEscape(id), nil, nil)
}

func (c *Client) GetPlugin(ctx context.Context, id string) (*Plugin, error) {
	var out Plugin
	if err := c.do(ctx, http.MethodGet, "/plugins/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreatePlugin(ctx context.Context, body Plugin) (*Plugin, error) {
	var out Plugin
	if err := c.do(ctx, http.MethodPost, "/plugins", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdatePlugin(ctx context.Context, id string, body Plugin) (*Plugin, error) {
	var out Plugin
	if err := c.do(ctx, http.MethodPatch, "/plugins/"+url.PathEscape(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeletePlugin(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/plugins/"+url.PathEscape(id), nil, nil)
}

func (c *Client) GetUpstream(ctx context.Context, id string) (*Upstream, error) {
	var out Upstream
	if err := c.do(ctx, http.MethodGet, "/upstreams/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateUpstream(ctx context.Context, body Upstream) (*Upstream, error) {
	var out Upstream
	if err := c.do(ctx, http.MethodPost, "/upstreams", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) UpdateUpstream(ctx context.Context, id string, body Upstream) (*Upstream, error) {
	var out Upstream
	if err := c.do(ctx, http.MethodPatch, "/upstreams/"+url.PathEscape(id), body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteUpstream(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/upstreams/"+url.PathEscape(id), nil, nil)
}

func (c *Client) GetTarget(ctx context.Context, upstreamID, targetID string) (*Target, error) {
	var out Target
	path := "/upstreams/" + url.PathEscape(upstreamID) + "/targets/" + url.PathEscape(targetID)
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateTarget(ctx context.Context, upstreamID string, body Target) (*Target, error) {
	var out Target
	path := "/upstreams/" + url.PathEscape(upstreamID) + "/targets"
	if err := c.do(ctx, http.MethodPost, path, body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteTarget(ctx context.Context, upstreamID, targetID string) error {
	path := "/upstreams/" + url.PathEscape(upstreamID) + "/targets/" + url.PathEscape(targetID)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) CreateConsumer(ctx context.Context, username, customID string) (*Consumer, error) {
	return c.CreateConsumerTagged(ctx, username, customID, nil)
}

func (c *Client) CreateConsumerTagged(ctx context.Context, username, customID string, tags []string) (*Consumer, error) {
	var out Consumer
	body := Consumer{Username: username, CustomID: customID, Tags: tags}
	if err := c.do(ctx, http.MethodPost, "/consumers", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) GetConsumer(ctx context.Context, usernameOrID string) (*Consumer, error) {
	var out Consumer
	if err := c.do(ctx, http.MethodGet, "/consumers/"+url.PathEscape(usernameOrID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteConsumer(ctx context.Context, usernameOrID string) error {
	return c.do(ctx, http.MethodDelete, "/consumers/"+url.PathEscape(usernameOrID), nil, nil)
}

func (c *Client) CreateKeyAuth(ctx context.Context, consumer, key string) (*KeyAuth, error) {
	var out KeyAuth
	path := "/consumers/" + url.PathEscape(consumer) + "/key-auth"
	if err := c.do(ctx, http.MethodPost, path, KeyAuth{Key: key}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteKeyAuth(ctx context.Context, consumer, idOrKey string) error {
	path := "/consumers/" + url.PathEscape(consumer) + "/key-auth/" + url.PathEscape(idOrKey)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) CreateJWT(ctx context.Context, consumer string, cred JWTCredential) (*JWTCredential, error) {
	var out JWTCredential
	path := "/consumers/" + url.PathEscape(consumer) + "/jwt"
	if err := c.do(ctx, http.MethodPost, path, cred, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteJWT(ctx context.Context, consumer, id string) error {
	path := "/consumers/" + url.PathEscape(consumer) + "/jwt/" + url.PathEscape(id)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) ListConsumerACLs(ctx context.Context, consumer string) ([]ACLGroup, error) {
	return listAll[ACLGroup](c, ctx, "/consumers/"+url.PathEscape(consumer)+"/acls")
}

func (c *Client) CreateConsumerACL(ctx context.Context, consumer, group string) (*ACLGroup, error) {
	var out ACLGroup
	path := "/consumers/" + url.PathEscape(consumer) + "/acls"
	if err := c.do(ctx, http.MethodPost, path, ACLGroup{Group: group}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) DeleteConsumerACL(ctx context.Context, consumer, idOrGroup string) error {
	path := "/consumers/" + url.PathEscape(consumer) + "/acls/" + url.PathEscape(idOrGroup)
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

func (c *Client) Status(ctx context.Context) (*Status, error) {
	var out Status
	if err := c.do(ctx, http.MethodGet, "/status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Healthy(ctx context.Context) error {
	status, err := c.Status(ctx)
	if err != nil {
		return err
	}
	if !status.Database.Reachable {
		return errors.New("kong database unreachable")
	}
	return nil
}

func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var payload []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = encoded
	}
	attempts := c.retries
	if attempts < 1 {
		attempts = 1
	}
	if !idempotentMethod(method) {
		attempts = 1
	}
	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			delay := c.backoff * time.Duration(1<<uint(attempt-1))
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
		err := c.doOnce(ctx, method, path, payload, out)
		if err == nil {
			return nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !idempotentMethod(method) {
			return err
		}
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			if apiErr.Retryable() {
				continue
			}
			return err
		}
	}
	return lastErr
}

func idempotentMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	default:
		return false
	}
}

func (c *Client) doOnce(ctx context.Context, method, path string, payload []byte, out any) (err error) {
	var reader io.Reader
	if len(payload) > 0 {
		reader = bytes.NewReader(payload)
	}
	baseURL, auth := c.Endpoint()
	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if len(payload) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	applyAuth(req, auth)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("kong request failed: %s", redactSecrets(err.Error(), auth))
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil && err == nil {
			err = closeErr
		}
	}()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxKongResponseBytes+1))
	if err != nil {
		return err
	}
	if len(respBody) > maxKongResponseBytes {
		return fmt.Errorf("kong response body exceeds %d bytes", maxKongResponseBytes)
	}
	if resp.StatusCode >= 300 {
		if method == http.MethodDelete && resp.StatusCode == http.StatusNotFound {
			return nil
		}
		return &APIError{Method: method, Path: path, Status: resp.StatusCode, Body: redactSecrets(string(respBody), auth)}
	}
	if out == nil || len(bytes.TrimSpace(respBody)) == 0 {
		return nil
	}
	if err := json.Unmarshal(respBody, out); err != nil {
		return fmt.Errorf("decode kong response: %w", err)
	}
	return nil
}

func applyAuth(req *http.Request, auth Auth) {
	if auth.Token != "" {
		req.Header.Set("Authorization", "Bearer "+auth.Token)
	} else if auth.Username != "" && auth.Password != "" {
		req.SetBasicAuth(auth.Username, auth.Password)
	}
	if auth.APIKey != "" {
		header := auth.APIKeyHeader
		if header == "" {
			header = "apikey"
		}
		req.Header.Set(header, auth.APIKey)
	}
}

func redactSecrets(value string, auth Auth) string {
	if value == "" {
		return value
	}
	out := value
	for _, secret := range auth.secrets() {
		if secret == "" {
			continue
		}
		out = strings.ReplaceAll(out, secret, "[redacted]")
	}
	return out
}
