package calc

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// coinQuote builds a cache entry for a coin priced at fetchedAt.
func coinQuote(rate float64, fetchedAt time.Time) Quote {
	return Quote{Rate: rate, Provider: cryptoProvider, UpdatedAt: fetchedAt, FetchedAt: fetchedAt}
}

func TestCryptoQueriesPriceFromCachedQuotes(t *testing.T) {
	clock := clockAt(testNow)
	cache := &memCache{rates: Rates{
		"BTC/USD": coinQuote(67000, testNow.Add(-time.Minute)),
		"ETH/EUR": coinQuote(3000, testNow.Add(-time.Minute)),
		"ETH/USD": coinQuote(3350, testNow.Add(-time.Minute)),
	}}
	c := New(clock, time.UTC, mustRateService(t, fake.NewHTTP(), clock, cache))
	cases := []struct{ query, raw, display string }{
		{"0.5 btc in usd", "33500 USD", "$33,500.00"},
		{"0.5 bitcoin to usd", "33500 USD", "$33,500.00"},
		{"100 eur in eth", "0.03333333 ETH", "0.03333333 ETH"},
		{"2 eth in eur", "6000 EUR", "€6,000.00"},
		{"1 btc in eth", "20 ETH", "20 ETH"},
		{"20 eth to btc", "1 BTC", "1 BTC"},
	}
	for _, tc := range cases {
		got, ok := c.Query(tc.query)
		if !ok || got.Kind != KindRate || got.Raw != tc.raw || got.Display != tc.display {
			t.Errorf("Query(%q) = %+v, %v; want raw %q display %q", tc.query, got, ok, tc.raw, tc.display)
		}
	}
}

func TestCryptoRefreshFetchesCoinGeckoAndStoresTheQuote(t *testing.T) {
	clock := clockAt(testNow)
	h := fake.NewHTTP()
	h.Script(fake.Response{Body: []byte(`{"ethereum":{"eur":3000,"last_updated_at":1780747000}}`)})
	cache := &memCache{}
	c := New(clock, time.UTC, mustRateService(t, h, clock, cache))
	if _, ok := c.Query("100 eur in eth"); ok {
		t.Fatal("answered without a quote")
	}
	if !c.RatesPending() {
		t.Fatal("no pair queued")
	}
	if err := c.Refresh(context.Background(), clock, fetchFrom(h)); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	requests := h.Requests()
	want := "https://api.coingecko.com/api/v3/simple/price?ids=ethereum&include_last_updated_at=true&vs_currencies=eur"
	if len(requests) != 1 || requests[0].URL != want {
		t.Fatalf("requests = %+v, want %s", requests, want)
	}
	if quote := cache.rates["ETH/EUR"]; quote.Rate != 3000 || quote.Provider != cryptoProvider || quote.UpdatedAt.Unix() != 1780747000 {
		t.Fatalf("saved %+v", cache.rates)
	}
	got, ok := c.Query("100 eur in eth")
	if !ok || got.Raw != "0.03333333 ETH" || got.Stale || !strings.Contains(got.Subtitle, "CoinGecko") {
		t.Fatalf("after refresh = %+v, %v", got, ok)
	}
}

func TestCryptoToCryptoIsPricedThroughDollarsWithTwoRequests(t *testing.T) {
	clock := clockAt(testNow)
	h := fake.NewHTTP()
	h.Script(fake.Response{Body: []byte(`{"bitcoin":{"usd":60000}}`)}, fake.Response{Body: []byte(`{"ethereum":{"usd":3000}}`)})
	c := New(clock, time.UTC, mustRateService(t, h, clock, &memCache{}))
	c.Query("1 btc in eth")
	if err := c.Refresh(context.Background(), clock, fetchFrom(h)); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if len(h.Requests()) != 2 {
		t.Fatalf("requests = %+v", h.Requests())
	}
	got, ok := c.Query("1 btc in eth")
	if !ok || got.Raw != "20 ETH" {
		t.Fatalf("1 btc in eth = %+v, %v", got, ok)
	}
}

