package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/repository"
)

const (
	mcpProtocolLatest = "2025-03-26"
	mcpProtocolPrev   = "2024-11-05"
	mcpRuntimeVersion = "1.0.0"
	mcpCallBodyLimit  = 64 * 1024
)

var pathParamPattern = regexp.MustCompile(`\{([a-zA-Z0-9_.-]+)\}`)

type MCPRuntime struct {
	mcp       *MCPService
	consumers *MCPConsumerService
	proxy     *url.URL
	client    *http.Client
	sessions  *mcpSessionStore
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type mcpCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type mcpToolCallResult struct {
	Content []mcpContent `json:"content"`
	IsError bool         `json:"isError"`
}

type mcpContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type mappedRequest struct {
	Path    string
	Query   url.Values
	Headers map[string]string
	Body    map[string]any
}

func NewMCPRuntime(mcp *MCPService, kongProxyURL string) (*MCPRuntime, error) {
	parsed, err := url.Parse(strings.TrimSpace(kongProxyURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("%w: kong proxy url is required", ErrInvalid)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w: kong proxy url must be http or https", ErrInvalid)
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return &MCPRuntime{mcp: mcp, proxy: parsed, client: newDebugHTTPClient(parsed, defaultLookup), sessions: newMCPSessionStore()}, nil
}

func (r *MCPRuntime) SetConsumers(consumers *MCPConsumerService) {
	r.consumers = consumers
}

func (r *MCPRuntime) Handle(ctx context.Context, serverID string, raw []byte, creds MCPCallCredentials) (int, any) {
	status, payload, _ := r.HandleRPC(ctx, serverID, raw, creds, "")
	return status, payload
}

// HandleRPC processes a JSON-RPC POST and, when SSE is enabled, binds a session.
func (r *MCPRuntime) HandleRPC(ctx context.Context, serverID string, raw []byte, creds MCPCallCredentials, sessionID string) (int, any, string) {
	ctx, _ = EnsureRequestID(ctx)
	server, status, payload := r.lookupRuntimeServer(ctx, serverID)
	if server == nil {
		return status, payload, ""
	}
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return http.StatusOK, jsonRPCResponse{JSONRPC: "2.0", Error: &jsonRPCError{Code: -32700, Message: "parse error"}}, ""
	}
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		return http.StatusOK, jsonRPCResponse{JSONRPC: "2.0", ID: req.ID, Error: &jsonRPCError{Code: -32600, Message: "invalid json-rpc version"}}, ""
	}
	issued, sessionStatus, sessionPayload := r.bindPOSTSession(server, req.Method, sessionID)
	if sessionStatus != 0 {
		return sessionStatus, sessionPayload, ""
	}
	if req.Method == "notifications/initialized" || strings.HasPrefix(req.Method, "notifications/") {
		return http.StatusAccepted, nil, issued
	}
	result, rpcErr := r.dispatch(ctx, server, req, creds)
	resp := jsonRPCResponse{JSONRPC: "2.0", ID: req.ID}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return http.StatusOK, resp, issued
}

func (r *MCPRuntime) Test(ctx context.Context, serverID, callerTenant string, req model.MCPTestRequest, creds MCPCallCredentials) (*model.MCPTestResult, error) {
	ctx, requestID := EnsureRequestID(ctx)
	server, err := r.mcp.GetServer(ctx, serverID, callerTenant)
	if err != nil {
		return nil, err
	}
	if err := authorize(server.TenantID, callerTenant); err != nil {
		return nil, err
	}
	if server.Mode != mcpModeRestAdapter {
		return nil, fmt.Errorf("%w: online test is only available for rest_adapter servers", ErrInvalid)
	}
	if strings.TrimSpace(req.Environment) != "" {
		env, err := NormalizeEnv(req.Environment)
		if err != nil {
			return nil, err
		}
		if server.Env != env {
			return nil, fmt.Errorf("%w: server environment does not match the current environment", ErrForbidden)
		}
	}
	method := strings.TrimSpace(req.Method)
	if method == "" {
		method = "tools/list"
	}
	started := time.Now()
	var result any
	var rpcErr *jsonRPCError
	switch method {
	case "tools/list":
		creds.BypassToolAuth = true
		result, rpcErr = r.listTools(ctx, server, creds)
	case "tools/call":
		params, err := json.Marshal(mcpCallParams{Name: req.Name, Arguments: decodeArguments(req.Arguments)})
		if err != nil {
			return nil, err
		}
		if creds.APIKey == "" {
			creds.APIKey = req.APIKey
		}
		creds.BypassToolAuth = true
		result, rpcErr = r.callTool(ctx, server, params, creds)
	default:
		return nil, fmt.Errorf("%w: method must be tools/list or tools/call", ErrInvalid)
	}
	if rpcErr != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalid, rpcErr.Message)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return &model.MCPTestResult{Method: method, LatencyMs: time.Since(started).Milliseconds(), RequestID: requestID, Result: raw}, nil
}

