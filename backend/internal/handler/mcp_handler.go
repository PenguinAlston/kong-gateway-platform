package handler

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

const (
	mcpManageBodyLimit  = 64 * 1024
	mcpRuntimeBodyLimit = 96 * 1024
	mcpRuntimeHeader    = "X-MCP-Runtime-Secret"
)

func GetMCPCapabilities() gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, _, err := caller(c); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, service.MCPCapabilities())
	}
}

func ListMCPServers(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.MCPServer
		if platformAdminGlobal(c) {
			list, err = s.ListAllServers(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListServers(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetMCPServer(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		server, err := s.GetServer(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, server)
	}
}

func GetMCPEffectivePolicies(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		view, err := s.EffectivePolicies(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, view)
	}
}

func ListMCPUpstreams(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.MCPUpstream
		if platformAdminGlobal(c) {
			list, err = s.ListAllUpstreams(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListUpstreams(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetMCPUpstream(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		upstream, err := s.GetUpstream(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, upstream)
	}
}

func CreateMCPServer(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpServerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		server := req.model(tenantID)
		if err := s.CreateServer(requestContext(c), server); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, server)
	}
}

func UpdateMCPServer(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpServerRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		server := req.model(tenantID)
		server.ID = c.Param("id")
		if err := s.UpdateServer(requestContext(c), server, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, server)
	}
}

func DeleteMCPServer(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteServer(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListMCPTools(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListTools(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func ListMCPResources(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListResources(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateMCPResource(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpResourceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item := req.model()
		item.ServerID = c.Param("id")
		if err := s.CreateResource(requestContext(c), item, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateMCPResource(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpResourceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item := req.model()
		item.ID = c.Param("resource_id")
		item.ServerID = c.Param("id")
		if req.Enabled == nil {
			item.Enabled = true
		}
		if err := s.UpdateResource(requestContext(c), item, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteMCPResource(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteResource(requestContext(c), c.Param("id"), c.Param("resource_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListMCPPrompts(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListPrompts(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateMCPPrompt(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpPromptRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item := req.model()
		item.ServerID = c.Param("id")
		if err := s.CreatePrompt(requestContext(c), item, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func UpdateMCPPrompt(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpPromptRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item := req.model()
		item.ID = c.Param("prompt_id")
		item.ServerID = c.Param("id")
		if req.Enabled == nil {
			item.Enabled = true
		}
		if err := s.UpdatePrompt(requestContext(c), item, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteMCPPrompt(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeletePrompt(requestContext(c), c.Param("id"), c.Param("prompt_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func ListMCPServerUpstreams(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListServerUpstreams(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func AttachMCPUpstream(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.MCPAttachUpstreamRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		item, err := s.AttachUpstream(requestContext(c), c.Param("id"), tenantID, req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func DetachMCPUpstream(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DetachUpstream(requestContext(c), c.Param("id"), c.Param("binding_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func CreateMCPTool(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpToolRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tool := req.model()
		tool.ServerID = c.Param("id")
		if err := s.CreateTool(requestContext(c), tool, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, tool)
	}
}

func UpdateMCPTool(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req mcpToolRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tool := req.model()
		tool.ID = c.Param("tool_id")
		tool.ServerID = c.Param("id")
		if req.Enabled == nil {
			tool.Enabled = true
		}
		if err := s.UpdateTool(requestContext(c), tool, tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, tool)
	}
}

func DeleteMCPTool(s *service.MCPService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteTool(requestContext(c), c.Param("id"), c.Param("tool_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "deleted"})
	}
}

func TestMCPServer(mcp *service.MCPService, runtime *service.MCPRuntime) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpManageBodyLimit)
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID == "" {
			writeJSONError(c, http.StatusBadRequest, "invalid", "select a tenant before testing")
			return
		}
		server, err := mcp.GetServer(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if server.Mode == "proxy" {
			var req struct {
				Environment string `json:"environment"`
			}
			if c.Request.ContentLength != 0 {
				if err := c.ShouldBindJSON(&req); err != nil {
					writeBindError(c, err)
					return
				}
			}
			result, err := mcp.TestProxyConnection(requestContext(c), server.ID, tenantID, req.Environment)
			if err != nil {
				writeError(c, err)
				return
			}
			c.JSON(http.StatusOK, result)
			return
		}
		var req model.MCPTestRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		result, err := runtime.Test(requestContext(c), c.Param("id"), tenantID, req, service.MCPCallCredentials{APIKey: req.APIKey})
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func MCPRuntimePOST(runtime *service.MCPRuntime, secrets ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !mcpRuntimeAuthorized(c, secrets...) {
			writeJSONError(c, http.StatusUnauthorized, "unauthorized", "mcp runtime secret required")
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, mcpRuntimeBodyLimit)
		raw, err := io.ReadAll(c.Request.Body)
		if err != nil {
			writeBindError(c, err)
			return
		}
		ctx := service.WithRequestID(c.Request.Context(), c.GetString("request_id"))
		if ctxID := service.RequestIDFrom(ctx); ctxID != "" {
			c.Header("X-Request-ID", ctxID)
		}
		status, payload, sessionID := runtime.HandleRPC(ctx, c.Param("server_id"), raw, service.MCPCallCredentials{
			APIKey:           c.GetHeader("apikey"),
			Authorization:    c.GetHeader("Authorization"),
			ConsumerID:       c.GetHeader("X-Consumer-ID"),
			ConsumerUsername: c.GetHeader("X-Consumer-Username"),
			ConsumerCustomID: c.GetHeader("X-Consumer-Custom-ID"),
		}, mcpRuntimeSessionID(c))
		if sessionID != "" {
			c.Header(service.MCPSessionHeader(), sessionID)
		}
		if payload == nil {
			c.Status(status)
			return
		}
		c.JSON(status, payload)
	}
}

func MCPRuntimeGET(runtime *service.MCPRuntime, secrets ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !service.MCPSSEEnabled() {
			writeMCPRuntimeMethodNotAllowed(c, "POST", "GET SSE stream is not enabled on this runtime; send JSON-RPC with POST")
			return
		}
		if runtime == nil || !mcpRuntimeAuthorized(c, secrets...) {
			writeJSONError(c, http.StatusUnauthorized, "unauthorized", "mcp runtime secret required")
			return
		}
		server, sessionID, status, payload := runtime.PrepareGET(c.Request.Context(), c.Param("server_id"), mcpRuntimeSessionID(c), c.GetHeader("Accept"))
		if status != http.StatusOK {
			c.JSON(status, payload)
			return
		}
		if rc := http.NewResponseController(c.Writer); rc != nil {
			if err := rc.SetWriteDeadline(time.Time{}); err != nil {
				writeJSONError(c, http.StatusInternalServerError, "internal_error", "failed to open sse stream")
				return
			}
		}
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header(service.MCPSessionHeader(), sessionID)
		c.Status(http.StatusOK)
		flusher, _ := c.Writer.(http.Flusher)
		flush := func() {
			if flusher != nil {
				flusher.Flush()
			}
		}
		if err := runtime.StreamGET(c.Request.Context(), c.Writer, flush, server, sessionID); err != nil {
			return
		}
	}
}

func MCPRuntimeDELETE(runtime *service.MCPRuntime, secrets ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !service.MCPSSEEnabled() {
			writeMCPRuntimeMethodNotAllowed(c, "POST", "DELETE session teardown is not enabled on this runtime")
			return
		}
		if runtime == nil || !mcpRuntimeAuthorized(c, secrets...) {
			writeJSONError(c, http.StatusUnauthorized, "unauthorized", "mcp runtime secret required")
			return
		}
		status, payload := runtime.DeleteSession(c.Request.Context(), c.Param("server_id"), mcpRuntimeSessionID(c))
		if payload == nil {
			c.Status(status)
			return
		}
		c.JSON(status, payload)
	}
}

func mcpRuntimeSessionID(c *gin.Context) string {
	if id := strings.TrimSpace(c.GetHeader(service.MCPSessionHeader())); id != "" {
		return id
	}
	return strings.TrimSpace(c.Query(service.MCPSessionQuery()))
}

func writeMCPRuntimeMethodNotAllowed(c *gin.Context, allow, message string) {
	c.Header("Allow", allow)
	c.JSON(http.StatusMethodNotAllowed, gin.H{
		"jsonrpc": "2.0",
		"error": gin.H{
			"code":    -32000,
			"message": message,
		},
	})
}

func mcpRuntimeAuthorized(c *gin.Context, secrets ...string) bool {
	got := strings.TrimSpace(c.GetHeader(mcpRuntimeHeader))
	if got == "" {
		return false
	}
	matched := false
	for _, secret := range secrets {
		want := strings.TrimSpace(secret)
		if want == "" || len(got) != len(want) {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 {
			matched = true
		}
	}
	return matched
}

type mcpServerRequest struct {
	TenantID         string `json:"tenant_id"`
	Env              string `json:"env"`
	Environment      string `json:"environment"`
	Name             string `json:"name"`
	Slug             string `json:"slug"`
	Description      string `json:"description"`
	Mode             string `json:"mode"`
	Transport        string `json:"transport"`
	UpstreamURL      string `json:"upstream_url"`
	GatewayPath      string `json:"gateway_path"`
	AuthType         string `json:"auth_type"`
	ToolAuthMode     string `json:"tool_auth_mode"`
	RateLimitRPM     *int   `json:"rate_limit_rpm"`
	ReadTimeoutMs    int    `json:"read_timeout_ms"`
	WriteTimeoutMs   int    `json:"write_timeout_ms"`
	ConnectTimeoutMs int    `json:"connect_timeout_ms"`
	Status           string `json:"status"`
}

func (r mcpServerRequest) model(tenantID string) *model.MCPServer {
	env := r.Env
	if env == "" {
		env = r.Environment
	}
	return &model.MCPServer{
		TenantID: tenantID, Env: env, Name: r.Name, Slug: r.Slug, Description: r.Description,
		Mode: r.Mode, Transport: r.Transport, UpstreamURL: r.UpstreamURL, GatewayPath: r.GatewayPath,
		AuthType: r.AuthType, ToolAuthMode: r.ToolAuthMode, RateLimitRPM: r.RateLimitRPM, ReadTimeoutMs: r.ReadTimeoutMs,
		WriteTimeoutMs: r.WriteTimeoutMs, ConnectTimeoutMs: r.ConnectTimeoutMs, Status: r.Status,
	}
}

type mcpResourceRequest struct {
	Name        string `json:"name"`
	URI         string `json:"uri"`
	Description string `json:"description"`
	MIMEType    string `json:"mime_type"`
	Content     string `json:"content"`
	Enabled     *bool  `json:"enabled"`
}

func (r mcpResourceRequest) model() *model.MCPResource {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return &model.MCPResource{
		Name: r.Name, URI: r.URI, Description: r.Description, MIMEType: r.MIMEType, Content: r.Content, Enabled: enabled,
	}
}

type mcpPromptRequest struct {
	Name        string                    `json:"name"`
	Description string                    `json:"description"`
	Arguments   []model.MCPPromptArgument `json:"arguments"`
	Template    string                    `json:"template"`
	Enabled     *bool                     `json:"enabled"`
}

func (r mcpPromptRequest) model() *model.MCPPrompt {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return &model.MCPPrompt{
		Name: r.Name, Description: r.Description, Arguments: r.Arguments, Template: r.Template, Enabled: enabled,
	}
}

type mcpToolRequest struct {
	UpstreamID   string          `json:"upstream_id"`
	ServiceID    string          `json:"service_id"`
	RouteID      string          `json:"route_id"`
	Name         string          `json:"name"`
	SourceName   string          `json:"source_name"`
	Description  string          `json:"description"`
	HTTPMethod   string          `json:"http_method"`
	PathTemplate string          `json:"path_template"`
	InputSchema  json.RawMessage `json:"input_schema"`
	ParamMapping json.RawMessage `json:"param_mapping"`
	TimeoutMs    int             `json:"timeout_ms"`
	Enabled      *bool           `json:"enabled"`
}

func (r mcpToolRequest) model() *model.MCPTool {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return &model.MCPTool{
		UpstreamID: r.UpstreamID, ServiceID: r.ServiceID, RouteID: r.RouteID, Name: r.Name, SourceName: r.SourceName, Description: r.Description,
		HTTPMethod: r.HTTPMethod, PathTemplate: r.PathTemplate, InputSchema: r.InputSchema,
		ParamMapping: r.ParamMapping, TimeoutMs: r.TimeoutMs, Enabled: enabled,
	}
}
