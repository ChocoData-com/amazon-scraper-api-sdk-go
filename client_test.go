package amazonscraperapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// newTestClient returns a client pointed at a local server that records the
// last request and answers with the given status and body.
func newTestClient(t *testing.T, status int, body string) (*Client, *http.Request) {
	t.Helper()
	last := &http.Request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*last = *r.Clone(context.Background())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New("asa_test_key", WithBaseURL(srv.URL)), last
}

func expectQuery(t *testing.T, q url.Values, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got := q.Get(k); got != v {
			t.Errorf("query %q = %q, want %q", k, got, v)
		}
	}
}

func TestProductZipCode(t *testing.T) {
	c, last := newTestClient(t, 200, `{"asin":"B09HN3Q81F"}`)
	if _, err := c.Product(context.Background(), ProductParams{Query: "B09HN3Q81F", ZipCode: "10001"}); err != nil {
		t.Fatal(err)
	}
	if last.URL.Path != "/api/v1/amazon/product" {
		t.Errorf("path = %s", last.URL.Path)
	}
	expectQuery(t, last.URL.Query(), map[string]string{"api_key": "asa_test_key", "query": "B09HN3Q81F", "zip_code": "10001"})
}

func TestSearchZipCode(t *testing.T) {
	c, last := newTestClient(t, 200, `{"products":[]}`)
	if _, err := c.Search(context.Background(), SearchParams{Query: "usb c cable", Domain: "co.uk", ZipCode: "SW1A 1AA"}); err != nil {
		t.Fatal(err)
	}
	expectQuery(t, last.URL.Query(), map[string]string{"zip_code": "SW1A 1AA", "domain": "co.uk"})
}

func TestOffers(t *testing.T) {
	c, last := newTestClient(t, 200, `{"asin":"B09HN3Q81F","pages_fetched":2,"offers":[]}`)
	out, err := c.Offers(context.Background(), OffersParams{
		Query: "B09HN3Q81F", Domain: "de", AllPages: true, MaxPages: 2,
		Condition: "new", PrimeOnly: true, ZipCode: "10115",
	})
	if err != nil {
		t.Fatal(err)
	}
	if last.Method != "GET" || last.URL.Path != "/api/v1/amazon/offers" {
		t.Errorf("got %s %s", last.Method, last.URL.Path)
	}
	q := last.URL.Query()
	expectQuery(t, q, map[string]string{
		"query": "B09HN3Q81F", "domain": "de", "all_pages": "true", "max_pages": "2",
		"condition": "new", "prime_only": "true", "zip_code": "10115",
	})
	if q.Has("page") {
		t.Error("page should not be sent when zero")
	}
	if out["pages_fetched"].(float64) != 2 {
		t.Errorf("pages_fetched = %v", out["pages_fetched"])
	}
}

func TestBestsellers(t *testing.T) {
	c, last := newTestClient(t, 200, `{"items":[]}`)
	if _, err := c.Bestsellers(context.Background(), BestsellersParams{Domain: "com", List: "new_releases", Category: "281407", Page: 2}); err != nil {
		t.Fatal(err)
	}
	if last.URL.Path != "/api/v1/amazon/bestsellers" {
		t.Errorf("path = %s", last.URL.Path)
	}
	expectQuery(t, last.URL.Query(), map[string]string{"list": "new_releases", "category": "281407", "page": "2"})
}

func TestBestsellersNoParams(t *testing.T) {
	c, last := newTestClient(t, 200, `{"items":[]}`)
	if _, err := c.Bestsellers(context.Background(), BestsellersParams{}); err != nil {
		t.Fatal(err)
	}
	q := last.URL.Query()
	if len(q) != 1 || q.Get("api_key") == "" {
		t.Errorf("expected only api_key, got %v", q)
	}
}

func TestBestsellerCategories(t *testing.T) {
	c, last := newTestClient(t, 200, `{"subcategories":[]}`)
	if _, err := c.BestsellerCategories(context.Background(), BestsellerCategoriesParams{Domain: "de", Category: "ce-de"}); err != nil {
		t.Fatal(err)
	}
	if last.URL.Path != "/api/v1/amazon/bestsellers/categories" {
		t.Errorf("path = %s", last.URL.Path)
	}
	expectQuery(t, last.URL.Query(), map[string]string{"domain": "de", "category": "ce-de"})
}

func TestLocationUnavailableError(t *testing.T) {
	c, _ := newTestClient(t, 502, `{"error":"location_unavailable","retryable":true}`)
	_, err := c.Offers(context.Background(), OffersParams{Query: "B09HN3Q81F", ZipCode: "10001"})
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("want *Error, got %v", err)
	}
	if apiErr.StatusCode != 502 || apiErr.Code() != "location_unavailable" {
		t.Errorf("got %d %q", apiErr.StatusCode, apiErr.Code())
	}
}
