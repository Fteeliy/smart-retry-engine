package domain

import "errors"

var (
	ErrDeclineCodeUnknown = errors.New("unknown decline code")
	ErrMaxAttemptsReached = errors.New("maximum retry attempts already exhausted")
	ErrIssuerNotFound     = errors.New("no learned pattern for this issuer")
	ErrNotRetryable       = errors.New("transaction is not retryable")
	ErrEmptyHistory       = errors.New("history must not be empty")
)