type MCPCallCredentials struct {
	APIKey           string
	Authorization    string
	ConsumerID       string
	ConsumerUsername string
	ConsumerCustomID string
	BypassToolAuth   bool
}

func (r *MCPRuntime) dispatch(ctx context.Context, server *model.MCPServer, req jsonRPCRequest, creds MCPCallCredentials) (any, *jsonRPCError) {
	switch req.Method {
	case "initialize":
		return r.initialize(server, req.Params), nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return r.listTools(ctx, server, creds)
	case "tools/call":
		return r.callTool(ctx, server, req.Params, creds)
	case "resources/list":
		if server.Mode != mcpModeRestAdapter {
			return nil, &jsonRPCError{Code: -32601, Message: "method not found"}
		}
		return r.listResources(ctx, server)
	case "resources/read":
		if server.Mode != mcpModeRestAdapter {
			return nil, &jsonRPCError{Code: -32601, Message: "method not found"}
		}
		return r.readResource(ctx, server, req.Params)
	case "resources/templates/list":
		if server.Mode != mcpModeRestAdapter {
			return nil, &jsonRPCError{Code: -32601, Message: "method not found"}
		}
		return map[string]any{"resourceTemplates": []any{}}, nil
	case "prompts/list":
		if server.Mode != mcpModeRestAdapter {
			return nil, &jsonRPCError{Code: -32601, Message: "method not found"}
		}
		return r.listPrompts(ctx, server)
	case "prompts/get":
		if server.Mode != mcpModeRestAdapter {
			return nil, &jsonRPCError{Code: -32601, Message: "method not found"}
		}
		return r.getPrompt(ctx, server, req.Params)
	default:
		return nil, &jsonRPCError{Code: -32601, Message: "method not found"}
	}
}

func (r *MCPRuntime) initialize(server *model.MCPServer, params json.RawMessage) map[string]any {
	version := mcpProtocolLatest
	var body struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		_ = json.Unmarshal(params, &body)
	}
	if body.ProtocolVersion == mcpProtocolPrev || body.ProtocolVersion == mcpProtocolLatest {
		version = body.ProtocolVersion
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    r.initializeCapabilities(server),
		"serverInfo":      map[string]any{"name": server.Name, "version": mcpRuntimeVersion},
	}
}

func (r *MCPRuntime) initializeCapabilities(server *model.MCPServer) map[string]any {
	caps := map[string]any{"tools": map[string]any{}}
	if server != nil && server.Mode == mcpModeRestAdapter {
		caps["resources"] = map[string]any{}
		caps["prompts"] = map[string]any{}
	}
	return caps
}

func (r *MCPRuntime) listTools(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials) (any, *jsonRPCError) {
	if server == nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to list tools"}
	}
	if server.Mode == mcpModeProxy {
		return r.listAggregatedTools(ctx, server, creds)
	}
	tools, err := r.mcp.runtimeTools(ctx, server)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to list tools"}
	}
	tools, err = r.filterTools(ctx, server, creds, tools)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to list tools"}
	}
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		schema := map[string]any{"type": "object", "properties": map[string]any{}}
		if len(tool.InputSchema) > 0 {
			_ = json.Unmarshal(tool.InputSchema, &schema)
		}
		out = append(out, map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
			"inputSchema": schema,
		})
	}
	return map[string]any{"tools": out}, nil
}

