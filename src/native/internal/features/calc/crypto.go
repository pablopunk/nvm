package calc

import (
	"strings"
	"time"
)

// Crypto quotes come from CoinGecko's free simple price endpoint, which needs no key. They move fast, so they are
// refreshed after two minutes and labelled stale after fifteen, where fiat quotes are daily.
const (
	cryptoProvider     = "CoinGecko"
	cryptoRefreshAfter = 2 * time.Minute
	cryptoStaleAfter   = 15 * time.Minute
	// cryptoReference is the fiat currency crypto-to-crypto questions are priced through.
	cryptoReference = "USD"
)

// coin is a crypto currency: its ticker, the id the price source knows it by, and the names people call it.
type coin struct {
	code  string
	id    string
	names []string
}

// coinTable lists the coins the calculator prices, the largest by market value.
var coinTable = []coin{
	{"BTC", "bitcoin", []string{"bitcoin", "bitcoins", "btc", "xbt"}},
	{"ETH", "ethereum", []string{"ethereum", "ether"}},
	{"USDT", "tether", []string{"tether"}},
	{"BNB", "binancecoin", []string{"binance", "bnb"}},
	{"XRP", "ripple", []string{"ripple"}},
	{"SOL", "solana", []string{"solana"}},
	{"USDC", "usd-coin", nil},
	{"ADA", "cardano", []string{"cardano"}},
	{"DOGE", "dogecoin", []string{"dogecoin", "doge"}},
	{"TRX", "tron", []string{"tron"}},
	{"AVAX", "avalanche-2", []string{"avalanche"}},
	{"DOT", "polkadot", []string{"polkadot"}},
	{"LINK", "chainlink", []string{"chainlink"}},
	{"LTC", "litecoin", []string{"litecoin"}},
	{"BCH", "bitcoin-cash", nil},
	{"XLM", "stellar", []string{"stellar"}},
	{"ATOM", "cosmos", []string{"cosmos"}},
	{"XMR", "monero", []string{"monero"}},
	{"TON", "the-open-network", []string{"toncoin"}},
	{"SHIB", "shiba-inu", []string{"shiba"}},
	{"UNI", "uniswap", []string{"uniswap"}},
	{"NEAR", "near", nil},
}

// coinsByCode indexes coinTable.
var coinsByCode = indexCoins()

func indexCoins() map[string]coin {
	index := make(map[string]coin, len(coinTable))
	for _, c := range coinTable {
		index[c.code] = c
	}
	return index
}

// isCrypto reports whether code is one of the priced coins.
func isCrypto(code string) bool {
	_, ok := coinsByCode[code]
	return ok
}

// involvesCrypto reports whether either side of a pair is a coin.
func involvesCrypto(source, target string) bool {
	return isCrypto(source) || isCrypto(target)
}

// addCryptoAliases registers each coin's ticker and names with the currency alias table.
func addCryptoAliases(add func(code string, names ...string)) {
	for _, c := range coinTable {
		add(c.code, c.names...)
	}
}

// staleWindowFor is how old a quote of the pair may be before it is stale.
func staleWindowFor(source, target string) time.Duration {
	if involvesCrypto(source, target) {
		return cryptoStaleAfter
	}
	return rateStaleAfter
}

// refreshWindowFor is how old a cached quote of the pair may be before a refresh fetches it again.
func refreshWindowFor(source, target string) time.Duration {
	if involvesCrypto(source, target) {
		return cryptoRefreshAfter
	}
	return rateStaleAfter
}

// pricedPairs lists the pairs that must be cached to answer source to target. A coin and a fiat currency are one
// pair, read in the direction coin to fiat; two coins are each priced in the reference currency.
func pricedPairs(source, target string) []currencyPair {
	switch {
	case isCrypto(source) && isCrypto(target):
		return []currencyPair{{source, cryptoReference}, {target, cryptoReference}}
	case isCrypto(target):
		return []currencyPair{{target, source}}
	}
	return []currencyPair{{source, target}}
}

// cryptoAgeLabel describes a crypto quote's age in minutes, then in the units fiat quotes use.
func cryptoAgeLabel(age time.Duration) string {
	if age < 0 {
		return ""
	}
	minutes := int64(age / time.Minute)
	switch {
	case minutes < 1:
		return "just now"
	case minutes < 60:
		return strings.TrimSpace(formatRawNumber(float64(minutes), 0)) + "m old"
	}
	return ageLabel(age)
}

// formatCryptoAmount writes a coin amount behind its ticker's suffix with up to eight decimals.
func formatCryptoAmount(value float64, code string) string {
	return formatDecimal(value, 0, 8, true) + " " + code
}
