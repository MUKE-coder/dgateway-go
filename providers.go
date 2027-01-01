package dgateway

import (
	"fmt"
	"sort"
	"strings"
)

// Which provider can move which currency, and in which direction.
//
// Mirrors ProviderCurrencies and ProviderCapabilities in
// apps/api/internal/payments/router.go. Duplicated deliberately: the
// alternative is a network round trip before you can tell someone their
// currency is unsupported, and this table changes about once a year.
//
// The cost of duplicating is drift, so AssertSupported phrases itself as
// advice. If the server disagrees, the server wins and you get its 400.

// Provider slugs.
const (
	ProviderIotec   = "iotec"
	ProviderRelworx = "relworx"
	ProviderStripe  = "stripe"
)

// DefaultProvider is used when a payment names none. Matches the server.
const DefaultProvider = ProviderIotec

// AllProviders lists every provider slug the API accepts.
var AllProviders = []string{ProviderIotec, ProviderRelworx, ProviderStripe}

var providerCurrencies = map[string][]string{
	ProviderIotec: {"UGX"},
	// Uganda, Kenya and Tanzania only. Relworx has no Rwanda rail — RWF was
	// listed once and every RWF payment it attracted was refused upstream,
	// which reads to a customer as an outage rather than "not supported".
	ProviderRelworx: {"UGX", "KES", "TZS"},
	ProviderStripe:  {"USD", "EUR", "GBP", "KES", "UGX"},
}

var providerDirections = map[string][]string{
	ProviderIotec:   {"collect", "disburse"},
	ProviderRelworx: {"collect", "disburse"},
	// Stripe collects only. Payouts exist in the admin flow, not the public API.
	ProviderStripe: {"collect"},
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

// ProviderSupports reports whether a provider handles this currency in this
// direction. Direction is "collect" or "disburse".
func ProviderSupports(provider, currency, direction string) bool {
	currencies, ok := providerCurrencies[provider]
	if !ok {
		return false
	}
	return contains(currencies, strings.ToUpper(currency)) &&
		contains(providerDirections[provider], direction)
}

// ProvidersFor returns every provider that can handle this currency and
// direction, in a stable order.
func ProvidersFor(currency, direction string) []string {
	var out []string
	for _, p := range AllProviders {
		if ProviderSupports(p, currency, direction) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// AssertSupported returns a readable error when a provider cannot do what
// you are about to ask of it, before the request leaves the process.
//
// Worth calling when the provider comes from user input — a dropdown, a
// config file — because the server's 400 says the request was invalid, not
// which of the two fields to change. An empty provider is always fine: that
// asks the server to route.
func AssertSupported(provider, currency, direction string) error {
	if provider == "" {
		return nil
	}
	upper := strings.ToUpper(currency)
	if ProviderSupports(provider, currency, direction) {
		return nil
	}

	known, ok := providerCurrencies[provider]
	if !ok {
		return fmt.Errorf("unknown provider %q: try one of %s", provider, strings.Join(AllProviders, ", "))
	}

	alternatives := ProvidersFor(currency, direction)
	advice := fmt.Sprintf("no provider can %s %s", direction, upper)
	if len(alternatives) > 0 {
		advice = fmt.Sprintf("use %s for %s", strings.Join(alternatives, " or "), upper)
	}
	return fmt.Errorf("%s cannot %s %s (it handles %s for %s): %s",
		provider, direction, upper,
		strings.Join(known, ", "),
		strings.Join(providerDirections[provider], ", "),
		advice)
}

// IsCardProvider reports whether the provider settles by card rather than a
// phone prompt. Worth branching on in a checkout: a card needs Stripe
// Elements and returns immediately; mobile money needs a phone number and
// then a wait while the customer approves a prompt on their handset.
func IsCardProvider(provider string) bool {
	return provider == ProviderStripe
}
