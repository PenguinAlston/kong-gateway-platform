package middleware

import "github.com/gin-gonic/gin"

// Abort writes a consistent JSON error and stops the handler chain.
func Abort(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message, "code": code})
}
