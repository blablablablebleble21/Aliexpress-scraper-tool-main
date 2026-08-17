package ranking

import (
	"testing"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

func rating(value float64) *float64 { return &value }

func TestRankBalancesPopularityAndPrice(t *testing.T) {
	products := []contracts.Product{
		{Title: "expensive-popular", Price: 50, SoldCount: 10000, Rating: rating(4.9)},
		{Title: "value", Price: 8, SoldCount: 7000, Rating: rating(4.8)},
		{Title: "cheap-unproven", Price: 2, SoldCount: 1, Rating: rating(3.2)},
	}
	got := Rank(products, 3, nil)
	if got[0].Title != "value" {
		t.Fatalf("expected value product first, got %q", got[0].Title)
	}
}

func TestRankAppliesLimit(t *testing.T) {
	maximum := 15.0
	products := []contracts.Product{
		{Title: "one", Price: 5, SoldCount: 100},
		{Title: "two", Price: 10, SoldCount: 200},
		{Title: "too-much", Price: 30, SoldCount: 1000},
	}
	got := Rank(products, 1, &maximum)
	if len(got) != 1 || got[0].Price > maximum {
		t.Fatalf("price limit not applied: %#v", got)
	}
}

func TestRankHandlesMissingSignalsAndInvalidPrices(t *testing.T) {
	products := []contracts.Product{
		{Title: "missing-signals", Price: 10},
		{Title: "free", Price: 0, SoldCount: 9999, Rating: rating(5)},
		{Title: "negative", Price: -2, SoldCount: 9999, Rating: rating(5)},
	}
	got := Rank(products, 5, nil)
	if len(got) != 1 || got[0].Title != "missing-signals" || got[0].Score != 40 {
		t.Fatalf("unexpected edge-case ranking: %#v", got)
	}
	if products[0].Score != 0 {
		t.Fatal("ranking must not mutate provider results")
	}
}
