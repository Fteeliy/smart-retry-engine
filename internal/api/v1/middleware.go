package v1

import (
	"fmt"
	"math/rand"
	"net/http"
	"time"

	"github.com/Fteeliy/smart-retry-engine/pkg/logger"
	"github.com/gin-gonic/gin"
)

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := fmt.Sprintf("%016x", rand.Int63())
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Request = c.Request.WithContext(logger.WithRequestID(c.Request.Context(), id))
		c.Next()
	}
}

func loggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		ctx := c.Request.Context()

		c.Next()

		logger.Info(ctx, "request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
		)
	}
}

func recoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				ctx := c.Request.Context()
				logger.Error(ctx, "panic recovered", "error", fmt.Sprintf("%v", r))
				c.AbortWithStatusJSON(http.StatusInternalServerError, errResponse{Error: "internal server error"})
			}
		}()
		c.Next()
	}
}
