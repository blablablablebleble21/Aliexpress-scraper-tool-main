package search

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func TestParseSearchHTML(t *testing.T) {
	data, err := os.ReadFile("testdata/search.html")
	if err != nil {
		t.Fatal(err)
	}
	products, err := ParseSearchHTML(strings.NewReader(string(data)), "https://www.aliexpress.com")
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 {
		t.Fatalf("expected 2 products, got %d", len(products))
	}
	if products[0].SoldCount != 2300 || products[0].Currency != "USD" {
		t.Fatalf("bad first product: %#v", products[0])
	}
	if products[1].SoldCount != 5000 || products[1].Currency != "ILS" || products[1].Price != 3.3 {
		t.Fatalf("bad localized product: %#v", products[1])
	}
}

func TestTrafficControl(t *testing.T) {
	if !IsTrafficControl("<script>go('/_____tmd_____/punish')</script>") {
		t.Fatal("expected traffic control")
	}
	if IsTrafficControl("ordinary product page") {
		t.Fatal("unexpected traffic control")
	}
}

func TestWebsiteSearchCachesAndDeduplicatesQueries(t *testing.T) {
	fixture, err := os.ReadFile("testdata/search.html")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		_, _ = w.Write(fixture)
	}))
	defer server.Close()
	provider := NewWebsiteProvider(server.URL, time.Second)
	provider.primed = true
	provider.limiter = rate.NewLimiter(rate.Inf, 1)

	var wait sync.WaitGroup
	for range 6 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			products, searchErr := provider.Search(context.Background(), "USB C cable")
			if searchErr != nil || len(products) != 2 {
				t.Errorf("unexpected search result: %v / %d", searchErr, len(products))
			}
		}()
	}
	wait.Wait()
	if _, err := provider.Search(context.Background(), "usb c cable"); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected one upstream request, got %d", calls.Load())
	}
}

func TestWebsiteSearchReturnsTypedTrafficError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<html>captcha required</html>"))
	}))
	defer server.Close()
	provider := NewWebsiteProvider(server.URL, time.Second)
	provider.primed = true
	provider.limiter = rate.NewLimiter(rate.Inf, 1)
	_, err := provider.Search(context.Background(), "tent")
	var external *ExternalActionError
	if !errors.As(err, &external) || external.SearchURL != provider.SearchURL("tent") {
		t.Fatalf("expected external action error, got %#v", err)
	}
}
