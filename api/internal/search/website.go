package search

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/example/aliexpress-wishlist/api/internal/contracts"
	"golang.org/x/net/html"
	"golang.org/x/sync/singleflight"
	"golang.org/x/time/rate"
)

var (
	pricePattern   = regexp.MustCompile(`(?i)(US\s*\$|\$|\x{20AA}|€|£)\s*([\d,]+(?:\s*\.\s*\d+)?)`)
	soldPattern    = regexp.MustCompile(`(?i)([\d,.]+)\s*([KMB]?)\+?\s*(?:sold|orders?|נמכרו)`)
	ratingPattern  = regexp.MustCompile(`(?:^|[^\d.])([0-5]\.\d)(?:$|[^\d])`)
	itemPattern    = regexp.MustCompile(`/item/(\d+)\.html`)
	productPattern = regexp.MustCompile(`(?i)(?:productIds=|x_object_id(?::|%3A))(\d+)`)
)

type cacheEntry struct {
	created  time.Time
	products []contracts.Product
}

type WebsiteProvider struct {
	baseURL  string
	client   *http.Client
	limiter  *rate.Limiter
	group    singleflight.Group
	mu       sync.Mutex
	cache    map[string]cacheEntry
	primed   bool
	cacheTTL time.Duration
}

func NewWebsiteProvider(baseURL string, timeout time.Duration) *WebsiteProvider {
	jar, _ := cookiejar.New(nil)
	return &WebsiteProvider{
		baseURL:  strings.TrimRight(baseURL, "/"),
		client:   &http.Client{Timeout: timeout, Jar: jar},
		limiter:  rate.NewLimiter(rate.Every(time.Second), 1),
		cache:    make(map[string]cacheEntry),
		cacheTTL: 10 * time.Minute,
	}
}

func (p *WebsiteProvider) Name() string { return "website" }

func (p *WebsiteProvider) SearchURL(query string) string {
	return p.baseURL + "/w/wholesale-" + url.QueryEscape(strings.TrimSpace(query)) + ".html"
}

func (p *WebsiteProvider) Probe(ctx context.Context) error {
	body, err := p.get(ctx, p.baseURL)
	if err != nil {
		return err
	}
	if IsTrafficControl(body) {
		return errors.New("AliExpress requested an interactive traffic check")
	}
	p.mu.Lock()
	p.primed = true
	p.mu.Unlock()
	return nil
}

func (p *WebsiteProvider) Search(ctx context.Context, query string) ([]contracts.Product, error) {
	key := strings.ToLower(strings.TrimSpace(query))
	p.mu.Lock()
	entry, ok := p.cache[key]
	primed := p.primed
	p.mu.Unlock()
	if ok && time.Since(entry.created) < p.cacheTTL {
		return cloneProducts(entry.products), nil
	}

	value, err, _ := p.group.Do(key, func() (any, error) {
		if !primed {
			if err := p.Probe(ctx); err != nil {
				return nil, err
			}
		}
		searchURL := p.SearchURL(query)
		body, err := p.get(ctx, searchURL)
		if err != nil {
			return nil, err
		}
		if IsTrafficControl(body) {
			return nil, &ExternalActionError{
				Message:   "AliExpress is requesting an interactive traffic check from this network.",
				SearchURL: searchURL,
			}
		}
		products, err := ParseSearchHTML(strings.NewReader(body), p.baseURL)
		if err != nil {
			return nil, err
		}
		if len(products) == 0 {
			return nil, fmt.Errorf("AliExpress returned no readable listings")
		}
		p.mu.Lock()
		p.cache[key] = cacheEntry{created: time.Now(), products: cloneProducts(products)}
		p.mu.Unlock()
		return products, nil
	})
	if err != nil {
		return nil, err
	}
	return cloneProducts(value.([]contracts.Product)), nil
}

func (p *WebsiteProvider) get(ctx context.Context, target string) (string, error) {
	if err := p.limiter.Wait(ctx); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.8")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0 Safari/537.36")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AliExpress returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	return string(data), err
}

