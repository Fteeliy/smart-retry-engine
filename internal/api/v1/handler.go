package v1

import (
	"net/http"

	"github.com/Fteeliy/smart-retry-engine/data"
	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	"github.com/Fteeliy/smart-retry-engine/internal/service"
	"github.com/gin-gonic/gin"
)

type errResponse struct {
	Error string `json:"error"`
}

type Handler struct {
	retry       service.RetryService
	simulator   service.SimulatorService
	patterns    service.PatternService
	abandonment service.AbandonmentService
}

func NewHandler(
	retry service.RetryService,
	sim service.SimulatorService,
	patt service.PatternService,
	aband service.AbandonmentService,
) *Handler {
	return &Handler{
		retry:       retry,
		simulator:   sim,
		patterns:    patt,
		abandonment: aband,
	}
}

func (h *Handler) retryPlan(c *gin.Context) {
	var req domain.FailedAuthorization
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errResponse{Error: err.Error()})
		return
	}
	if req.TransactionID == "" {
		c.JSON(http.StatusBadRequest, errResponse{Error: "transaction_id is required"})
		return
	}
	if req.DeclineCode == "" {
		c.JSON(http.StatusBadRequest, errResponse{Error: "decline_code is required"})
		return
	}

	c.JSON(http.StatusOK, h.retry.BuildPlan(req))
}

func (h *Handler) simulate(c *gin.Context) {
	var req domain.SimulateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errResponse{Error: err.Error()})
		return
	}
	if req.Plan.TransactionID == "" {
		c.JSON(http.StatusBadRequest, errResponse{Error: "plan.transaction_id is required"})
		return
	}

	c.JSON(http.StatusOK, h.simulator.Simulate(req))
}

func (h *Handler) learnPatterns(c *gin.Context) {
	var history []domain.HistoricalTransaction
	if err := c.ShouldBindJSON(&history); err != nil {
		c.JSON(http.StatusBadRequest, errResponse{Error: err.Error()})
		return
	}
	if len(history) == 0 {
		c.JSON(http.StatusBadRequest, errResponse{Error: "history array must not be empty"})
		return
	}

	h.patterns.Learn(history)
	all := h.patterns.GetAll()
	c.JSON(http.StatusOK, gin.H{
		"issuers_learned": len(all),
		"transactions":    len(history),
		"patterns":        all,
	})
}

func (h *Handler) getIssuerPattern(c *gin.Context) {
	issuerID := c.Param("issuer_id")
	p := h.patterns.Get(issuerID)
	if p == nil {
		c.JSON(http.StatusNotFound, errResponse{
			Error: domain.ErrIssuerNotFound.Error() + ": " + issuerID,
		})
		return
	}
	c.JSON(http.StatusOK, p)
}

func (h *Handler) getAllPatterns(c *gin.Context) {
	c.JSON(http.StatusOK, h.patterns.GetAll())
}

func (h *Handler) checkAbandonment(c *gin.Context) {
	var req domain.AbandonmentCheckRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, errResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, h.abandonment.Check(req))
}

func (h *Handler) testData(c *gin.Context) {
	c.JSON(http.StatusOK, data.FailedAuthorizations())
}

func (h *Handler) historicalData(c *gin.Context) {
	c.JSON(http.StatusOK, data.HistoricalTransactions())
}
