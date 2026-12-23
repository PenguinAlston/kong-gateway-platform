package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListClusters(s *service.ClusterService) gin.HandlerFunc {
	return func(c *gin.Context) {
		list, err := s.List(requestContext(c))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetCluster(s *service.ClusterService) gin.HandlerFunc {
	return func(c *gin.Context) {
		cluster, err := s.Get(requestContext(c), c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, cluster)
	}
}

func UpdateCluster(s *service.ClusterService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req model.ClusterUpdate
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		cluster, err := s.Update(requestContext(c), c.Param("id"), req)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, cluster)
	}
}

func GetClusterHealth(s *service.ClusterService) gin.HandlerFunc {
	return func(c *gin.Context) {
		health, err := s.Health(requestContext(c), c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, health)
	}
}

func GetDefaultClusterHealth(s *service.ClusterService) gin.HandlerFunc {
	return func(c *gin.Context) {
		health, err := s.DefaultHealth(requestContext(c))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, health)
	}
}