func IsTrafficControl(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "_____tmd_____/punish") || strings.Contains(lower, "captcha")
}

func ParseSearchHTML(reader io.Reader, baseURL string) ([]contracts.Product, error) {
	doc, err := goquery.NewDocumentFromReader(reader)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	products := make([]contracts.Product, 0)
	doc.Find("a[href]").Each(func(_ int, selection *goquery.Selection) {
		href, _ := selection.Attr("href")
		classes, _ := selection.Attr("class")
		if href == "" || (itemPattern.FindString(href) == "" && productPattern.FindString(href) == "" && !strings.Contains(classes, "search-card-item")) || seen[href] {
			return
		}
		text := nodeText(selection.Get(0))
		priceMatch := pricePattern.FindStringSubmatch(text)
		if len(priceMatch) < 3 {
			return
		}
		title := firstNonEmptyAttr(selection, "title", "aria-label")
		if title == "" {
			title = firstNonEmptyAttr(selection.Find("[title]").First(), "title")
		}
		if title == "" {
			title = firstNonEmptyAttr(selection.Find("img").First(), "alt")
		}
		if title == "" {
			return
		}
		price, parseErr := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(priceMatch[2], ",", ""), " ", ""), 64)
		if parseErr != nil || price <= 0 {
			return
		}
		absolute, parseErr := url.Parse(href)
		if parseErr != nil {
			return
		}
		absolute = base.ResolveReference(absolute)
		currency := currencyCode(strings.ToUpper(strings.ReplaceAll(priceMatch[1], " ", "")))
		sold := 0
		if match := soldPattern.FindStringSubmatch(text); len(match) >= 3 {
			sold = compactNumber(match[1], match[2])
		}
		withoutPrices := pricePattern.ReplaceAllString(text, "")
		var rating *float64
		if match := ratingPattern.FindStringSubmatch(withoutPrices); len(match) >= 2 {
			if parsed, ratingErr := strconv.ParseFloat(match[1], 64); ratingErr == nil {
				rating = &parsed
			}
		}
		var imageURL *string
		image := selection.Find("img").First()
		for _, attr := range []string{"src", "data-src", "data-lazy-src"} {
			if value, exists := image.Attr(attr); exists && value != "" {
				if strings.HasPrefix(value, "//") {
					value = "https:" + value
				}
				imageURL = &value
				break
			}
		}
		seen[href] = true
		products = append(products, contracts.Product{
			Title: strings.Join(strings.Fields(title), " "), URL: absolute.String(), ImageURL: imageURL,
			Price: price, Currency: currency, SoldCount: sold, Rating: rating,
		})
	})
	return products, nil
}

func firstNonEmptyAttr(selection *goquery.Selection, attrs ...string) string {
	for _, attr := range attrs {
		if value, ok := selection.Attr(attr); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func nodeText(node *html.Node) string {
	if node == nil {
		return ""
	}
	parts := make([]string, 0)
	var walk func(*html.Node)
	walk = func(current *html.Node) {
		if current.Type == html.TextNode {
			if value := strings.TrimSpace(current.Data); value != "" {
				parts = append(parts, value)
			}
		}
		for child := current.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(node)
	return strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
}

func compactNumber(number, suffix string) int {
	value, _ := strconv.ParseFloat(strings.ReplaceAll(number, ",", ""), 64)
	multipliers := map[string]float64{"": 1, "K": 1e3, "M": 1e6, "B": 1e9}
	return int(value * multipliers[strings.ToUpper(suffix)])
}

func currencyCode(symbol string) string {
	switch symbol {
	case "$", "US$":
		return "USD"
	case "₪":
		return "ILS"
	case "€":
		return "EUR"
	case "£":
		return "GBP"
	default:
		return symbol
	}
}

func cloneProducts(products []contracts.Product) []contracts.Product {
	result := make([]contracts.Product, len(products))
	copy(result, products)
	return result
}
