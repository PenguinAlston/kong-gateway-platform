package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

// openAPIImportRequest carries one Swagger / OpenAPI document and its target.
type openAPIImportRequest struct {
	TenantID     string   `json:"tenant_id"`
	Environment  string   `json:"environment"`
	ServiceID    string   `json:"service_id"`
	Document     string   `json:"document"`
	Selected     []string `json:"selected"`
	DefinitionID string   `json:"definition_id"`
}

// bindOpenAPIImport caps the body at the shared import size and resolves the tenant.
func bindOpenAPIImport(c *gin.Context) (openAPIImportRequest, string, bool) {
	var req openAPIImportRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBodyBytes)
	if err := c.ShouldBindJSON(&req); err != nil {
		writeBindError(c, err)
		return req, "", false
	}
	tenantID, err := scopedTenant(c, req.TenantID)
	if err != nil {
		writeError(c, err)
		return req, "", false
	}
	if req.ServiceID == "" {
		writeJSONError(c, http.StatusBadRequest, "invalid", "service_id is required")
		return req, "", false
	}
	if strings.TrimSpace(req.Document) == "" {
		writeJSONError(c, http.StatusBadRequest, "invalid", "document is required")
		return req, "", false
	}
	return req, tenantID, true
}

// PreviewOpenAPIImport shows the routes a document would create or update.
func PreviewOpenAPIImport(config *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, tenantID, ok := bindOpenAPIImport(c)
		if !ok {
			return
		}
		plan, err := config.PreviewOpenAPIImport(requestContext(c), tenantID, req.ServiceID, req.Environment, req.Document)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, plan)
	}
}

// ImportOpenAPI creates or updates the selected routes of a document.
// When definition_id is set, the document is stored on that API definition and
// the imported service/routes are mapped onto the catalog entry.
func ImportOpenAPI(config *service.ConfigService, catalog *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		req, tenantID, ok := bindOpenAPIImport(c)
		if !ok {
			return
		}
		result, err := config.ImportOpenAPI(requestContext(c), tenantID, req.ServiceID, req.Environment, req.Document, req.Selected)
		if err != nil {
			writeError(c, err)
			return
		}
		if strings.TrimSpace(req.DefinitionID) != "" {
			if catalog == nil {
				writeJSONError(c, http.StatusBadRequest, "invalid", "definition attach is not configured")
				return
			}
			if err := catalog.AttachImport(requestContext(c), tenantID, req.DefinitionID, req.ServiceID, req.Document, result.Routes); err != nil {
				writeError(c, err)
				return
			}
		}
		c.JSON(http.StatusOK, result)
	}
}
