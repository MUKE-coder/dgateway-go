package dgateway

import (
	"strings"
	"testing"
)

func TestDefaultMatchesTheServerWhichRoutesUGXToIotec(t *testing.T) {
	if DefaultProvider != ProviderIotec {
		t.Fatalf("DefaultProvider = %q, want %q", DefaultProvider, ProviderIotec)
	}
	if !ProviderSupports(ProviderIotec, "UGX", "collect") {
		t.Fatal("iotec should collect UGX")
	}
}

func TestIotecIsUGXOnlySoKESMustNotSilentlyRouteThere(t *testing.T) {
	if ProviderSupports(ProviderIotec, "KES", "collect") {
		t.Fatal("iotec must not claim KES")
	}
	got := ProvidersFor("KES", "collect")
	if strings.Join(got, ",") != "relworx,stripe" {
		t.Fatalf("ProvidersFor(KES) = %v, want [relworx stripe]", got)
	}
}

func TestRelworxHasNoRwandaRail(t *testing.T) {
	if ProviderSupports(ProviderRelworx, "RWF", "collect") {
		t.Fatal("relworx must not claim RWF — every RWF payment it attracted was refused upstream")
	}
	if got := ProvidersFor("RWF", "collect"); len(got) != 0 {
		t.Fatalf("ProvidersFor(RWF) = %v, want none", got)
	}
}

func TestStripeCollectsButCannotDisburseOnThePublicAPI(t *testing.T) {
	if !ProviderSupports(ProviderStripe, "USD", "collect") {
		t.Fatal("stripe should collect USD")
	}
	if ProviderSupports(ProviderStripe, "USD", "disburse") {
		t.Fatal("stripe disburse is not on the public API")
	}
}

func TestCurrencyCaseDoesNotDecideWhetherAPaymentIsAccepted(t *testing.T) {
	if !ProviderSupports(ProviderIotec, "ugx", "collect") {
		t.Fatal("lowercase ugx should be accepted")
	}
}

func TestAssertSupportedNamesTheFixNotJustTheProblem(t *testing.T) {
	err := AssertSupported(ProviderIotec, "KES", "collect")
	if err == nil {
		t.Fatal("expected an error for iotec + KES")
	}
	msg := err.Error()
	for _, want := range []string{"iotec cannot collect KES", "use relworx or stripe for KES"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q is missing %q", msg, want)
		}
	}
}

func TestAssertSupportedStaysQuietWhenNoProviderIsNamed(t *testing.T) {
	if err := AssertSupported("", "KES", "collect"); err != nil {
		t.Fatalf("an empty provider asks the server to route; got %v", err)
	}
}

func TestAssertSupportedSaysSoWhenNothingCanTakeTheCurrency(t *testing.T) {
	err := AssertSupported(ProviderRelworx, "RWF", "collect")
	if err == nil || !strings.Contains(err.Error(), "no provider can collect RWF") {
		t.Fatalf("got %v, want a 'no provider' message", err)
	}
}

func TestUnknownProviderIsNamedAsSuch(t *testing.T) {
	err := AssertSupported("mpesa", "KES", "collect")
	if err == nil || !strings.Contains(err.Error(), `unknown provider "mpesa"`) {
		t.Fatalf("got %v, want an unknown-provider message", err)
	}
}

func TestOnlyStripeNeedsACardForm(t *testing.T) {
	if !IsCardProvider(ProviderStripe) {
		t.Fatal("stripe is the card rail")
	}
	for _, p := range []string{ProviderIotec, ProviderRelworx, ""} {
		if IsCardProvider(p) {
			t.Errorf("%q should not be treated as a card rail", p)
		}
	}
}
