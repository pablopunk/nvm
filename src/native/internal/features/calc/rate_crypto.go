package calc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

// cryptoEndpoint is the CoinGecko simple price address. It answers {"<id>": {"<fiat>": price, "last_updated_at":
// seconds}} for the ids and currencies asked.
const cryptoEndpoint = "https://api.coingecko.com/api/v3/simple/price"

// CryptoRateAddress is the address of the price of one coin in one fiat currency.
func CryptoRateAddress(coinID, fiat string) string {
	query := url.Values{}
	query.Set("ids", coinID)
	query.Set("vs_currencies", strings.ToLower(fiat))
	query.Set("include_last_updated_at", "true")
	return cryptoEndpoint + "?" + query.Encode()
}

// fetchCryptoQuote asks CoinGecko for the price of a coin, the pair's source, in the pair's target currency.
func (s *RateService) fetchCryptoQuote(ctx context.Context, fetch RateFetcher, clock Clock, pair currencyPair) (Quote, error) {
	known, ok := coinsByCode[pair.source]
	if !ok {
		return Quote{}, errors.New("not a known coin")
	}
	status, body, err := fetch(ctx, CryptoRateAddress(known.id, pair.target))
	if err != nil {
		return Quote{}, err
	}
	if status < 200 || status > 299 {
		return Quote{}, fmt.Errorf("HTTP %d", status)
	}
	price, updated, err := parseCryptoBody(body, known.id, pair.target, clock.Now())
	if err != nil {
		return Quote{}, err
	}
	return Quote{Rate: price, Provider: cryptoProvider, UpdatedAt: updated, FetchedAt: clock.Now()}, nil
}

// parseCryptoBody reads the price of a coin in a currency and when the source last updated it, or now when it does
// not say.
func parseCryptoBody(body []byte, coinID, fiat string, now time.Time) (float64, time.Time, error) {
	var data map[string]map[string]float64
	if err := json.Unmarshal(body, &data); err != nil {
		return 0, time.Time{}, err
	}
	prices, ok := data[coinID]
	if !ok {
		return 0, time.Time{}, errors.New("no price for the coin")
	}
	price := prices[strings.ToLower(fiat)]
	if !validRate(price) || math.IsInf(price, 0) {
		return 0, time.Time{}, errors.New("invalid price")
	}
	updated := now
	if seconds := prices["last_updated_at"]; seconds > 0 && seconds < 1e11 {
		updated = time.Unix(int64(seconds), 0)
	}
	return price, updated, nil
}

// crossQuote prices a coin in another coin through the reference currency. It is as old as the older of its two
// legs.
func crossQuote(rates Rates, source, target string) (Quote, bool) {
	if !isCrypto(source) || !isCrypto(target) {
		return Quote{}, false
	}
	from, okFrom := quoteFrom(rates, source, cryptoReference)
	to, okTo := quoteFrom(rates, target, cryptoReference)
	if !okFrom || !okTo {
		return Quote{}, false
	}
	older := from
	if to.FetchedAt.Before(from.FetchedAt) {
		older = to
	}
	return Quote{Rate: from.Rate / to.Rate, Provider: cryptoProvider, UpdatedAt: older.UpdatedAt, FetchedAt: older.FetchedAt}, true
}
