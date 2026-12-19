package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const debugBodyLimit = 64 * 1024
const debugPreviewLimit = 4096

type DebugRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Query   string            `json:"query"`
	Headers map[string]string `json:"headers"`
	APIKey  string            `json:"api_key"`
	Body    string            `json:"body"`
}

type MatchedRoute struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	ServiceID   string   `json:"service_id"`
	Paths       []string `json:"paths"`
	Methods     []string `json:"methods"`
	Environment string   `json:"environment"`
}

type DebugResult struct {
	URL          string              `json:"url"`
	StatusCode   int                 `json:"status_code"`
	LatencyMs    int64               `json:"latency_ms"`
	Headers      map[string][]string `json:"headers"`
	BodyPreview  string              `json:"body_preview"`
	Truncated    bool                `json:"truncated"`
	MatchedRoute *MatchedRoute       `json:"matched_route"`
}

type debugRoutes interface {
	List(ctx context.Context, tenantID, env string) ([]model.Route, error)
}

type DebugService struct {
	proxy  *url.URL
	routes debugRoutes
	client *http.Client
}

func NewDebugService(proxyURL string, routes debugRoutes) (*DebugService, error) {
	parsed, err := url.Parse(strings.TrimSpace(proxyURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("%w: kong proxy url is required", ErrInvalid)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w: kong proxy url must be http or https", ErrInvalid)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	base := *parsed
	client := &http.Client{Timeout: 10 * time.Second}
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !sameProxy(req.URL, &base) {
			return fmt.Errorf("%w: redirect left the kong proxy", ErrInvalid)
		}
		if len(via) >= 2 {
			return fmt.Errorf("%w: too many redirects", ErrInvalid)
		}
		return nil
	}
	return &DebugService{proxy: parsed, routes: routes, client: client}, nil
}

func (s *DebugService) Send(ctx context.Context, tenantID string, req DebugRequest) (*DebugResult, error) {
	if tenantID == "" {
		return nil, fmt.Errorf("%w: tenant_id is required", ErrInvalid)
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
	default:
		return nil, fmt.Errorf("%w: unsupported method", ErrInvalid)
	}
	if len(req.Body) > debugBodyLimit {
		return nil, fmt.Errorf("%w: body is too large", ErrInvalid)
	}
	target, err := proxyTarget(s.proxy, req.Path, req.Query)
	if err != nil {
		return nil, err
	}
	matched, err := s.match(ctx, tenantID, method, target.Path)
	if err != nil {
		return nil, err
	}
	if matched == nil {
		return nil, fmt.Errorf("%w: path does not match a route in this tenant", ErrForbidden)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, target.String(), strings.NewReader(req.Body))
	if err != nil {
		return nil, err
	}
	for key, value := range req.Headers {
		if !allowedDebugHeader(key) {
			continue
		}
		httpReq.Header.Set(key, value)
	}
	if strings.TrimSpace(req.APIKey) != "" && httpReq.Header.Get("apikey") == "" {
		httpReq.Header.Set("apikey", req.APIKey)
	}
	if req.Body != "" && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	started := time.Now()
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	preview, truncated, err := readPreview(resp.Body)
	if err != nil {
		return nil, err
	}
	headers := map[string][]string{}
	for key, values := range resp.Header {
		copied := make([]string, len(values))
		copy(copied, values)
		headers[key] = copied
	}
	return &DebugResult{
		URL:          target.String(),
		StatusCode:   resp.StatusCode,
		LatencyMs:    time.Since(started).Milliseconds(),
		Headers:      headers,
		BodyPreview:  preview,
		Truncated:    truncated,
		MatchedRoute: matched,
	}, nil
}

func (s *DebugService) match(ctx context.Context, tenantID, method, path string) (*MatchedRoute, error) {
	if s.routes == nil {
		return nil, nil
	}
	routes, err := s.routes.List(ctx, tenantID, "")
	if err != nil {
		return nil, err
	}
	var best *model.Route
	var bestPaths []string
	var bestMethods []string
	bestLen := -1
	for i := range routes {
		paths, err := decodeList(routes[i].Paths)
		if err != nil {
			return nil, err
		}
		methods, err := decodeList(routes[i].Methods)
		if err != nil {
			return nil, err
		}
		if len(methods) > 0 && !containsFold(methods, method) {
			continue
		}
		for _, candidate := range paths {
			if !pathMatches(candidate, path) {
				continue
			}
			if len(candidate) > bestLen {
				bestLen = len(candidate)
				best = &routes[i]
				bestPaths = paths
				bestMethods = methods
			}
		}
	}
	if best == nil {
		return nil, nil
	}
	return &MatchedRoute{
		ID: best.ID, Name: best.Name, ServiceID: best.ServiceID,
		Paths: bestPaths, Methods: bestMethods, Environment: best.Environment,
	}, nil
}

func proxyTarget(base *url.URL, path, rawQuery string) (*url.URL, error) {
	if strings.TrimSpace(path) == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return nil, fmt.Errorf("%w: path must start with / and stay on the kong proxy", ErrInvalid)
	}
	if strings.Contains(path, "://") || strings.Contains(path, "..") || strings.ContainsAny(path, "\\@\r\n") {
		return nil, fmt.Errorf("%w: path is not allowed", ErrInvalid)
	}
	if strings.ContainsAny(rawQuery, "\r\n") {
		return nil, fmt.Errorf("%w: query is not allowed", ErrInvalid)
	}
	ref, err := url.Parse(path)
	if err != nil || ref.IsAbs() || ref.Host != "" || ref.User != nil {
		return nil, fmt.Errorf("%w: path is not allowed", ErrInvalid)
	}
	target := base.ResolveReference(&url.URL{Path: path, RawQuery: rawQuery})
	if !sameProxy(target, base) {
		return nil, fmt.Errorf("%w: request must stay on the kong proxy", ErrInvalid)
	}
	return target, nil
}

func sameProxy(target, base *url.URL) bool {
	if target == nil || base == nil {
		return false
	}
	return strings.EqualFold(target.Scheme, base.Scheme) && strings.EqualFold(target.Host, base.Host)
}

func pathMatches(routePath, requestPath string) bool {
	if routePath == "" {
		return false
	}
	if requestPath == routePath {
		return true
	}
	base := strings.TrimRight(routePath, "/")
	if base == "" {
		return strings.HasPrefix(requestPath, "/")
	}
	return strings.HasPrefix(requestPath, base+"/")
}

func containsFold(items []string, want string) bool {
	for _, item := range items {
		if strings.EqualFold(item, want) {
			return true
		}
	}
	return false
}

func allowedDebugHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "host", "content-length", "transfer-encoding", "connection", "upgrade", "proxy-connection",
		"x-forwarded-host", "x-forwarded-for", "x-forwarded-proto":
		return false
	default:
		return true
	}
}

func readPreview(body io.Reader) (string, bool, error) {
	limited := io.LimitReader(body, debugPreviewLimit+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return "", false, err
	}
	if len(raw) > debugPreviewLimit {
		return string(raw[:debugPreviewLimit]), true, nil
	}
	return string(raw), false, nil
}
