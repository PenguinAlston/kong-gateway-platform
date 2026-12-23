package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListAPICatalog(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.APICatalog
		if platformAdminGlobal(c) {
			list, err = s.ListAll(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.List(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []model.APICatalog{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetAPICatalog(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Get(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func CreateAPICatalog(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req struct {
			TenantID    string `json:"tenant_id"`
			Environment string `json:"environment"`
			Name        string `json:"name"`
			Slug        string `json:"slug"`
			Description string `json:"description"`
			Status      string `json:"status"`
			Version     string `json:"version"`
			Title       string `json:"title"`
			OpenAPI     string `json:"openapi"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		tenantID, err := scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		item := &model.APICatalog{
			TenantID: tenantID, Environment: req.Environment, Name: req.Name,
			Slug: req.Slug, Description: req.Description, Status: req.Status,
		}
		def := &model.APIDefinition{Version: req.Version, Title: req.Title, Description: req.Description, OpenAPIDocument: req.OpenAPI}
		created, err := s.Create(requestContext(c), item, def)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	}
}

func UpdateAPICatalog(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.APICatalog
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		req.ID = c.Param("id")
		updated, err := s.Update(requestContext(c), &req, tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, updated)
	}
}

func DeleteAPICatalog(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.Delete(requestContext(c), c.Param("id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	}
}

func ListAPIDefinitions(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListDefinitions(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetAPIDefinition(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetDefinition(requestContext(c), c.Param("id"), c.Param("definition_id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func CreateAPIDefinition(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.APIDefinition
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		created, err := s.CreateDefinition(requestContext(c), c.Param("id"), tenantID, &req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	}
}

func UpdateAPIDefinition(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.APIDefinition
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		updated, err := s.UpdateDefinition(requestContext(c), c.Param("id"), c.Param("definition_id"), tenantID, &req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, updated)
	}
}

func DeleteAPIDefinition(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteDefinition(requestContext(c), c.Param("id"), c.Param("definition_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	}
}

func PutAPIOpenAPI(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Document string `json:"document"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxImportBodyBytes)
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		if strings.TrimSpace(req.Document) == "" {
			writeJSONError(c, http.StatusBadRequest, "invalid", "document is required")
			return
		}
		item, err := s.PutOpenAPI(requestContext(c), c.Param("id"), c.Param("definition_id"), tenantID, req.Document)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func GetAPIOpenAPI(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetOpenAPI(requestContext(c), c.Param("id"), c.Param("definition_id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func DeleteAPIOpenAPI(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteOpenAPI(requestContext(c), c.Param("id"), c.Param("definition_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	}
}

func ListAPIMappings(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListMappings(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func CreateAPIMapping(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req model.APIGatewayMapping
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		created, err := s.CreateMapping(requestContext(c), c.Param("id"), tenantID, &req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, created)
	}
}

func DeleteAPIMapping(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if err := s.DeleteMapping(requestContext(c), c.Param("id"), c.Param("mapping_id"), tenantID); err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"deleted": true})
	}
}

func GetAPIPublishHistory(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.PublishHistory(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func GetAPITraffic(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Traffic(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func GetAPIEffectivePolicies(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.EffectivePolicies(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}
