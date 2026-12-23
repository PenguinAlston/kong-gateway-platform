package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/model"
	"github.com/PenguinAlston/kong-gateway-platform/backend/internal/service"
)

func ListConfigVersions(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.ConfigVersion
		if platformAdminGlobal(c) {
			list, err = s.ListAll(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.List(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetConfigVersion(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		version, err := s.Get(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, version)
	}
}

func ListDeployments(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var list []model.Deployment
		if platformAdminGlobal(c) {
			list, err = s.ListAllDeployments(requestContext(c), c.Query("environment"))
		} else {
			list, err = s.ListDeployments(requestContext(c), tenantID, c.Query("environment"))
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func GetDeployment(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.GetDeployment(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func ValidateConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Environment string `json:"environment"`
			VersionID   string `json:"version_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		if req.Environment == "" {
			req.Environment = c.Query("environment")
		}
		if req.VersionID == "" {
			req.VersionID = c.Query("version_id")
		}
		if req.VersionID == "" {
			tenantID, err = scopedTenant(c, "")
			if err != nil {
				writeError(c, err)
				return
			}
		}
		result, err := s.Validate(requestContext(c), tenantID, tenantID, req.Environment, req.VersionID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func DiffConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Environment string `json:"environment"`
			VersionID   string `json:"version_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		if req.Environment == "" {
			req.Environment = c.Query("environment")
		}
		if req.VersionID == "" {
			req.VersionID = c.Query("version_id")
		}
		if req.VersionID == "" {
			tenantID, err = scopedTenant(c, "")
			if err != nil {
				writeError(c, err)
				return
			}
		}
		diff, err := s.Diff(requestContext(c), tenantID, tenantID, req.Environment, req.VersionID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, diff)
	}
}

func PreviewPublish(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, err := scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Environment string `json:"environment"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		if req.Environment == "" {
			req.Environment = c.Query("environment")
		}
		diff, err := s.PreviewPublish(requestContext(c), tenantID, req.Environment)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, diff)
	}
}

func PreviewRollback(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			VersionID    string `json:"version_id"`
			DeploymentID string `json:"deployment_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		if req.DeploymentID == "" && req.VersionID == "" {
			writeJSONError(c, http.StatusBadRequest, "invalid", "deployment_id or version_id is required")
			return
		}
		var diff model.PreviewDiff
		if req.DeploymentID != "" {
			diff, err = s.PreviewRollbackDeployment(requestContext(c), tenantID, req.DeploymentID)
		} else {
			diff, err = s.PreviewRollback(requestContext(c), tenantID, req.VersionID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, diff)
	}
}

func PublishConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID    string `json:"tenant_id"`
			Environment string `json:"environment"`
			Summary     string `json:"summary"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		version, err := s.Publish(requestContext(c), tenantID, req.Environment, userID, req.Summary)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, version)
	}
}

func DetectDrift(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, err := scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		env := c.Query("environment")
		report, err := s.DetectDrift(requestContext(c), tenantID, env)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, report)
	}
}

func ReconcileConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID    string `json:"tenant_id"`
			Environment string `json:"environment"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if req.Environment == "" {
			req.Environment = c.Query("environment")
		}
		result, err := s.ReconcileCluster(requestContext(c), tenantID, req.Environment, userID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func DeployConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			TenantID    string `json:"tenant_id"`
			Environment string `json:"environment"`
			Summary     string `json:"summary"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, req.TenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		result, err := s.Deploy(requestContext(c), tenantID, req.Environment, userID, req.Summary)
		if err != nil {
			if !result.Validate.Valid && len(result.Validate.Errors) > 0 {
				c.JSON(http.StatusBadRequest, result)
				return
			}
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func VerifyDeployment(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		result, err := s.VerifyDeployment(requestContext(c), tenantID, c.Param("id"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func RetryDeployment(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		job, err := s.GetDeployment(requestContext(c), c.Param("id"), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		if job.Action == model.DeploymentActionReconcile {
			result, retryErr := s.RetryReconcile(requestContext(c), tenantID, c.Param("id"), userID)
			if retryErr != nil {
				writeError(c, retryErr)
				return
			}
			c.JSON(http.StatusOK, result)
			return
		}
		result, err := s.RetryDeployment(requestContext(c), tenantID, c.Param("id"), userID)
		if err != nil {
			if !result.Validate.Valid && len(result.Validate.Errors) > 0 {
				c.JSON(http.StatusBadRequest, result)
				return
			}
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func GetReleasePolicy(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		policy, err := s.EffectivePolicy(requestContext(c), tenantID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, policy)
	}
}

func UpdateReleasePolicy(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			RequireProdApproval bool `json:"require_prod_approval"`
			Platform            bool `json:"platform"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		if !req.Platform {
			tenantID, err = scopedTenant(c, "")
			if err != nil {
				writeError(c, err)
				return
			}
		}
		policy, err := s.UpdatePolicy(requestContext(c), tenantID, userID, stringFrom(c, "role"), req.RequireProdApproval, req.Platform)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, policy)
	}
}

func ListReleaseApprovals(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, _, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		if tenantID == "" {
			writeError(c, service.ErrInvalid)
			return
		}
		list, err := s.ListApprovals(requestContext(c), tenantID, c.Query("environment"))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, list)
	}
}

func RequestReleaseApproval(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Environment string `json:"environment"`
			Action      string `json:"action"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		if req.Environment == "" {
			req.Environment = c.Query("environment")
		}
		var item *model.ReleaseApproval
		if req.Action == model.DeploymentActionReconcile {
			item, err = s.RequestReconcileApproval(requestContext(c), tenantID, req.Environment, userID)
		} else {
			item, err = s.RequestApproval(requestContext(c), tenantID, req.Environment, userID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}
}

func ApproveRelease(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		item, err := s.Approve(requestContext(c), tenantID, c.Param("id"), userID)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func RejectRelease(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		tenantID, err = scopedTenant(c, "")
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			Reason string `json:"reason"`
		}
		if err := c.ShouldBindJSON(&req); err != nil && err.Error() != "EOF" {
			writeBindError(c, err)
			return
		}
		item, err := s.Reject(requestContext(c), tenantID, c.Param("id"), userID, req.Reason)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}
}

func RollbackConfig(s *service.ConfigService) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID, userID, err := caller(c)
		if err != nil {
			writeError(c, err)
			return
		}
		var req struct {
			VersionID    string `json:"version_id"`
			DeploymentID string `json:"deployment_id"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			writeBindError(c, err)
			return
		}
		if req.DeploymentID == "" && req.VersionID == "" {
			writeJSONError(c, http.StatusBadRequest, "invalid", "deployment_id or version_id is required")
			return
		}
		var version *model.ConfigVersion
		if req.DeploymentID != "" {
			version, err = s.RollbackDeployment(requestContext(c), tenantID, req.DeploymentID, userID)
		} else {
			version, err = s.Rollback(requestContext(c), tenantID, req.VersionID, userID)
		}
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, version)
	}
}
