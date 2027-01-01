# dgateway-go

The official Go SDK for [DGateway](https://dgateway.desispay.com) — collect and
disburse mobile money (MTN, Airtel, M-Pesa) and card payments across East Africa
from one API.

Standard library only. Go 1.21+.

```bash
go get github.com/MUKE-coder/dgateway-go
```

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	dgateway "github.com/MUKE-coder/dgateway-go"
)

func main() {
	client := dgateway.New(os.Getenv("DGATEWAY_API_KEY"))

	tx, err := client.Collect(context.Background(), dgateway.CollectParams{
		Amount:      50000, // major units — UGX 50,000, not cents
		Currency:    "UGX",
		PhoneNumber: "0772123456",
		Description: "Order #1042",

		// Optional. Leave it zero and DGateway routes by currency, trying
		// Iotec then Relworx so a dead line fails over. Set it to pin one.
		// See "Choosing a provider" below.
		Provider: dgateway.ProviderIotec,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(tx.Reference, tx.Status) // "DGW-..." "pending"
}
```

`Collect` returns as soon as the prompt has been sent to the handset. The
customer still has to enter their PIN, so **`pending` is the normal, correct
result** — the final outcome arrives by webhook, not in this response.

Every call takes a `context.Context`. Cancel it and the in-flight request stops
with it, which is what makes this safe to call from a request handler.

### Test mode

The key prefix decides everything. `dgw_test_` keys move no money and accept
only the documented test numbers; `dgw_live_` keys charge real people. There is
no separate base URL or mode flag to forget to switch.

```go
client.IsTestMode() // true for a dgw_test_ key
```

## Webhooks

The one-liner, for `net/http`:

```go
mux.Handle("POST /webhooks/dgateway", dgateway.WebhookHandler(
	os.Getenv("DGATEWAY_WEBHOOK_SECRET"),
	func(event *dgateway.WebhookEvent) {
		if event.Status == "completed" {
			fulfil(event.Reference)
		}
	},
))
```

`WebhookHandler` verifies the signature, returns 401 on a bad one, and
**returns 200 as soon as verification passes** — before your callback runs. That
ordering is deliberate: a 500 puts the delivery back in the retry queue, and a
slow handler turns one sale into a retry storm. Do the slow work in a goroutine
or a queue.

If you need the control, verify by hand:

```go
event, err := dgateway.VerifyWebhook(rawBody, r.Header.Get("X-DGateway-Signature"), secret)
if err != nil {
	http.Error(w, "invalid signature", http.StatusUnauthorized)
	return
}
```

Read the body with `io.ReadAll(r.Body)` and verify **those exact bytes**. The
signature covers what DGateway sent; decoding to a struct and re-encoding
changes the bytes, and that is the single most common reason verification
"mysteriously" fails.

## Choosing a provider

| Provider  | Currencies                | Collect | Pay out |
|-----------|---------------------------|---------|---------|
| `iotec`   | UGX                       | Yes     | Yes     |
| `relworx` | UGX, KES, TZS             | Yes     | Yes     |
| `stripe`  | USD, EUR, GBP, KES, UGX   | Yes     | No      |

Omit the provider and DGateway routes by currency, trying Iotec first and
failing over to Relworx if a line is down. Name one and it is used or the
call is refused — no silent substitution, because a payment you routed
deliberately going somewhere else is worse than a clear error.

```go
tx, err := client.Collect(ctx, dgateway.CollectParams{
    Amount: 2500, Currency: "KES", PhoneNumber: phone,
    Provider: dgateway.ProviderRelworx,
})
```

The same table ships with the SDK, so you can check locally instead of
learning from a 400 that does not say which field to change:

```go
dgateway.ProvidersFor("KES", "collect")           // ["relworx" "stripe"]
dgateway.ProvidersFor("RWF", "collect")           // []  — nothing covers Rwanda yet
dgateway.IsCardProvider(dgateway.ProviderStripe)  // true

err := dgateway.AssertSupported("iotec", "KES", "collect")
// iotec cannot collect KES (it handles UGX for collect, disburse):
// use relworx or stripe for KES
```

## Card subscriptions

Mobile money cannot auto-renew: every MTN or Airtel debit needs the customer
to approve a prompt, so those subscriptions notify you and wait. A card stored
with off-session consent is debited each cycle with nobody present.

```go
setup, err := client.SetupSubscriptionCard(ctx, subID)
// hand setup.ClientSecret + setup.StripePublishableKey to Stripe Elements

res, err := client.ConfirmSubscriptionCard(ctx, subID, setup.SetupIntentID)
// res.AutoRenews == true

charge, err := client.ChargeSubscription(ctx, subID, "", "") // no phone number
if charge.RequiresAction { /* ask the customer to re-enter the card */ }
```

The confirm step runs on your server, not in the browser, because the browser
could name a payment method that is not the customer's — the server reads it
back from Stripe and checks it belongs to this subscription.

When a bank demands the cardholder authenticate, the charge returns
`requires_action`. Retrying off-session declines identically every time; the
subscription is parked until the customer re-enters the card.


## Errors

```go
tx, err := client.Collect(ctx, params)

var apiErr *dgateway.Error
if errors.As(err, &apiErr) {
	apiErr.Code       // "INSUFFICIENT_BALANCE"
	apiErr.StatusCode // 400
	apiErr.Retryable() // false — retrying will fail identically
}
```

Timeouts and 5xx responses are retried automatically with exponential backoff
and jitter (twice by default). **4xx is never retried.** A timeout is *not* a
failed payment: the charge may well have reached the provider, so look the
reference up with `GetTransaction` before sending it again.

## API

| Method | What it does |
|---|---|
| `Collect` | Charge a phone |
| `Disburse` | Send money to a phone, or to a bank with `Method: "bank"` |
| `GetTransaction` | Fetch one transaction |
| `ListTransactions` | Paginated list, with the `Meta` block |
| `ListBanks` | Banks available for bank disbursement |
| `VerifyTransaction` | Re-check with the provider (for a missed webhook) |
| `GetBalance` · `ListWallets` | Money in the account |
| `CreateWithdrawal` · `ListWithdrawals` | Payouts |
| `ListWithdrawalPhones` · `AddWithdrawalPhone` · `RemoveWithdrawalPhone` | Saved payout destinations |
| `CreatePlan` · `ListPlans` · `GetPlan` · `UpdatePlan` · `DeletePlan` | Subscription plans |
| `CreateSubscription` · `ListSubscriptions` · `GetSubscription` · `CancelSubscription` · `PauseSubscription` · `ResumeSubscription` · `ChargeSubscription` | Subscriptions |

## Configuration

```go
client := dgateway.New(apiKey,
	dgateway.WithBaseURL("https://dgatewayapi.desispay.com"), // self-hosted only
	dgateway.WithTimeout(30*time.Second),                     // providers are slow
	dgateway.WithMaxRetries(2),
	dgateway.WithHTTPClient(myClient),                        // inject one in tests
)
```

## Links

- [Documentation](https://dgateway.desispay.com/docs/sdks/go)
- [API reference](https://dgateway.desispay.com/docs#api-reference)
- [Test numbers](https://dgateway.desispay.com/docs/sandbox)

MIT

---

## About this repository

This repository is generated. It mirrors `packages/sdk-go` from the DGateway
monorepo, which is the source of truth — pull requests opened here cannot be
merged. Please [open an issue](https://github.com/MUKE-coder/dgateway-go/issues) instead
and the change will be made upstream, then mirrored back on the next release.

Cut from monorepo commit `1163f37a39620fb0e779424814697823386458d8`.
