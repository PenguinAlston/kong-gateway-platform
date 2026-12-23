package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
)

const mcpConnectionBodyLimit = 4096

// TestProxyConnection posts initialize to the stored MCP upstream only.
// Caller-supplied URLs are ignored. SSRF controls match the debug proxy:
// env proxies are disabled, only validated resolved IPs are dialed, and
// redirects must stay on the stored origin.
func (s *MCPService) TestProxyConnection(ctx context.Context, serverID, callerTenant, environment string) (*model.MCPConnectionTestResult, error) {
	server, err := s.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if server.Mode != mcpModeProxy {
		return nil, fmt.Errorf("%w: connection test is only available for proxy MCP servers", ErrInvalid)
	}
	if strings.TrimSpace(environment) != "" {
		env, err := NormalizeEnv(environment)
		if err != nil {
			return nil, err
		}
		if server.Env != env {
			return nil, fmt.Errorf("%w: server environment does not match the current environment", ErrForbidden)
		}
	}
	rawURL, err := s.resolvedUpstreamURL(ctx, server)
	if err != nil {
		return nil, err
	}
	if err := validateMCPUpstream(rawURL, server.Mode); err != nil {
		return nil, err
	}
	target, err := parseMCPUpstream(rawURL)
	if err != nil {
		return nil, err
	}
	if err := validateProxyURL(ctx, target, defaultLookup); err != nil {
		return nil, err
	}

	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": mcpProtocolLatest,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "kong-gateway-platform", "version": mcpRuntimeVersion},
		},
	})
	if err != nil {
		return nil, err
	}

	timeout := time.Duration(server.ConnectTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if timeout > 30*time.Second {
		timeout = 30 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	callCtx, requestID := EnsureRequestID(callCtx)
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("X-Request-ID", requestID)

	client := newPinnedHTTPClient(target, defaultLookup)
	client.Timeout = timeout
	started := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(started).Milliseconds()
	result := &model.MCPConnectionTestResult{URL: target.String(), LatencyMs: latency, RequestID: requestID}
	if err != nil {
		result.Error = err.Error()
		return result, nil
	}
	defer resp.Body.Close()
	preview, truncated, readErr := readPreviewLimit(resp.Body, mcpConnectionBodyLimit)
	result.StatusCode = resp.StatusCode
	result.BodyPreview = preview
	result.Truncated = truncated
	if readErr != nil {
		result.Error = readErr.Error()
	}
	return result, nil
}
