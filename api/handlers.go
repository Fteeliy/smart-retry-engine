package api

import (
	"net/http"

	"github.com/Fteeliy/smart-retry-engine/data"
	"github.com/Fteeliy/smart-retry-engine/internal/abandonment"
	"github.com/Fteeliy/smart-retry-engine/internal/models"
	"github.com/Fteeliy/smart-retry-engine/internal/patterns"
	"github.com/Fteeliy/smart-retry-engine/internal/simulator"
	"github.com/Fteeliy/smart-retry-engine/internal/strategy"
	"github.com/gin-gonic/gin"
)

// handleRetryPlan accepts a failed authorization and returns a retry plan.
func handleRetryPlan(c *gin.Context) {
	var fa models.FailedAuthorization
	if err := c.ShouldBindJSON(&fa); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	if fa.TransactionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "transaction_id is required"})
		return
	}
	if fa.DeclineCode == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "decline_code is required"})
		return
	}

	plan := strategy.BuildRetryPlan(fa)
	c.JSON(http.StatusOK, plan)
}

// handleSimulate runs a retry plan against a mock current time.
func handleSimulate(c *gin.Context) {
	var req models.SimulateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	if req.Plan.TransactionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "plan.transaction_id is required"})
		return
	}

	result := simulator.Simulate(req)
	c.JSON(http.StatusOK, result)
}

// handleLearnPatterns ingests historical transaction data and updates issuer patterns.
func handleLearnPatterns(c *gin.Context) {
	var history []models.HistoricalTransaction
	if err := c.ShouldBindJSON(&history); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}
	if len(history) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "history array must not be empty"})
		return
	}

	patterns.Store.Learn(history)
	all := patterns.Store.GetAll()
	c.JSON(http.StatusOK, gin.H{
		"issuers_learned": len(all),
		"transactions":    len(history),
		"patterns":        all,
	})
}

// handleGetIssuerPattern returns the learned pattern for a single issuer.
func handleGetIssuerPattern(c *gin.Context) {
	issuerID := c.Param("issuer_id")
	p := patterns.Store.Get(issuerID)
	if p == nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error":     "no learned pattern for this issuer",
			"issuer_id": issuerID,
			"hint":      "POST /api/v1/patterns/learn with historical data first",
		})
		return
	}
	c.JSON(http.StatusOK, p)
}

// handleGetAllPatterns returns all learned issuer patterns.
func handleGetAllPatterns(c *gin.Context) {
	all := patterns.Store.GetAll()
	c.JSON(http.StatusOK, all)
}

// handleAbandonmentCheck checks whether a retry sequence should be abandoned.
func handleAbandonmentCheck(c *gin.Context) {
	var req models.AbandonmentCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	result := abandonment.Check(req)
	c.JSON(http.StatusOK, result)
}

// handleTestData returns the pre-generated test dataset.
func handleTestData(c *gin.Context) {
	c.JSON(http.StatusOK, data.FailedAuthorizations())
}

// handleHistoricalData returns the historical dataset for pattern learning.
func handleHistoricalData(c *gin.Context) {
	c.JSON(http.StatusOK, data.HistoricalTransactions())
}

// handleHealth is a simple liveness probe.
func handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
