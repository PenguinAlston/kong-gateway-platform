package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Success writes a standard success response.
func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": data})
}

// Error writes a standard error response.
func Error(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"code": status, "error": msg})
}