func (r *MCPRuntime) callTool(ctx context.Context, server *model.MCPServer, params json.RawMessage, creds MCPCallCredentials) (any, *jsonRPCError) {
	var body mcpCallParams
	if len(params) > 0 {
		if err := json.Unmarshal(params, &body); err != nil {
			return nil, &jsonRPCError{Code: -32602, Message: "invalid tools/call params"}
		}
	}
	if strings.TrimSpace(body.Name) == "" {
		return nil, &jsonRPCError{Code: -32602, Message: "tool name is required"}
	}
	if server.Mode == mcpModeProxy {
		return r.callAggregatedTool(ctx, server, body, creds)
	}
	tool, err := r.mcp.runtimeToolByName(ctx, server, body.Name)
	if err != nil {
		if err == repository.ErrNotFound {
			return toolError("tool not found"), nil
		}
		return nil, &jsonRPCError{Code: -32603, Message: "failed to load tool"}
	}
	if !tool.Enabled {
		return toolError("tool is disabled"), nil
	}
	if err := r.authorizeToolCall(ctx, server, creds, *tool); err != nil {
		r.recordDenied(ctx, server, creds, tool.Name, err.Error())
		return toolError("tool call denied"), nil
	}
	if body.Arguments == nil {
		body.Arguments = map[string]any{}
	}
	mapped, err := mapToolRequest(tool, body.Arguments)
	if err != nil {
		return toolError(err.Error()), nil
	}
	if err := r.authorizeMappedPath(ctx, server, tool, mapped.Path); err != nil {
		return toolError(err.Error()), nil
	}
	text, isError := r.invoke(ctx, tool, mapped, creds)
	return mcpToolCallResult{Content: []mcpContent{{Type: "text", Text: text}}, IsError: isError}, nil
}

func (r *MCPRuntime) authorizeMappedPath(ctx context.Context, server *model.MCPServer, tool *model.MCPTool, path string) error {
	if err := validateToolPath(path); err != nil {
		return err
	}
	if tool.RouteID != "" {
		rt, err := r.mcp.routes.GetByID(ctx, tool.RouteID)
		if err != nil {
			return err
		}
		if rt.TenantID != server.TenantID || rt.Environment != server.Env {
			return fmt.Errorf("%w: route is outside this MCP server", ErrForbidden)
		}
		paths, err := decodeList(rt.Paths)
		if err != nil {
			return err
		}
		for _, candidate := range paths {
			if pathMatches(candidate, path) {
				return nil
			}
		}
		return fmt.Errorf("%w: resolved path does not match the bound route", ErrForbidden)
	}
	routes, err := r.mcp.routes.List(ctx, server.TenantID, server.Env)
	if err != nil {
		return err
	}
	for _, rt := range routes {
		paths, err := decodeList(rt.Paths)
		if err != nil {
			return err
		}
		for _, candidate := range paths {
			if pathMatches(candidate, path) {
				return nil
			}
		}
	}
	return fmt.Errorf("%w: resolved path does not match a tenant route", ErrForbidden)
}

