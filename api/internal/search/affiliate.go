package search

import (
	"context"
	"crypto/hmac"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/example/aliexpress-wishlist/api/internal/contracts"
)

type AffiliateProvider struct {
	endpoint   string
	appKey     string
	appSecret  string
	trackingID string
	currency   string
	country    string
	client     *http.Client
}

func NewAffiliateProvider(endpoint, appKey, appSecret, trackingID, currency, country string, timeout time.Duration) *AffiliateProvider {
	return &AffiliateProvider{
		endpoint: endpoint, appKey: appKey, appSecret: appSecret, trackingID: trackingID,
		currency: currency, country: country, client: &http.Client{Timeout: timeout},
	}
}

func (p *AffiliateProvider) Name() string { return "affiliate" }
func (p *AffiliateProvider) SearchURL(query string) string {
	return "https://www.aliexpress.com/w/wholesale-" + url.QueryEscape(query) + ".html"
}

func (p *AffiliateProvider) Probe(ctx context.Context) error {
	if p.appKey == "" || p.appSecret == "" {
		return fmt.Errorf("AliExpress Affiliate API credentials are not configured")
	}
	return nil
}

func (p *AffiliateProvider) Search(ctx context.Context, query string) ([]contracts.Product, error) {
	if err := p.Probe(ctx); err != nil {
		return nil, err
	}
	params := map[string]string{
		"method":          "aliexpress.affiliate.product.query",
		"app_key":         p.appKey,
		"sign_method":     "hmac",
		"timestamp":       time.Now().In(time.FixedZone("GMT+8", 8*60*60)).Format("2006-01-02 15:04:05"),
		"format":          "json",
		"v":               "2.0",
		"simplify":        "false",
		"keywords":        query,
		"page_no":         "1",
		"page_size":       "50",
		"target_currency": defaultString(p.currency, "USD"),
		"target_language": "EN",
		"ship_to_country": defaultString(p.country, "US"),
		"fields":          "product_title,product_detail_url,product_main_image_url,target_sale_price,target_sale_price_currency,lastest_volume,evaluate_rate",
	}
	if p.trackingID != "" {
		params["tracking_id"] = p.trackingID
	}
	params["sign"] = signTOP(params, p.appSecret)
	form := url.Values{}
	for key, value := range params {
		form.Set(key, value)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Affiliate API returned HTTP %d", resp.StatusCode)
	}
	var envelope affiliateEnvelope
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return nil, err
	}
	if envelope.Error.Code != 0 {
		return nil, fmt.Errorf("Affiliate API error %d: %s", envelope.Error.Code, envelope.Error.Message)
	}
	result := envelope.Response.RespResult
	if result.Code != 200 {
		return nil, fmt.Errorf("Affiliate API response %d: %s", result.Code, result.Message)
	}
	products := make([]contracts.Product, 0, len(result.Result.Products.Product))
	for _, item := range result.Result.Products.Product {
		price, err := strconv.ParseFloat(item.Price, 64)
		if err != nil || price <= 0 || item.URL == "" {
			continue
		}
		var rating *float64
		if rateValue, err := strconv.ParseFloat(strings.TrimSuffix(item.EvaluateRate, "%"), 64); err == nil {
			value := rateValue / 20
			rating = &value
		}
		var image *string
		if item.ImageURL != "" {
			image = &item.ImageURL
		}
		products = append(products, contracts.Product{
			Title: item.Title, URL: item.URL, ImageURL: image, Price: price,
			Currency: defaultString(item.Currency, p.currency), SoldCount: item.Volume, Rating: rating,
		})
	}
	return products, nil
}

func signTOP(params map[string]string, secret string) string {
	keys := make([]string, 0, len(params))
	for key := range params {
		if key != "sign" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var payload strings.Builder
	for _, key := range keys {
		payload.WriteString(key)
		payload.WriteString(params[key])
	}
	mac := hmac.New(md5.New, []byte(secret))
	_, _ = mac.Write([]byte(payload.String()))
	return strings.ToUpper(hex.EncodeToString(mac.Sum(nil)))
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

type affiliateEnvelope struct {
	Response struct {
		RespResult struct {
			Code    int    `json:"resp_code"`
			Message string `json:"resp_msg"`
			Result  struct {
				Products struct {
					Product []struct {
						Title        string `json:"product_title"`
						URL          string `json:"product_detail_url"`
						ImageURL     string `json:"product_main_image_url"`
						Price        string `json:"target_sale_price"`
						Currency     string `json:"target_sale_price_currency"`
						Volume       int    `json:"lastest_volume"`
						EvaluateRate string `json:"evaluate_rate"`
					} `json:"product"`
				} `json:"products"`
			} `json:"result"`
		} `json:"resp_result"`
	} `json:"aliexpress_affiliate_product_query_response"`
	Error struct {
		Code    int    `json:"code"`
		Message string `json:"msg"`
	} `json:"error_response"`
}
