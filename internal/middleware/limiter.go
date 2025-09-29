package middleware

import (
	"gin-cloud-storage/internal/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

func IPRateLimitMiddleware(ipratelimiter *utils.IPRateLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		limiter := ipratelimiter.GetLimiter(ip)
		if limiter.Allow() {
			c.Next()
		} else {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "Too many requests from your IP, please slow down",
			})
		}

	}
}
