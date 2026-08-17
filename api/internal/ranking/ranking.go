package ranking

import (
	"math"
	"sort"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

func Rank(products []contracts.Product, limit int, maxPrice *float64) []contracts.Product {
	candidates := make([]contracts.Product, 0, len(products))
	for _, product := range products {
		if product.Price <= 0 || (maxPrice != nil && product.Price > *maxPrice) {
			continue
		}
		candidates = append(candidates, product)
	}
	if len(candidates) == 0 || limit <= 0 {
		return []contracts.Product{}
	}

	highestOrders := 0.0
	lowestPrice := candidates[0].Price
	for _, product := range candidates {
		highestOrders = math.Max(highestOrders, math.Log1p(float64(product.SoldCount)))
		lowestPrice = math.Min(lowestPrice, product.Price)
	}
	if highestOrders == 0 {
		highestOrders = 1
	}

	for index := range candidates {
		product := &candidates[index]
		orders := math.Log1p(float64(product.SoldCount)) / highestOrders
		rating := 0.0
		if product.Rating != nil {
			rating = math.Max(0, math.Min(1, (*product.Rating-3)/2))
		}
		affordability := lowestPrice / product.Price
		product.Score = math.Round(1000*(100*(0.42*orders+0.18*rating+0.40*affordability))) / 1000
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		if candidates[i].Price != candidates[j].Price {
			return candidates[i].Price < candidates[j].Price
		}
		return candidates[i].SoldCount > candidates[j].SoldCount
	})
	if limit > len(candidates) {
		limit = len(candidates)
	}
	return candidates[:limit]
}
