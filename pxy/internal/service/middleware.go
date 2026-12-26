package service

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	slogctx "github.com/veqryn/slog-context"
)

func AuthMiddleware(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if secret == "" {
			c.Next()
			return
		}

		token := c.Query("token")
		if token == "" {
			authHeader := c.GetHeader("Authorization")
			if len(authHeader) > 7 && strings.HasPrefix(authHeader, "Bearer ") {
				token = authHeader[7:]
			}
		}
		if token == "" {
			if cookie, err := c.Cookie("surf_token"); err == nil && cookie != "" {
				token = cookie
			}
		}

		if token != secret {
			if strings.Contains(c.GetHeader("Accept"), "text/html") && c.Request.Method == http.MethodGet {
				c.Redirect(http.StatusFound, "/login")
				c.Abort()
				return
			}
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		c.Next()
	}
}

func SlogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		c.Next()

		end := time.Now()
		latency := end.Sub(start)

		if len(c.Errors) > 0 {
			for _, e := range c.Errors.Errors() {
				slogctx.Error(c.Request.Context(), e)
			}
		} else {
			slogctx.Info(c.Request.Context(), "request",
				"status", c.Writer.Status(),
				"method", c.Request.Method,
				"path", path,
				"query", query,
				"ip", c.ClientIP(),
				"latency", latency,
			)
		}
	}
}
