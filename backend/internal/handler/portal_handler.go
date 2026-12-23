package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListPortal(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		list, err := s.ListPortal(requestContext(c), tenantID, c.Query("environment"), platformAdminGlobal(c))
		if err != nil {
			writeError(c, err)
			return
		}
		if list == nil {
			list = []service.PortalAPISummary{}
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetPortalDocs(s *service.APICatalogService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		docs, err := s.GetPortalDocs(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, docs)
	}
}