func TestCryptoQuotesGoStaleAfterFifteenMinutes(t *testing.T) {
	clock := clockAt(testNow)
	cache := &memCache{rates: Rates{
		"BTC/USD": coinQuote(60000, testNow.Add(-14*time.Minute)),
		"ETH/USD": coinQuote(3000, testNow.Add(-20*time.Minute)),
	}}
	c := New(clock, time.UTC, mustRateService(t, fake.NewHTTP(), clock, cache))
	fresh, _ := c.Query("1 btc in usd")
	if fresh.Stale || !strings.HasSuffix(fresh.Subtitle, "· 14m old") {
		t.Errorf("14 minute quote = stale %v, subtitle %q", fresh.Stale, fresh.Subtitle)
	}
	stale, _ := c.Query("1 eth in usd")
	if !stale.Stale || !strings.HasSuffix(stale.Subtitle, "· 20m old") || stale.StaleWindow != cryptoStaleAfter {
		t.Errorf("20 minute quote = stale %v, subtitle %q", stale.Stale, stale.Subtitle)
	}
	found := false
	for _, line := range stale.Detail {
		found = found || (line.Label == "Stale" && line.Value == "cached rate is older than 15 minutes")
	}
	if !found {
		t.Errorf("detail %+v lacks the stale note", stale.Detail)
	}
	fiat := New(clock, time.UTC, mustRateService(t, fake.NewHTTP(), clock, &memCache{rates: Rates{"USD/GBP": fiatQuote(0.8, testNow.Add(-time.Hour))}}))
	if got, _ := fiat.Query("10 usd in gbp"); got.Stale {
		t.Error("an hour old fiat quote is stale")
	}
}

func TestCryptoRefreshSkipsQuotesFetchedWithinTwoMinutes(t *testing.T) {
	clock := clockAt(testNow)
	h := fake.NewHTTP()
	cache := &memCache{rates: Rates{"BTC/USD": coinQuote(60000, testNow.Add(-time.Minute))}}
	c := New(clock, time.UTC, mustRateService(t, h, clock, cache))
	c.Query("1 btc in usd")
	if err := c.Refresh(context.Background(), clock, fetchFrom(h)); err != nil || len(h.Requests()) != 0 {
		t.Fatalf("Refresh = %v with requests %+v", err, h.Requests())
	}
	cache.rates["BTC/USD"] = coinQuote(60000, testNow.Add(-3*time.Minute))
	rates := mustRateService(t, h, clock, cache)
	again := New(clock, time.UTC, rates)
	h.Script(fake.Response{Body: []byte(`{"bitcoin":{"usd":61000}}`)})
	again.Query("1 btc in usd")
	if err := again.Refresh(context.Background(), clock, fetchFrom(h)); err != nil || len(h.Requests()) != 1 {
		t.Fatalf("Refresh = %v with requests %+v", err, h.Requests())
	}
}

func TestParseCryptoBodyRejectsBadPrices(t *testing.T) {
	for _, body := range []string{``, `{}`, `[]`, `{"bitcoin":{}}`, `{"bitcoin":{"usd":0}}`, `{"bitcoin":{"usd":-1}}`, `{"bitcoin":{"eur":5}}`, `{"ethereum":{"usd":5}}`} {
		if _, _, err := parseCryptoBody([]byte(body), "bitcoin", "USD", testNow); err == nil {
			t.Errorf("parseCryptoBody(%q) accepted", body)
		}
	}
	price, updated, err := parseCryptoBody([]byte(`{"bitcoin":{"usd":5.5}}`), "bitcoin", "USD", testNow)
	if err != nil || price != 5.5 || !updated.Equal(testNow) {
		t.Errorf("parseCryptoBody = %v, %v, %v", price, updated, err)
	}
}

func TestCoinNamesAndTickersResolveToCodes(t *testing.T) {
	for alias, want := range map[string]string{"btc": "BTC", "Bitcoin": "BTC", "ether": "ETH", "doge": "DOGE", "Dogecoin": "DOGE", "sol": "SOL", "usdt": "USDT", "avax": "AVAX", "ton": "TON", "euro": "EUR"} {
		if got, ok := currencyForAlias(alias); !ok || got != want {
			t.Errorf("currencyForAlias(%q) = %q, %v; want %q", alias, got, ok, want)
		}
	}
	if len(coinTable) < 20 {
		t.Errorf("only %d coins", len(coinTable))
	}
}