func (r *MCPRuntime) invoke(ctx context.Context, tool *model.MCPTool, mapped mappedRequest, creds MCPCallCredentials) (string, bool) {
	target, err := proxyTarget(r.proxy, mapped.Path, mapped.Query.Encode())
	if err != nil {
		return err.Error(), true
	}
	if err := validateProxyURL(ctx, target, defaultLookup); err != nil {
		return err.Error(), true
	}
	var reader io.Reader
	if tool.HTTPMethod != http.MethodGet && tool.HTTPMethod != http.MethodDelete && len(mapped.Body) > 0 {
		raw, err := json.Marshal(mapped.Body)
		if err != nil {
			return err.Error(), true
		}
		if len(raw) > mcpCallBodyLimit {
			return "request body is too large", true
		}
		reader = bytes.NewReader(raw)
	}
	timeout := time.Duration(tool.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	httpReq, err := http.NewRequestWithContext(callCtx, tool.HTTPMethod, target.String(), reader)
	if err != nil {
		return err.Error(), true
	}
	if reader != nil {
		httpReq.Header.Set("Content-Type", "application/json")
	}
	for key, value := range mapped.Headers {
		if allowedDebugHeader(key) {
			httpReq.Header.Set(key, value)
		}
	}
	if creds.APIKey != "" && httpReq.Header.Get("apikey") == "" {
		httpReq.Header.Set("apikey", creds.APIKey)
	}
	if creds.Authorization != "" && httpReq.Header.Get("Authorization") == "" {
		httpReq.Header.Set("Authorization", creds.Authorization)
	}
	if requestID := RequestIDFrom(ctx); requestID != "" {
		httpReq.Header.Set("X-Request-ID", requestID)
	}
	client := *r.client
	client.Timeout = timeout
	resp, err := client.Do(httpReq)
	if err != nil {
		return err.Error(), true
	}
	defer resp.Body.Close()
	preview, truncated, err := readPreviewLimit(resp.Body, mcpCallBodyLimit)
	if err != nil {
		return err.Error(), true
	}
	if truncated {
		preview += "\n[truncated]"
	}
	text := fmt.Sprintf("HTTP %d\n%s", resp.StatusCode, preview)
	return text, resp.StatusCode < 200 || resp.StatusCode >= 300
}

func mapToolRequest(tool *model.MCPTool, args map[string]any) (mappedRequest, error) {
	out := mappedRequest{Query: url.Values{}, Headers: map[string]string{}, Body: map[string]any{}}
	mapping := map[string]paramTarget{}
	if len(tool.ParamMapping) > 0 && string(tool.ParamMapping) != "{}" && string(tool.ParamMapping) != "null" {
		if err := json.Unmarshal(tool.ParamMapping, &mapping); err != nil {
			return out, fmt.Errorf("%w: param_mapping must be a JSON object", ErrInvalid)
		}
	}
	path := tool.PathTemplate
	used := map[string]bool{}
	for _, match := range pathParamPattern.FindAllStringSubmatch(tool.PathTemplate, -1) {
		name := match[1]
		value, ok := args[name]
		if !ok {
			return out, fmt.Errorf("%w: missing path parameter %s", ErrInvalid, name)
		}
		escaped := url.PathEscape(fmt.Sprint(value))
		if escaped == "" || strings.Contains(escaped, "..") {
			return out, fmt.Errorf("%w: path parameter %s is not allowed", ErrInvalid, name)
		}
		path = strings.ReplaceAll(path, "{"+name+"}", escaped)
		used[name] = true
	}
	if err := validateToolPath(path); err != nil {
		return out, err
	}
	out.Path = path
	for key, value := range args {
		target, mappedExplicitly := mapping[key]
		if !mappedExplicitly {
			if used[key] {
				continue
			}
			target = defaultParamTarget(tool.HTTPMethod, key)
		}
		if err := applyMappedValue(&out, target, value); err != nil {
			return out, err
		}
	}
	return out, nil
}

type paramTarget struct {
	In   string `json:"in"`
	Name string `json:"name"`
}

func defaultParamTarget(method, key string) paramTarget {
	if method == http.MethodGet || method == http.MethodDelete {
		return paramTarget{In: "query", Name: key}
	}
	return paramTarget{In: "body", Name: key}
}

func applyMappedValue(out *mappedRequest, target paramTarget, value any) error {
	name := strings.TrimSpace(target.Name)
	in := strings.ToLower(strings.TrimSpace(target.In))
	if name == "" {
		return fmt.Errorf("%w: param mapping name is required", ErrInvalid)
	}
	switch in {
	case "path":
		return nil
	case "query":
		out.Query.Set(name, fmt.Sprint(value))
	case "header":
		if !allowedDebugHeader(name) {
			return fmt.Errorf("%w: header %s is not allowed", ErrInvalid, name)
		}
		out.Headers[name] = fmt.Sprint(value)
	case "body", "":
		out.Body[name] = value
	default:
		return fmt.Errorf("%w: param mapping must use path, query, header, or body", ErrInvalid)
	}
	return nil
}

func (r *MCPRuntime) filterTools(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials, tools []model.MCPTool) ([]model.MCPTool, error) {
	if r.consumers == nil || creds.BypassToolAuth {
		return tools, nil
	}
	consumer, err := r.consumers.ResolveCaller(ctx, server, creds)
	if err != nil {
		if err == ErrForbidden {
			return []model.MCPTool{}, nil
		}
		return nil, err
	}
	return r.consumers.AllowedTools(ctx, server, consumer, tools)
}

func (r *MCPRuntime) authorizeToolCall(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials, tool model.MCPTool) error {
	if r.consumers == nil || creds.BypassToolAuth {
		return nil
	}
	consumer, err := r.consumers.ResolveCaller(ctx, server, creds)
	if err != nil {
		return err
	}
	return r.consumers.AuthorizeTool(ctx, server, consumer, tool)
}

func (r *MCPRuntime) recordDenied(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials, toolName, reason string) {
	if r.consumers == nil {
		return
	}
	consumer, err := r.consumers.ResolveCaller(ctx, server, creds)
	if err != nil {
		consumer = nil
	}
	r.consumers.RecordDeniedCall(ctx, server, consumer, toolName, reason)
}

func toolError(message string) mcpToolCallResult {
	return mcpToolCallResult{Content: []mcpContent{{Type: "text", Text: message}}, IsError: true}
}

func decodeArguments(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var args map[string]any
	if err := json.Unmarshal(raw, &args); err != nil || args == nil {
		return map[string]any{}
	}
	return args
}

func jsonUnmarshalObject(raw []byte, dest *map[string]any) error {
	if err := json.Unmarshal(raw, dest); err != nil {
		return err
	}
	if *dest == nil {
		*dest = map[string]any{}
	}
	return nil
}

func readPreviewLimit(body io.Reader, limit int) (string, bool, error) {
	limited := io.LimitReader(body, int64(limit)+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return "", false, err
	}
	if len(raw) > limit {
		return string(raw[:limit]), true, nil
	}
	return string(raw), false, nil
}

func (r *MCPRuntime) listResources(ctx context.Context, server *model.MCPServer) (any, *jsonRPCError) {
	items, err := r.mcp.runtimeResources(ctx, server)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to list resources"}
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, map[string]any{
			"uri":         item.URI,
			"name":        item.Name,
			"description": item.Description,
			"mimeType":    item.MIMEType,
		})
	}
	return map[string]any{"resources": out}, nil
}

