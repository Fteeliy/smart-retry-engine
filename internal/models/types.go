package models

import "time"

// FailedAuthorization is the input for the retry decision engine.
type FailedAuthorization struct {
	TransactionID  string          `json:"transaction_id"`
	DeclineCode    string          `json:"decline_code"`
	Amount         float64         `json:"amount"`
	Currency       string          `json:"currency"`
	Timestamp      time.Time       `json:"timestamp"`
	IssuerID       string          `json:"issuer_id"`
	AttemptHistory []AttemptRecord `json:"attempt_history"`
}

// AttemptRecord is a single past retry attempt.
type AttemptRecord struct {
	AttemptedAt time.Time `json:"attempted_at"`
	DeclineCode string    `json:"decline_code"`
	Success     bool      `json:"success"`
}

// RetryPlan is the response from the decision engine.
type RetryPlan struct {
	TransactionID string    `json:"transaction_id"`
	DeclineType   string    `json:"decline_type"` // "hard" | "soft"
	Retryable     bool      `json:"retryable"`
	Reason        string    `json:"reason"`
	Strategy      *Strategy `json:"strategy,omitempty"`
}

// Strategy holds the full retry schedule for a soft decline.
type Strategy struct {
	MaxAttempts     int         `json:"max_attempts"`
	RetrySchedule   []time.Time `json:"retry_schedule"`
	BackoffSeconds  []int       `json:"backoff_seconds"`
	SpecialHandling string      `json:"special_handling,omitempty"`
	IssuerNote      string      `json:"issuer_note,omitempty"`
}

// SimulateRequest is the input for the retry execution simulator.
type SimulateRequest struct {
	Plan               RetryPlan `json:"plan"`
	MockCurrentTime    time.Time `json:"mock_current_time"`
	SuccessProbability float64   `json:"success_probability"`
}

// SimResult is the output of the simulator.
type SimResult struct {
	Attempts      []AttemptTrace `json:"attempts"`
	Outcome       string         `json:"outcome"` // "success" | "exhausted" | "abandoned" | "pending"
	TotalAttempts int            `json:"total_attempts"`
	TimeToSuccess *string        `json:"time_to_success,omitempty"`
	Metrics       SimMetrics     `json:"metrics"`
}

// AttemptTrace is a single simulated retry event.
type AttemptTrace struct {
	AttemptNumber int       `json:"attempt_number"`
	ScheduledAt   time.Time `json:"scheduled_at"`
	Fired         bool      `json:"fired"`
	Success       bool      `json:"success"`
	Note          string    `json:"note,omitempty"`
}

// SimMetrics summarises the simulation run.
type SimMetrics struct {
	FiredAttempts    int     `json:"fired_attempts"`
	PendingAttempts  int     `json:"pending_attempts"`
	SuccessRate      float64 `json:"success_rate"`
	TotalSpanSeconds float64 `json:"total_span_seconds"`
}

// HistoricalTransaction is used for pattern learning.
type HistoricalTransaction struct {
	TransactionID string    `json:"transaction_id"`
	IssuerID      string    `json:"issuer_id"`
	Timestamp     time.Time `json:"timestamp"`
	DeclineCode   string    `json:"decline_code"`
	Success       bool      `json:"success"`
}

// IssuerPattern summarises learned behaviour for an issuer.
type IssuerPattern struct {
	IssuerID           string          `json:"issuer_id"`
	MaintenanceWindows []TimeWindow    `json:"maintenance_windows"`
	HourlySuccessRate  map[int]float64 `json:"hourly_success_rate"` // hour (UTC) → rate
	TotalTransactions  int             `json:"total_transactions"`
	OverallSuccessRate float64         `json:"overall_success_rate"`
}

// TimeWindow is a recurring UTC hour range with low success.
type TimeWindow struct {
	StartHourUTC int     `json:"start_hour_utc"`
	EndHourUTC   int     `json:"end_hour_utc"`
	SuccessRate  float64 `json:"success_rate"`
	SampleSize   int     `json:"sample_size"`
}

// AbandonmentCheckRequest is input for the abandonment detector.
type AbandonmentCheckRequest struct {
	Plan           RetryPlan     `json:"plan"`
	ElapsedSeconds float64       `json:"elapsed_seconds"`
	AttemptHistory []AttemptRecord `json:"attempt_history"`
}

// AbandonmentResult is the output of the abandonment detector.
type AbandonmentResult struct {
	ShouldAbandon bool   `json:"should_abandon"`
	Reason        string `json:"reason,omitempty"`
}
