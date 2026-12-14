# amazon-scraper-api-sdk-go

[![Go Reference](https://pkg.go.dev/badge/github.com/ChocoData-com/amazon-scraper-api-sdk-go.svg)](https://pkg.go.dev/github.com/ChocoData-com/amazon-scraper-api-sdk-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/ChocoData-com/amazon-scraper-api-sdk-go)](https://goreportcard.com/report/github.com/ChocoData-com/amazon-scraper-api-sdk-go)
[![license](https://img.shields.io/github/license/ChocoData-com/amazon-scraper-api-sdk-go)](./LICENSE)

Official Go client for **[Amazon Scraper API](https://www.amazonscraperapi.com/)**. Pay only for successful (2xx) responses: each successful request costs 5 credits and failed requests cost 0. Pricing starts at $0.90 / 1,000 requests (5,000 credits) on pay-as-you-go and drops to a flat **$0.50 / 1,000 requests (5,000 credits)** on Custom plans. The free tier is 1,000 requests (5,000 credits), one time, no card. Products, all sellers' offers, Best Sellers and New Releases charts, keyword search and async batches, for any delivery ZIP or postcode. Idiomatic Go types, context-aware cancellation, works with the standard `net/http` client under the hood.

> **Full docs & endpoint reference:** https://amazonscraperapi.com/docs

## Benchmark (live production, 2026-04)

Measured on our own infrastructure against a 30-query mixed international set:

| Metric | Value |
|---|---|
| Median latency (product, US) | **~2.6 s** |
| P95 latency | **~6 s** |
| P99 latency | ~10.5 s |
| Price | **$0.50 / 1,000 requests (5,000 credits)** on Custom plans |
| Concurrent threads (entry paid plan) | **50** |
| Marketplaces supported | **20+** |
| Billing unit | per successful (2xx) request, 5 credits; failed requests cost 0 |

---

## Install

```bash
go get github.com/ChocoData-com/amazon-scraper-api-sdk-go
```

Requires Go >= 1.21.

## Quick start - single product

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    amz "github.com/ChocoData-com/amazon-scraper-api-sdk-go"
)

func main() {
    client := amz.New(os.Getenv("ASA_API_KEY"))
    ctx := context.Background()

    product, err := client.Product(ctx, amz.ProductParams{
        Query:  "B09HN3Q81F",
        Domain: "com",
    })
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(product["title"])
    // LEGEND COOKWARE 5-Ply Stainless Steel Cookware Set, 14-Piece...
    fmt.Println(product["price"], product["currency"])
    // 549.99 USD
}
```

### Example output (trimmed, ~55 fields in total)

```go
map[string]any{
    "asin":                "B09HN3Q81F",
    "title":               "LEGEND COOKWARE 5-Ply Stainless Steel Cookware Set, 14-Piece...",
    "brand":               "LEGEND COOKWARE",
    "price":               549.99,
    "price_strikethrough": nil,
    "currency":            "USD",
    "rating":              4.5,
    "reviews_count":       865.0, // JSON numbers decode as float64
    "stock":               "In Stock",
    "is_prime":            true,
    "images":              []any{"https://m.media-amazon.com/images/I/71Q3a8JH5NL._AC_SY355_.jpg", "..."},
    "bullet_points":       "5-PLY STAINLESS STEEL COOKWARE HEATS EVENLY - Five layers of steel...",
}
```

Responses are `map[string]any`. Read fields with type assertions, or re-marshal into your own struct with `encoding/json` if you prefer strong typing.

## Keyword search

```go
results, err := client.Search(ctx, amz.SearchParams{
    Query:  "wireless headphones",
    Domain: "co.uk",
    SortBy: "avg_customer_review",
    Pages:  1,
})
if err != nil {
    log.Fatal(err)
}
products, _ := results["products"].([]any)
for _, item := range products {
    p := item.(map[string]any)
    // Sponsored cards have sponsored_position instead of organic_position.
    fmt.Printf("%v. %v - %v\n", p["organic_position"], p["title"], p["price"])
}
```

## All sellers' offers for an ASIN

`Offers` returns every seller's offer from Amazon's offer panel: price, shipping, condition, seller rating, FBA and the Buy Box winner. 10 offers per page, 5 credits per page returned.

```go
o, err := client.Offers(ctx, amz.OffersParams{Query: "B09HN3Q81F", Domain: "com", ZipCode: "10001"})
if err != nil {
    log.Fatal(err)
}
fmt.Println("total offers:", o["total_offers"])
for _, item := range o["offers"].([]any) {
    offer := item.(map[string]any)
    fmt.Println(offer["position"], offer["seller_name"], offer["price"], offer["shipping_price"])
}

// Every page in one request (5 credits per page returned, capped by MaxPages):
all, _ := client.Offers(ctx, amz.OffersParams{Query: "B09HN3Q81F", AllPages: true, MaxPages: 3, Condition: "new"})
fmt.Println(all["pages_fetched"], all["has_more"])
```

Filters: `Condition` (`"new"` or `"used"`), `PrimeOnly`, `Page` (1-based) or `AllPages` with `MaxPages` (1-10).

## Best Sellers and New Releases

`Bestsellers` returns one chart page: 50 ranked products with ASIN, title, price, rating and reviews, plus the category's breadcrumbs and subcategory node ids. 5 credits per page; a partial page (`"partial": true`) is free.

```go
chart, err := client.Bestsellers(ctx, amz.BestsellersParams{Domain: "com", Category: "electronics", Page: 1})
if err != nil {
    log.Fatal(err)
}
for _, item := range chart["items"].([]any) {
    p := item.(map[string]any)
    fmt.Println(p["rank"], p["asin"], p["title"], p["price"])
}

// Hot New Releases, ranks 51-100:
fresh, _ := client.Bestsellers(ctx, amz.BestsellersParams{Domain: "de", List: "new_releases", Category: "ce-de", Page: 2})
```

`Category` takes a browse node id (`"281407"`), a department slug (`"electronics"`), `"slug/node"`, or an Amazon chart URL. Leave it empty for the all-departments page.

### Category ids (free)

`BestsellerCategories` returns departments and subcategories with their node ids. It costs 0 credits and is cached for 24 hours.

```go
root, _ := client.BestsellerCategories(ctx, amz.BestsellerCategoriesParams{Domain: "com"})
for _, item := range root["subcategories"].([]any) {
    c := item.(map[string]any)
    fmt.Println(c["name"], c["slug"], c["node"])
}
```

## Delivery location (ZIP code / postcode)

Set `ZipCode` on `ProductParams`, `SearchParams` or `OffersParams` to get price, Buy Box, stock and delivery dates as a shopper at that address sees them. No extra credits.

```go
p, _ := client.Product(ctx, amz.ProductParams{Query: "B01N5IB20Q", Domain: "com", ZipCode: "96813"})
fmt.Println(p["delivery_location"])
// map[city:HONOLULU country_code:US label:Deliver to Honolulu 96813 source:zip_code zip_code:96813]
```

Supported: `com` (ZIP), `co.uk` (postcode), `de` (PLZ), `fr` (product only), `it`, `es`, `ca`, `com.mx`, `com.br`, `co.jp`, `se`, `pl`, `in`, `sg`. Other marketplaces return 400. If Amazon will not render the requested location you get `502 location_unavailable` (not charged), never data for another address. See the [delivery location guide](https://amazonscraperapi.com/docs/guides/delivery-location).

## Async batch (up to 1,000 ASINs with webhook callback)

```go
batch, err := client.CreateBatch(ctx, amz.BatchCreateParams{
    Endpoint: "amazon.product",
    Items: []map[string]any{
        {"query": "B09HN3Q81F", "domain": "com"},
        {"query": "B000ALVUM6", "domain": "de", "language": "de_DE"},
    },
    WebhookURL: "https://your.server/webhooks/asa",
})
if err != nil {
    log.Fatal(err)
}
fmt.Println("batch id:", batch.ID)
// SAVE THIS. Returned only once.
fmt.Println("webhook secret:", batch.WebhookSignatureSecret)

// Alternative: poll
status, _ := client.GetBatch(ctx, batch.ID)
fmt.Printf("%v / %v processed\n", status["processed_count"], status["total_count"])
```

Batch `Endpoint` can be `amazon.product`, `amazon.search`, `amazon.offers` or `amazon.bestsellers` (bestsellers items take `domain`, `list`, `category`, `page` and no `query`).

## Verifying webhook signatures

Webhooks carry `X-ASA-Signature: sha256=<hmac-hex>` over the raw body:

```go
func asaWebhookHandler(w http.ResponseWriter, r *http.Request) {
    raw, _ := io.ReadAll(r.Body)
    sig := r.Header.Get("X-ASA-Signature")
    if !amz.VerifyWebhookSignature(sig, raw, os.Getenv("WEBHOOK_SECRET")) {
        http.Error(w, "invalid signature", http.StatusUnauthorized)
        return
    }
    var payload map[string]any
    json.Unmarshal(raw, &payload)
    // process payload["results"]
    w.WriteHeader(http.StatusOK)
}
```

## What the API solves for you

Building a production-grade Amazon scraper in-house is a 2-4 week engineering project plus permanent maintenance. This SDK wraps [Amazon Scraper API](https://www.amazonscraperapi.com/), which has already solved:

| Pain point | What we handle |
|---|---|
| **Amazon CAPTCHAs / robot pages** | Auto-retried through a heavier proxy tier (datacenter, residential, premium) |
| **Brittle CSS selectors** | Extractors update as Amazon changes layouts; your code doesn't |
| **20+ marketplaces** | `com`, `co.uk`, `de`, `co.jp`, `com.br`, and more. Marketplace-specific parsing quirks handled. |
| **Country-matched residential IPs** | Auto-routed by TLD |
| **Rotating proxies + anti-fingerprinting** | Handled server-side |
| **Structured JSON output** | Title, price, rating, reviews, variants, seller, images. Parsed. |
| **Batch/async jobs** | 1,000 ASINs submitted, webhook-delivered on completion |

**Time saved:** a greenfield Go Amazon scraper built to this spec takes roughly 80 engineer-hours. This client is 5 minutes.

## Error handling

Non-2xx responses return an `*amz.Error` with `StatusCode`, `Body` (the parsed JSON, or nil if the body was not JSON) and a `Code()` method returning the API's error code. The client does not retry on its own:

```go
product, err := client.Product(ctx, amz.ProductParams{Query: "B09HN3Q81F", Domain: "com"})
if err != nil {
    var ae *amz.Error
    if errors.As(err, &ae) {
        switch ae.Code() {
        case "INSUFFICIENT_CREDITS":
            // top up
        case "RATE_LIMITED":
            time.Sleep(time.Second)
        case "target_unreachable":
            time.Sleep(60 * time.Second) // not charged; retry once
        default:
            return err
        }
    }
}
```

| HTTP | Code | When | Action |
|---|---|---|---|
| 400 | `invalid_params` | Bad `query`/`domain`/`sort_by` | Fix request |
| 401 | `INVALID_API_KEY` | Missing or revoked key | Rotate key |
| 402 | `INSUFFICIENT_CREDITS` | Balance empty | Top up |
| 404 | `product_not_found` | ASIN delisted or not on this marketplace | Drop the ASIN |
| 404 | `category_not_found` | No Best Sellers chart for this category | Check the id with `BestsellerCategories` |
| 429 | `RATE_LIMITED` | Over request-rate budget | Back off, then retry |
| 429 | `CONCURRENCY_LIMIT` | Over plan cap | Drop parallelism |
| 502 | `target_unreachable` | Amazon blocked every internal retry | Retry after 60s or more. Not charged |
| 502 | `extraction_failed` | Unknown layout | Retry later; report `X-Request-Id` if it persists. Not charged |
| 502 | `location_unavailable` | Amazon did not accept the requested `ZipCode` right now | Retry after 60s or more. Not charged |
| 503 | `SERVICE_OVERLOADED` | Global circuit breaker | Honor `Retry-After: 60` |
| 500 | `INTERNAL_ERROR` | Our bug | Report `X-Request-Id` |

The default HTTP timeout is 120s (the API's own ceiling); pass your own client with `amz.WithHTTPClient(&http.Client{Timeout: ...})`.

**Billing:** each successful request costs 5 credits and failed (non-2xx) requests cost 0, so $0.90 / 1,000 requests (5,000 credits) on pay-as-you-go. Offers cost 5 credits per page returned, a Best Sellers page costs 5 credits (partial pages are free), and the categories endpoint is free. `X-Request-Id` on every response.

## Endpoints

| Method | Endpoint | Cost |
|---|---|---|
| `Product` | `GET /api/v1/amazon/product` | 5 credits |
| `Search` | `GET /api/v1/amazon/search` | 5 credits per page |
| `Offers` | `GET /api/v1/amazon/offers` | 5 credits per page returned |
| `Bestsellers` | `GET /api/v1/amazon/bestsellers` | 5 credits per page; partial pages free |
| `BestsellerCategories` | `GET /api/v1/amazon/bestsellers/categories` | free |
| `CreateBatch` / `GetBatch` | `/api/v1/amazon/batch` | per item, as above |

## Get an API key

[app.amazonscraperapi.com](https://app.amazonscraperapi.com). **1,000 free requests (5,000 credits), one time, no credit card required.**

## Links

- **Website:** https://www.amazonscraperapi.com/
- **Docs:** https://amazonscraperapi.com/docs
- **Pricing:** https://amazonscraperapi.com/pricing
- **Node SDK:** [amazon-scraper-api-sdk](https://www.npmjs.com/package/amazon-scraper-api-sdk) · **Python SDK:** [amazonscraperapi-sdk](https://pypi.org/project/amazonscraperapi-sdk/) · **CLI:** [amazon-scraper-api-cli](https://www.npmjs.com/package/amazon-scraper-api-cli) · **MCP server:** [amazon-scraper-api-mcp](https://www.npmjs.com/package/amazon-scraper-api-mcp)

## License

MIT