func (r *MCPRuntime) readResource(ctx context.Context, server *model.MCPServer, params json.RawMessage) (any, *jsonRPCError) {
	var body struct {
		URI string `json:"uri"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &body); err != nil {
			return nil, &jsonRPCError{Code: -32602, Message: "invalid resources/read params"}
		}
	}
	if strings.TrimSpace(body.URI) == "" {
		return nil, &jsonRPCError{Code: -32602, Message: "resource uri is required"}
	}
	item, err := r.mcp.runtimeResourceByURI(ctx, server, body.URI)
	if err != nil {
		if err == repository.ErrNotFound {
			return nil, &jsonRPCError{Code: -32002, Message: "resource not found"}
		}
		return nil, &jsonRPCError{Code: -32603, Message: "failed to load resource"}
	}
	return map[string]any{
		"contents": []map[string]any{{
			"uri":      item.URI,
			"mimeType": item.MIMEType,
			"text":     item.Content,
		}},
	}, nil
}

func (r *MCPRuntime) listPrompts(ctx context.Context, server *model.MCPServer) (any, *jsonRPCError) {
	items, err := r.mcp.runtimePrompts(ctx, server)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to list prompts"}
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		args := make([]map[string]any, 0, len(item.Arguments))
		for _, arg := range item.Arguments {
			args = append(args, map[string]any{
				"name":        arg.Name,
				"description": arg.Description,
				"required":    arg.Required,
			})
		}
		out = append(out, map[string]any{
			"name":        item.Name,
			"description": item.Description,
			"arguments":   args,
		})
	}
	return map[string]any{"prompts": out}, nil
}

func (r *MCPRuntime) getPrompt(ctx context.Context, server *model.MCPServer, params json.RawMessage) (any, *jsonRPCError) {
	var body struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &body); err != nil {
			return nil, &jsonRPCError{Code: -32602, Message: "invalid prompts/get params"}
		}
	}
	if strings.TrimSpace(body.Name) == "" {
		return nil, &jsonRPCError{Code: -32602, Message: "prompt name is required"}
	}
	item, err := r.mcp.runtimePromptByName(ctx, server, body.Name)
	if err != nil {
		if err == repository.ErrNotFound {
			return nil, &jsonRPCError{Code: -32602, Message: "prompt not found"}
		}
		return nil, &jsonRPCError{Code: -32603, Message: "failed to load prompt"}
	}
	if body.Arguments == nil {
		body.Arguments = map[string]string{}
	}
	for _, arg := range item.Arguments {
		if arg.Required && strings.TrimSpace(body.Arguments[arg.Name]) == "" {
			return nil, &jsonRPCError{Code: -32602, Message: "missing prompt argument " + arg.Name}
		}
	}
	text := item.Template
	for key, value := range body.Arguments {
		text = strings.ReplaceAll(text, "{{"+key+"}}", value)
	}
	return map[string]any{
		"description": item.Description,
		"messages": []map[string]any{{
			"role":    "user",
			"content": map[string]any{"type": "text", "text": text},
		}},
	}, nil
}

func (r *MCPRuntime) listAggregatedTools(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials) (any, *jsonRPCError) {
	bindings, err := r.mcp.runtimeBindings(ctx, server)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to list upstreams"}
	}
	out := make([]map[string]any, 0)
	seen := map[string]bool{}
	for _, binding := range bindings {
		tools, rpcErr := r.fetchUpstreamTools(ctx, server, binding)
		if rpcErr != nil {
			continue
		}
		for _, tool := range tools {
			name, _ := tool["name"].(string)
			published, err := publishedToolName(binding.Namespace, name, true)
			if err != nil || seen[published] {
				continue
			}
			allowed, authErr := r.aggregatedToolAllowed(ctx, server, creds, published)
			if authErr != nil {
				return nil, &jsonRPCError{Code: -32603, Message: "failed to list tools"}
			}
			if !allowed {
				continue
			}
			seen[published] = true
			tool["name"] = published
			out = append(out, tool)
		}
	}
	return map[string]any{"tools": out}, nil
}

func (r *MCPRuntime) callAggregatedTool(ctx context.Context, server *model.MCPServer, body mcpCallParams, creds MCPCallCredentials) (any, *jsonRPCError) {
	bindings, err := r.mcp.runtimeBindings(ctx, server)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to load upstreams"}
	}
	namespace, sourceName, ok := splitNamespacedTool(body.Name)
	if !ok {
		return toolError("tool name must be namespaced as namespace.tool"), nil
	}
	var match *model.MCPServerUpstream
	for i := range bindings {
		if bindings[i].Namespace == namespace {
			copy := bindings[i]
			match = &copy
			break
		}
	}
	if match == nil {
		return toolError("tool not found"), nil
	}
	allowed, authErr := r.aggregatedToolAllowed(ctx, server, creds, body.Name)
	if authErr != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to authorize tool"}
	}
	if !allowed {
		r.recordDenied(ctx, server, creds, body.Name, "tool call denied")
		return toolError("tool call denied"), nil
	}
	params := map[string]any{"name": sourceName, "arguments": body.Arguments}
	result, rpcErr := r.callUpstream(ctx, server, *match, "tools/call", params)
	if rpcErr != nil {
		return nil, rpcErr
	}
	return result, nil
}

func (r *MCPRuntime) aggregatedToolAllowed(ctx context.Context, server *model.MCPServer, creds MCPCallCredentials, published string) (bool, error) {
	if r.consumers == nil || creds.BypassToolAuth {
		return true, nil
	}
	tool, err := r.mcp.runtimeToolByName(ctx, server, published)
	if err != nil && err != repository.ErrNotFound {
		return false, err
	}
	if err == repository.ErrNotFound || tool == nil {
		tool = &model.MCPTool{ServerID: server.ID, Name: published, Enabled: true}
	}
	if err := r.authorizeToolCall(ctx, server, creds, *tool); err != nil {
		if err == ErrForbidden {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func splitNamespacedTool(name string) (string, string, bool) {
	name = strings.TrimSpace(name)
	idx := strings.Index(name, ".")
	if idx <= 0 || idx == len(name)-1 {
		return "", "", false
	}
	return name[:idx], name[idx+1:], true
}

func (r *MCPRuntime) fetchUpstreamTools(ctx context.Context, server *model.MCPServer, binding model.MCPServerUpstream) ([]map[string]any, *jsonRPCError) {
	result, rpcErr := r.callUpstream(ctx, server, binding, "tools/list", map[string]any{})
	if rpcErr != nil {
		return nil, rpcErr
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to decode upstream tools"}
	}
	var decoded struct {
		Tools []map[string]any `json:"tools"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to decode upstream tools"}
	}
	return decoded.Tools, nil
}

