// Package amazonscraperapi is the official Go client for
// https://amazonscraperapi.com.
//
// Usage:
//
//	client := amazonscraperapi.New("asa_live_...")
//	product, err := client.Product(context.Background(), amazonscraperapi.ProductParams{
//	    Query:  "B09HN3Q81F",
//	    Domain: "com",
//	})
package amazonscraperapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// DefaultBaseURL is the production API base URL.
const DefaultBaseURL = "https://api.amazonscraperapi.com"

// Client is a thread-safe client for the Amazon Scraper API.
type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

// Option configures the Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL (useful for testing).
func WithBaseURL(baseURL string) Option {
	return func(c *Client) { c.baseURL = baseURL }
}

// WithHTTPClient supplies a custom *http.Client for connection pooling / timeouts.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) { c.http = httpClient }
}

// New creates a client. Panics if apiKey is empty.
func New(apiKey string, opts ...Option) *Client {
	if apiKey == "" {
		panic("amazonscraperapi: apiKey is required")
	}
	c := &Client{
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
		// 120s: the API's own ceiling. Slow but successful scrapes can take 70s+.
		http: &http.Client{Timeout: 120 * time.Second},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Error is returned on non-2xx responses. Body is nil when the response was
// not JSON (for example a proxy or CDN error page in between).
type Error struct {
	StatusCode int
	Body       map[string]any
}

// Code returns the error code from the body, e.g. "target_unreachable" or
// "INSUFFICIENT_CREDITS", or "" if there is none. The API returns two shapes:
// {"error": "code"} for scrape outcomes and {"error": {"code": "..."}} for
// account and limit errors.
func (e *Error) Code() string {
	switch v := e.Body["error"].(type) {
	case string:
		return v
	case map[string]any:
		if c, ok := v["code"].(string); ok {
			return c
		}
	}
	return ""
}

func (e *Error) Error() string {
	if code := e.Code(); code != "" {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, code)
	}
	return fmt.Sprintf("HTTP %d", e.StatusCode)
}

// ProductParams for the /v1/amazon/product endpoint.
type ProductParams struct {
	Query    string `json:"query"`
	Domain   string `json:"domain,omitempty"`
	Language string `json:"language,omitempty"`
	AddHTML  bool   `json:"add_html,omitempty"`
	// ZipCode sets the delivery location: price, Buy Box, stock and delivery
	// dates as a shopper at this postal code sees them. US ZIP ("10001"), UK
	// postcode ("SW1A 1AA"), DE PLZ ("10115"); also fr, it, es, ca, com.mx,
	// com.br, co.jp, se, pl, in, sg. No extra credits.
	ZipCode string `json:"zip_code,omitempty"`
}

// SearchParams for the /v1/amazon/search endpoint.
type SearchParams struct {
	Query     string `json:"query"`
	Domain    string `json:"domain,omitempty"`
	SortBy    string `json:"sort_by,omitempty"`
	StartPage int    `json:"start_page,omitempty"`
	Pages     int    `json:"pages,omitempty"`
	// ZipCode sets the delivery location (not available for search on amazon.fr).
	ZipCode string `json:"zip_code,omitempty"`
}

// OffersParams for the /v1/amazon/offers endpoint: every seller's offer for
// one ASIN, 10 per page, 5 credits per page returned.
type OffersParams struct {
	Query  string `json:"query"` // the 10-character ASIN
	Domain string `json:"domain,omitempty"`
	// Page is the 1-based offers page. Not combinable with AllPages.
	Page int `json:"page,omitempty"`
	// AllPages fetches every page up to MaxPages in one request.
	AllPages bool `json:"all_pages,omitempty"`
	// MaxPages caps AllPages (1-10, API default 10) and the credits reserved.
	MaxPages int `json:"max_pages,omitempty"`
	// Condition is "new" or "used".
	Condition string `json:"condition,omitempty"`
	PrimeOnly bool   `json:"prime_only,omitempty"`
	ZipCode   string `json:"zip_code,omitempty"`
}

// BestsellersParams for the /v1/amazon/bestsellers endpoint: one page (50
// ranks) of a Best Sellers or New Releases chart. 5 credits per page; partial
// pages are free.
type BestsellersParams struct {
	Domain string `json:"domain,omitempty"`
	// List is "best_sellers" (API default) or "new_releases".
	List string `json:"list,omitempty"`
	// Category is a browse node id ("281407"), a department slug
	// ("electronics"), "slug/node", or an Amazon chart URL. Empty for the
	// all-departments page.
	Category string `json:"category,omitempty"`
	// Page is 1 (ranks 1-50, API default) or 2 (ranks 51-100).
	Page    int    `json:"page,omitempty"`
	Country string `json:"country,omitempty"`
}

// BestsellerCategoriesParams for /v1/amazon/bestsellers/categories (free,
// cached 24 h).
type BestsellerCategoriesParams struct {
	Domain   string `json:"domain,omitempty"`
	List     string `json:"list,omitempty"`
	Category string `json:"category,omitempty"`
	Country  string `json:"country,omitempty"`
}

// BatchCreateParams creates a new async batch job.
type BatchCreateParams struct {
	Endpoint   string           `json:"endpoint"`
	Items      []map[string]any `json:"items"`
	WebhookURL string           `json:"webhook_url,omitempty"`
}

// BatchCreateResponse is returned from CreateBatch.
type BatchCreateResponse struct {
	ID                     string `json:"id"`
	Status                 string `json:"status"`
	TotalCount             int    `json:"total_count"`
	CreatedAt              string `json:"created_at"`
	WebhookSignatureSecret string `json:"webhook_signature_secret,omitempty"`
	PollURL                string `json:"poll_url"`
}

// Product calls GET /v1/amazon/product and returns the raw JSON as a map.
// For strongly-typed fields, unmarshal the returned bytes into your own struct.
func (c *Client) Product(ctx context.Context, p ProductParams) (map[string]any, error) {
	q := url.Values{}
	q.Set("query", p.Query)
	if p.Domain != "" {
		q.Set("domain", p.Domain)
	}
	if p.Language != "" {
		q.Set("language", p.Language)
	}
	if p.AddHTML {
		q.Set("add_html", "true")
	}
	setIf(q, "zip_code", p.ZipCode)
	return c.doJSON(ctx, "GET", "/api/v1/amazon/product", q, nil)
}

// Search calls GET /v1/amazon/search.
func (c *Client) Search(ctx context.Context, p SearchParams) (map[string]any, error) {
	q := url.Values{}
	q.Set("query", p.Query)
	if p.Domain != "" {
		q.Set("domain", p.Domain)
	}
	if p.SortBy != "" {
		q.Set("sort_by", p.SortBy)
	}
	if p.StartPage > 0 {
		q.Set("start_page", fmt.Sprintf("%d", p.StartPage))
	}
	if p.Pages > 0 {
		q.Set("pages", fmt.Sprintf("%d", p.Pages))
	}
	setIf(q, "zip_code", p.ZipCode)
	return c.doJSON(ctx, "GET", "/api/v1/amazon/search", q, nil)
}

// Offers calls GET /v1/amazon/offers: all sellers' offers for one ASIN
// (5 credits per page returned).
func (c *Client) Offers(ctx context.Context, p OffersParams) (map[string]any, error) {
	q := url.Values{}
	q.Set("query", p.Query)
	setIf(q, "domain", p.Domain)
	if p.Page > 0 {
		q.Set("page", fmt.Sprintf("%d", p.Page))
	}
	if p.AllPages {
		q.Set("all_pages", "true")
	}
	if p.MaxPages > 0 {
		q.Set("max_pages", fmt.Sprintf("%d", p.MaxPages))
	}
	setIf(q, "condition", p.Condition)
	if p.PrimeOnly {
		q.Set("prime_only", "true")
	}
	setIf(q, "zip_code", p.ZipCode)
	return c.doJSON(ctx, "GET", "/api/v1/amazon/offers", q, nil)
}

// Bestsellers calls GET /v1/amazon/bestsellers: one Best Sellers or New
// Releases chart page (5 credits; partial pages are free).
func (c *Client) Bestsellers(ctx context.Context, p BestsellersParams) (map[string]any, error) {
	q := url.Values{}
	setIf(q, "domain", p.Domain)
	setIf(q, "list", p.List)
	setIf(q, "category", p.Category)
	if p.Page > 0 {
		q.Set("page", fmt.Sprintf("%d", p.Page))
	}
	setIf(q, "country", p.Country)
	return c.doJSON(ctx, "GET", "/api/v1/amazon/bestsellers", q, nil)
}

// BestsellerCategories calls GET /v1/amazon/bestsellers/categories: department
// slugs and subcategory node ids. Free, cached 24 h.
func (c *Client) BestsellerCategories(ctx context.Context, p BestsellerCategoriesParams) (map[string]any, error) {
	q := url.Values{}
	setIf(q, "domain", p.Domain)
	setIf(q, "list", p.List)
	setIf(q, "category", p.Category)
	setIf(q, "country", p.Country)
	return c.doJSON(ctx, "GET", "/api/v1/amazon/bestsellers/categories", q, nil)
}

func setIf(q url.Values, key, value string) {
	if value != "" {
		q.Set(key, value)
	}
}

// CreateBatch starts a new async batch job.
func (c *Client) CreateBatch(ctx context.Context, p BatchCreateParams) (*BatchCreateResponse, error) {
	raw, err := c.doJSON(ctx, "POST", "/api/v1/amazon/batch", nil, p)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(raw)
	var out BatchCreateResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetBatch polls the status of a batch.
func (c *Client) GetBatch(ctx context.Context, id string) (map[string]any, error) {
	return c.doJSON(ctx, "GET", "/api/v1/amazon/batch/"+url.PathEscape(id), nil, nil)
}

// VerifyWebhookSignature returns true if the X-ASA-Signature header matches.
func VerifyWebhookSignature(signatureHeader string, rawBody []byte, secret string) bool {
	if signatureHeader == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signatureHeader), []byte(expected))
}

func (c *Client) doJSON(ctx context.Context, method, path string, q url.Values, body any) (map[string]any, error) {
	u, _ := url.Parse(c.baseURL + path)
	// Auth travels in the query string (?api_key=) - the documented approach.
	if q == nil {
		q = url.Values{}
	}
	q.Set("api_key", c.apiKey)
	u.RawQuery = q.Encode()
	var buf io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		buf = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "amazonscraperapi-go/0.2.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var out map[string]any
	decodeErr := json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Keep the status even when the body is not JSON.
		return nil, &Error{StatusCode: resp.StatusCode, Body: out}
	}
	if decodeErr != nil {
		return nil, errors.New("failed to decode response body: " + decodeErr.Error())
	}
	return out, nil
}
