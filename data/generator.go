package data

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/Fteeliy/smart-retry-engine/internal/models"
)

var softDeclineCodes = []string{
	"insufficient_funds",
	"do_not_honor",
	"issuer_unavailable",
	"suspected_fraud",
	"try_again_later",
	"authentication_required",
	"transaction_not_permitted",
}

var hardDeclineCodes = []string{
	"stolen_card",
	"lost_card",
	"expired_card",
	"invalid_card_number",
	"card_not_supported",
}

var issuers = []string{
	"PKO_BP",
	"ING_PL",
	"CSOB_CZ",
	"KOMERCNI_CZ",
	"OTP_HU",
	"ERSTE_AT",
	"SANTANDER_PL",
	"MBANK_PL",
}

var currencies = []string{"EUR", "PLN", "CZK", "HUF"}

var currencyMultiplier = map[string]float64{
	"EUR": 1.0,
	"PLN": 4.3,
	"CZK": 25.0,
	"HUF": 380.0,
}

// FailedAuthorizations returns 120 synthetic failed auth records.
func FailedAuthorizations() []models.FailedAuthorization {
	rng := rand.New(rand.NewSource(42))
	base := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	var records []models.FailedAuthorization

	// 80 soft declines
	for i := 0; i < 80; i++ {
		code := softDeclineCodes[rng.Intn(len(softDeclineCodes))]
		records = append(records, makeAuth(rng, i, code, base))
	}
	// 40 hard declines
	for i := 0; i < 40; i++ {
		code := hardDeclineCodes[rng.Intn(len(hardDeclineCodes))]
		records = append(records, makeAuth(rng, 80+i, code, base))
	}
	return records
}

func makeAuth(rng *rand.Rand, idx int, code string, base time.Time) models.FailedAuthorization {
	issuer := issuers[rng.Intn(len(issuers))]
	currency := currencies[rng.Intn(len(currencies))]
	mult := currencyMultiplier[currency]

	// Amounts from €5 to €5000 equivalent
	amountEUR := 5.0 + rng.Float64()*4995.0
	amount := roundAmount(amountEUR*mult, currency)

	// Timestamps spread over 60 days at random hours
	daysOffset := rng.Intn(60)
	hoursOffset := rng.Intn(24)
	minsOffset := rng.Intn(60)
	ts := base.Add(time.Duration(daysOffset)*24*time.Hour +
		time.Duration(hoursOffset)*time.Hour +
		time.Duration(minsOffset)*time.Minute)

	// Some transactions already have 1-2 retry attempts
	var history []models.AttemptRecord
	priorAttempts := 0
	if rng.Intn(4) == 0 { // 25% chance of prior attempt
		priorAttempts = 1 + rng.Intn(2)
	}
	for j := 0; j < priorAttempts; j++ {
		history = append(history, models.AttemptRecord{
			AttemptedAt: ts.Add(time.Duration(j+1) * 30 * time.Minute),
			DeclineCode: code,
			Success:     false,
		})
	}

	return models.FailedAuthorization{
		TransactionID:  fmt.Sprintf("TXN-%04d", idx+1),
		DeclineCode:    code,
		Amount:         amount,
		Currency:       currency,
		Timestamp:      ts,
		IssuerID:       issuer,
		AttemptHistory: history,
	}
}

// HistoricalTransactions returns 600 historical records with temporal patterns.
// PKO_BP has a maintenance window 02:00–04:00 UTC on weekdays.
// CSOB_CZ has a maintenance window 01:00–03:00 UTC every Sunday.
func HistoricalTransactions() []models.HistoricalTransaction {
	rng := rand.New(rand.NewSource(99))
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var records []models.HistoricalTransaction
	id := 1

	for i := 0; i < 600; i++ {
		issuer := issuers[rng.Intn(len(issuers))]
		daysOffset := rng.Intn(150)
		hoursOffset := rng.Intn(24)
		ts := base.Add(time.Duration(daysOffset)*24*time.Hour + time.Duration(hoursOffset)*time.Hour)

		// Determine success based on issuer + time patterns
		success := simulateIssuerBehavior(rng, issuer, ts)

		declineCode := ""
		if !success {
			declineCode = softDeclineCodes[rng.Intn(len(softDeclineCodes))]
		}

		records = append(records, models.HistoricalTransaction{
			TransactionID: fmt.Sprintf("HIST-%04d", id),
			IssuerID:      issuer,
			Timestamp:     ts,
			DeclineCode:   declineCode,
			Success:       success,
		})
		id++
	}
	return records
}

func simulateIssuerBehavior(rng *rand.Rand, issuer string, ts time.Time) bool {
	h := ts.UTC().Hour()
	weekday := ts.UTC().Weekday()

	switch issuer {
	case "PKO_BP":
		// Maintenance window 02:00–04:00 UTC on weekdays
		if weekday != time.Saturday && weekday != time.Sunday && h >= 2 && h < 4 {
			return rng.Float64() < 0.05 // 5% success during maintenance
		}
		return rng.Float64() < 0.82

	case "CSOB_CZ":
		// Maintenance window 01:00–03:00 UTC on Sundays
		if weekday == time.Sunday && h >= 1 && h < 3 {
			return rng.Float64() < 0.04
		}
		return rng.Float64() < 0.78

	case "OTP_HU":
		// Slightly lower success rate at night (22:00–06:00 UTC)
		if h >= 22 || h < 6 {
			return rng.Float64() < 0.60
		}
		return rng.Float64() < 0.80

	default:
		return rng.Float64() < 0.75
	}
}

func roundAmount(v float64, currency string) float64 {
	switch currency {
	case "HUF":
		return float64(int(v/10)*10) // round to nearest 10 HUF
	default:
		return float64(int(v*100)) / 100
	}
}
