package handler

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strings"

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

func MCPRuntimePOST(runtime *service.MCPRuntime, secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !mcpRuntimeAuthorized(c, secret) {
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
		status, payload := runtime.Handle(ctx, c.Param("server_id"), raw, service.MCPCallCredentials{
			APIKey:           c.GetHeader("apikey"),
			Authorization:    c.GetHeader("Authorization"),
			ConsumerID:       c.GetHeader("X-Consumer-ID"),
			ConsumerUsername: c.GetHeader("X-Consumer-Username"),
			ConsumerCustomID: c.GetHeader("X-Consumer-Custom-ID"),
		})
		if payload == nil {
			c.Status(status)
			return
		}
		c.JSON(status, payload)
	}
}

func MCPRuntimeGET() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Allow", "POST")
		c.JSON(http.StatusMethodNotAllowed, gin.H{
			"jsonrpc": "2.0",
			"error": gin.H{
				"code":    -32000,
				"message": "GET SSE stream is not enabled on this runtime; send JSON-RPC with POST",
			},
		})
	}
}

func mcpRuntimeAuthorized(c *gin.Context, secret string) bool {
	got := strings.TrimSpace(c.GetHeader(mcpRuntimeHeader))
	want := strings.TrimSpace(secret)
	if want == "" || got == "" {
		return false
	}
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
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

type mcpToolRequest struct {
	ServiceID    string          `json:"service_id"`
	RouteID      string          `json:"route_id"`
	Name         string          `json:"name"`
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
		ServiceID: r.ServiceID, RouteID: r.RouteID, Name: r.Name, Description: r.Description,
		HTTPMethod: r.HTTPMethod, PathTemplate: r.PathTemplate, InputSchema: r.InputSchema,
		ParamMapping: r.ParamMapping, TimeoutMs: r.TimeoutMs, Enabled: enabled,
	}
}
