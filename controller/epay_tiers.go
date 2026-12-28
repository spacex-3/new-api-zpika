package controller

import (
	"maps"
	"slices"

	"github.com/QuantumNous/new-api/common"
	"github.com/shopspring/decimal"
)

// A threshold is in pre-invoice RMB. Min and Max are inclusive whole USD
// amounts credited to the wallet, including the current group's price ratio.
type epayBand struct {
	Threshold int     `json:"threshold"`
	Min       int64   `json:"min"`
	Max       int64   `json:"max"`
	Rate      float64 `json:"rate"`
}

func validEpayTiers(tiers map[int]float64) bool {
	if tiers[1] <= 0 || len(tiers) > 100 {
		return false
	}
	previous := 1.0
	for _, min := range slices.Sorted(maps.Keys(tiers)) {
		rate := tiers[min]
		if min <= 0 || min > common.MaxWalletQuota || !(rate > 0 && rate <= previous) {
			return false
		}
		previous = rate
	}
	return true
}

// Minimum integral face value whose rounded charge reaches the threshold.
// Divide with a remainder so that precision near a half-fen boundary cannot
// round the quotient onto the wrong side of an integer.
func firstEpayAmount(threshold int, unit decimal.Decimal, limit int64) int64 {
	target := decimal.NewFromInt(int64(threshold)).Sub(decimal.New(5, -3))
	if target.GreaterThan(unit.Mul(decimal.NewFromInt(limit))) {
		return limit + 1
	}
	q, rem := target.QuoRem(unit, 0)
	if rem.IsPositive() {
		return q.IntPart() + 1
	}
	return q.IntPart()
}

func epayBands(tiers map[int]float64, price decimal.Decimal) []epayBand {
	bands := make([]epayBand, 0, len(tiers))
	if !price.IsPositive() {
		return bands
	}
	limit := min(getMaxTopUpAmount(), int64(common.MaxWalletQuota))
	thresholds := slices.Sorted(maps.Keys(tiers))
	for index, start := range thresholds {
		rate := tiers[start]
		unit := price.Mul(decimal.NewFromFloat(rate))
		low, high := firstEpayAmount(start, unit, limit), limit
		if index+1 < len(thresholds) {
			high = firstEpayAmount(thresholds[index+1], unit, limit) - 1
		}
		if low <= high {
			bands = append(bands, epayBand{Threshold: start, Min: low, Max: high, Rate: rate})
		}
	}
	return bands
}
