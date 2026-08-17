package search

import (
	"context"
	"fmt"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

type Provider interface {
	Name() string
	Search(context.Context, string) ([]contracts.Product, error)
	SearchURL(string) string
	Probe(context.Context) error
}

type ExternalActionError struct {
	Message   string
	SearchURL string
}

func (e *ExternalActionError) Error() string { return e.Message }

type HybridProvider struct {
	primary  Provider
	fallback Provider
}

func NewHybrid(primary, fallback Provider) *HybridProvider {
	return &HybridProvider{primary: primary, fallback: fallback}
}

func (p *HybridProvider) Name() string {
	if p.fallback == nil {
		return p.primary.Name()
	}
	return fmt.Sprintf("%s+%s", p.primary.Name(), p.fallback.Name())
}

func (p *HybridProvider) Search(ctx context.Context, query string) ([]contracts.Product, error) {
	products, err := p.primary.Search(ctx, query)
	if err == nil || p.fallback == nil {
		return products, err
	}
	return p.fallback.Search(ctx, query)
}

func (p *HybridProvider) SearchURL(query string) string {
	if p.fallback != nil {
		return p.fallback.SearchURL(query)
	}
	return p.primary.SearchURL(query)
}

func (p *HybridProvider) Probe(ctx context.Context) error {
	if err := p.primary.Probe(ctx); err == nil {
		return nil
	}
	if p.fallback != nil {
		return p.fallback.Probe(ctx)
	}
	return fmt.Errorf("provider unavailable")
}
