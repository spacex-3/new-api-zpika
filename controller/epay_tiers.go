package controller

import (
	"maps"
	"slices"

	"github.com/QuantumNous/new-api/common"
)

// Bands are inclusive whole USD amounts credited to the wallet. The unit
// price, group ratio and invoice fee only affect the final charge.
type epayBand struct {
	Threshold int     `json:"threshold"`
	Min       int64   `json:"min"`
	Max       int64   `json:"max"`
	Rate      float64 `json:"rate"`
}

func validEpayTiers(tiers map[int]float64) bool {
	if len(tiers) == 0 || len(tiers) > 100 {
		return false
	}
	limit := min(getMaxTopUpAmount(), int64(common.MaxWalletQuota))
	previous := 1.0
	for _, min := range slices.Sorted(maps.Keys(tiers)) {
		rate := tiers[min]
		if min <= 0 || int64(min) > limit || !(rate > 0 && rate <= previous) {
			return false
		}
		previous = rate
	}
	return true
}

func epayBands(tiers map[int]float64) []epayBand {
	bands := make([]epayBand, 0, len(tiers))
	starts := slices.Sorted(maps.Keys(tiers))
	limit := min(getMaxTopUpAmount(), int64(common.MaxWalletQuota))
	for i, start := range starts {
		end := limit
		if i+1 < len(starts) {
			end = int64(starts[i+1]) - 1
		}
		bands = append(bands, epayBand{Threshold: start, Min: int64(start), Max: end, Rate: tiers[start]})
	}
	return bands
}

// Keep each tier discoverable even after the admin removes its last preset.
func epayPresets(bands []epayBand, configured []int64) ([]int64, map[int64]float64) {
	discounts := make(map[int64]float64, len(configured))
	for _, band := range bands {
		covered := false
		for _, amount := range configured {
			if amount >= band.Min && amount <= band.Max {
				discounts[amount] = band.Rate
				covered = true
			}
		}
		if !covered {
			discounts[band.Min] = band.Rate
		}
	}
	return slices.Sorted(maps.Keys(discounts)), discounts
}