func (r *MCPRuntime) callUpstream(ctx context.Context, server *model.MCPServer, binding model.MCPServerUpstream, method string, params any) (any, *jsonRPCError) {
	upstream, err := r.mcp.store.GetUpstream(ctx, binding.UpstreamID)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "source upstream not found"}
	}
	if err := validateMCPUpstream(upstream.URL, mcpModeProxy); err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "source upstream url is invalid"}
	}
	target, err := parseMCPUpstream(upstream.URL)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "source upstream url is invalid"}
	}
	if err := validateProxyURL(ctx, target, defaultLookup); err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: err.Error()}
	}
	payload, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to encode upstream request"}
	}
	timeout := time.Duration(server.ReadTimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, target.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to create upstream request"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if requestID := RequestIDFrom(ctx); requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}
	client := newPinnedHTTPClient(target, defaultLookup)
	client.Timeout = timeout
	resp, err := client.Do(req)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "source upstream call failed"}
	}
	defer resp.Body.Close()
	raw, _, err := readPreviewLimit(resp.Body, mcpCallBodyLimit)
	if err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "failed to read upstream response"}
	}
	var decoded jsonRPCResponse
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil, &jsonRPCError{Code: -32603, Message: "source upstream returned invalid JSON-RPC"}
	}
	if decoded.Error != nil {
		return nil, decoded.Error
	}
	return decoded.Result, nil
}
