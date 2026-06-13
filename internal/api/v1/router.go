package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func NewRouter(h *Handler) http.Handler {
	r := gin.New()
	r.Use(recoveryMiddleware())
	r.Use(requestIDMiddleware())
	r.Use(loggingMiddleware())

	r.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"service": "smart-retry-engine",
			"version": "1.0.0",
			"docs":    "https://github.com/Fteeliy/smart-retry-engine",
			"endpoints": []string{
				"POST /api/v1/retry/plan",
				"POST /api/v1/retry/simulate",
				"POST /api/v1/patterns/learn",
				"GET  /api/v1/patterns/:issuer_id",
				"POST /api/v1/abandonment/check",
				"GET  /api/v1/test-data",
				"GET  /api/v1/test-data/historical",
				"GET  /health",
			},
		})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	v1 := r.Group("/api/v1")
	{
		v1.POST("/retry/plan", h.retryPlan)
		v1.POST("/retry/simulate", h.simulate)

		v1.GET("/test-data", h.testData)
		v1.GET("/test-data/historical", h.historicalData)

		v1.POST("/patterns/learn", h.learnPatterns)
		v1.GET("/patterns", h.getAllPatterns)
		v1.GET("/patterns/:issuer_id", h.getIssuerPattern)

		v1.POST("/abandonment/check", h.checkAbandonment)
	}

	return r
}
