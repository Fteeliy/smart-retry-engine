package patterns

import (
	"sort"
	"sync"

	"github.com/Fteeliy/smart-retry-engine/internal/models"
	"github.com/Fteeliy/smart-retry-engine/internal/strategy"
)

// maintenanceThreshold: success rate below this triggers a maintenance window.
const maintenanceThreshold = 0.15

// Store holds all learned issuer patterns in memory.
var Store = &patternStore{data: map[string]*models.IssuerPattern{}}

type patternStore struct {
	mu   sync.RWMutex
	data map[string]*models.IssuerPattern
}

// Learn ingests historical transactions and updates issuer patterns.
func (s *patternStore) Learn(history []models.HistoricalTransaction) {
	raw := map[string]map[int]*bucket{}

	for _, tx := range history {
		if _, ok := raw[tx.IssuerID]; !ok {
			raw[tx.IssuerID] = map[int]*bucket{}
		}
		h := tx.Timestamp.UTC().Hour()
		if raw[tx.IssuerID][h] == nil {
			raw[tx.IssuerID][h] = &bucket{}
		}
		raw[tx.IssuerID][h].total++
		if tx.Success {
			raw[tx.IssuerID][h].successes++
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for issuerID, hours := range raw {
		hourlyRate := make(map[int]float64, 24)
		var totalSuccesses, totalTx int
		for h, b := range hours {
			if b.total > 0 {
				hourlyRate[h] = float64(b.successes) / float64(b.total)
			}
			totalSuccesses += b.successes
			totalTx += b.total
		}

		windows := detectMaintenanceWindows(hours)

		overallRate := 0.0
		if totalTx > 0 {
			overallRate = float64(totalSuccesses) / float64(totalTx)
		}

		p := &models.IssuerPattern{
			IssuerID:           issuerID,
			HourlySuccessRate:  hourlyRate,
			MaintenanceWindows: windows,
			TotalTransactions:  totalTx,
			OverallSuccessRate: overallRate,
		}
		s.data[issuerID] = p
	}

	// Propagate patterns to the strategy engine.
	snapshot := make(map[string]*models.IssuerPattern, len(s.data))
	for k, v := range s.data {
		snapshot[k] = v
	}
	strategy.RegisterIssuerPatterns(snapshot)
}

// Get returns the learned pattern for an issuer, or nil.
func (s *patternStore) Get(issuerID string) *models.IssuerPattern {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.data[issuerID]
}

// GetAll returns all learned patterns.
func (s *patternStore) GetAll() map[string]*models.IssuerPattern {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]*models.IssuerPattern, len(s.data))
	for k, v := range s.data {
		out[k] = v
	}
	return out
}

type bucket struct{ successes, total int }

// detectMaintenanceWindows finds consecutive hours with very low success rates.
func detectMaintenanceWindows(hours map[int]*bucket) []models.TimeWindow {
	type hourRate struct {
		hour        int
		successRate float64
		total       int
	}

	var hrs []hourRate
	for h, b := range hours {
		if b.total < 3 {
			continue // too few samples
		}
		hrs = append(hrs, hourRate{
			hour:        h,
			successRate: float64(b.successes) / float64(b.total),
			total:       b.total,
		})
	}
	sort.Slice(hrs, func(i, j int) bool { return hrs[i].hour < hrs[j].hour })

	var windows []models.TimeWindow
	i := 0
	for i < len(hrs) {
		if hrs[i].successRate < maintenanceThreshold {
			start := hrs[i].hour
			end := hrs[i].hour + 1
			totalSamples := hrs[i].total
			totalSuccess := int(hrs[i].successRate * float64(hrs[i].total))
			j := i + 1
			for j < len(hrs) && hrs[j].hour == end && hrs[j].successRate < maintenanceThreshold {
				end = hrs[j].hour + 1
				totalSamples += hrs[j].total
				totalSuccess += int(hrs[j].successRate * float64(hrs[j].total))
				j++
			}
			rate := 0.0
			if totalSamples > 0 {
				rate = float64(totalSuccess) / float64(totalSamples)
			}
			windows = append(windows, models.TimeWindow{
				StartHourUTC: start,
				EndHourUTC:   end,
				SuccessRate:  rate,
				SampleSize:   totalSamples,
			})
			i = j
		} else {
			i++
		}
	}
	return windows
}
