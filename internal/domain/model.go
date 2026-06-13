package domain

import "time"

type FailedAuthorization struct {
	TransactionID  string          `json:"transaction_id"`
	DeclineCode    string          `json:"decline_code"`
	Amount         float64         `json:"amount"`
	Currency       string          `json:"currency"`
	Timestamp      time.Time       `json:"timestamp"`
	IssuerID       string          `json:"issuer_id"`
	AttemptHistory []AttemptRecord `json:"attempt_history"`
}

type AttemptRecord struct {
	AttemptedAt time.Time `json:"attempted_at"`
	DeclineCode string    `json:"decline_code"`
	Success     bool      `json:"success"`
}

type RetryPlan struct {
	TransactionID string    `json:"transaction_id"`
	DeclineType   string    `json:"decline_type"` // "hard" | "soft"
	Retryable     bool      `json:"retryable"`
	Reason        string    `json:"reason"`
	Strategy      *Strategy `json:"strategy,omitempty"`
}

type Strategy struct {
	MaxAttempts     int         `json:"max_attempts"`
	RetrySchedule   []time.Time `json:"retry_schedule"`
	BackoffSeconds  []int       `json:"backoff_seconds"`
	SpecialHandling string      `json:"special_handling,omitempty"`
	IssuerNote      string      `json:"issuer_note,omitempty"`
}

type SimulateRequest struct {
	Plan               RetryPlan `json:"plan"`
	MockCurrentTime    time.Time `json:"mock_current_time"`
	SuccessProbability float64   `json:"success_probability"`
}

type SimResult struct {
	Attempts      []AttemptTrace `json:"attempts"`
	Outcome       string         `json:"outcome"` // "success" | "exhausted" | "pending" | "not_retryable"
	TotalAttempts int            `json:"total_attempts"`
	TimeToSuccess *string        `json:"time_to_success,omitempty"`
	Metrics       SimMetrics     `json:"metrics"`
}

type AttemptTrace struct {
	AttemptNumber int       `json:"attempt_number"`
	ScheduledAt   time.Time `json:"scheduled_at"`
	Fired         bool      `json:"fired"`
	Success       bool      `json:"success"`
	Note          string    `json:"note,omitempty"`
}

type SimMetrics struct {
	FiredAttempts    int     `json:"fired_attempts"`
	PendingAttempts  int     `json:"pending_attempts"`
	SuccessRate      float64 `json:"success_rate"`
	TotalSpanSeconds float64 `json:"total_span_seconds"`
}

type HistoricalTransaction struct {
	TransactionID string    `json:"transaction_id"`
	IssuerID      string    `json:"issuer_id"`
	Timestamp     time.Time `json:"timestamp"`
	DeclineCode   string    `json:"decline_code"`
	Success       bool      `json:"success"`
}

type IssuerPattern struct {
	IssuerID           string          `json:"issuer_id"`
	MaintenanceWindows []TimeWindow    `json:"maintenance_windows"`
	HourlySuccessRate  map[int]float64 `json:"hourly_success_rate"`
	TotalTransactions  int             `json:"total_transactions"`
	OverallSuccessRate float64         `json:"overall_success_rate"`
}

type TimeWindow struct {
	StartHourUTC int     `json:"start_hour_utc"`
	EndHourUTC   int     `json:"end_hour_utc"`
	SuccessRate  float64 `json:"success_rate"`
	SampleSize   int     `json:"sample_size"`
}

type AbandonmentCheckRequest struct {
	Plan           RetryPlan       `json:"plan"`
	Amount         float64         `json:"amount"`
	ElapsedSeconds float64         `json:"elapsed_seconds"`
	AttemptHistory []AttemptRecord `json:"attempt_history"`
	// CurrentTime, if non-zero, is used for schedule-exhaustion checks instead of time.Now().
	CurrentTime    time.Time       `json:"current_time"`
}

type AbandonmentResult struct {
	ShouldAbandon bool   `json:"should_abandon"`
	Reason        string `json:"reason,omitempty"`
}
