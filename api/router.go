package api

import "github.com/gin-gonic/gin"

// NewRouter builds and returns the configured gin engine.
func NewRouter() *gin.Engine {
	r := gin.Default()

	r.GET("/health", handleHealth)

	v1 := r.Group("/api/v1")
	{
		// Core
		v1.POST("/retry/plan", handleRetryPlan)
		v1.POST("/retry/simulate", handleSimulate)

		// Test data
		v1.GET("/test-data", handleTestData)
		v1.GET("/test-data/historical", handleHistoricalData)

		// Stretch: Issuer pattern learning
		v1.POST("/patterns/learn", handleLearnPatterns)
		v1.GET("/patterns", handleGetAllPatterns)
		v1.GET("/patterns/:issuer_id", handleGetIssuerPattern)

		// Stretch: Smart abandonment detection
		v1.POST("/abandonment/check", handleAbandonmentCheck)
	}

	return r
}
