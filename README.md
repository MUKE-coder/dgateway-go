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

Cut from monorepo commit `30826d4e8834aaf523d7dfef554bdf24459164e6`.
