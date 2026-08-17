package main

import (
	"context"
	"testing"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

type selectionStub struct{}

func (selectionStub) Name() string { return "website" }
func (selectionStub) Search(context.Context, string) ([]contracts.Product, error) {
	return nil, nil
}
func (selectionStub) SearchURL(string) string     { return "https://example.test" }
func (selectionStub) Probe(context.Context) error { return nil }

func TestProviderSelection(t *testing.T) {
	website := selectionStub{}
	t.Setenv("ALIEXPRESS_PROVIDER", "auto")
	t.Setenv("ALIEXPRESS_APP_KEY", "")
	t.Setenv("ALIEXPRESS_APP_SECRET", "")
	if got := chooseProvider(website); got.Name() != "website" {
		t.Fatalf("expected website fallback, got %s", got.Name())
	}

	t.Setenv("ALIEXPRESS_APP_KEY", "key")
	t.Setenv("ALIEXPRESS_APP_SECRET", "secret")
	if got := chooseProvider(website); got.Name() != "affiliate+website" {
		t.Fatalf("expected hybrid auto provider, got %s", got.Name())
	}

	t.Setenv("ALIEXPRESS_PROVIDER", "website")
	if got := chooseProvider(website); got.Name() != "website" {
		t.Fatalf("expected forced website provider, got %s", got.Name())
	}
}
