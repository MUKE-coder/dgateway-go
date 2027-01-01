// Package dgateway is the official Go client for the DGateway payments API:
// one endpoint to collect and disburse across MTN, Airtel, M-Pesa and cards
// in East Africa.
//
// The zero value is not usable; construct a client with New:
//
//	client := dgateway.New(os.Getenv("DGATEWAY_API_KEY"))
//	txn, err := client.Collect(ctx, dgateway.CollectParams{
//		Amount:      50000,
//		Currency:    "UGX",
//		PhoneNumber: "256771234567",
//	})
//
// Collect returns as soon as the provider accepts the request, with status
// "pending": the customer still has to approve the prompt on their handset.
// The final outcome arrives at your webhook endpoint, which is why every
// integration needs one — polling is a fallback, not the design.
package dgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the hosted API. Override only for self-hosted installs.
const DefaultBaseURL = "https://dgatewayapi.desispay.com"

const userAgent = "dgateway-go/0.1.0"

// Client talks to the DGateway API. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	maxRetries int
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL points the client at a different installation.
func WithBaseURL(u string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") }
}

// WithHTTPClient supplies your own *http.Client — for a custom transport,
// a proxy, or a shorter timeout.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.httpClient = h }
}

// WithTimeout caps how long a single request may take. Mobile money
// providers are slow, so the default is a deliberately generous 30s; a
// timeout does not mean the payment failed, only that the answer was late.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		// Copy rather than mutate: the caller's own client may be shared.
		clone := *c.httpClient
		clone.Timeout = d
		c.httpClient = &clone
	}
}

// WithMaxRetries sets how many times a retryable failure (timeout, 429, 5xx)
// is re-sent. A 4xx is never retried: it fails identically every time.
func WithMaxRetries(n int) Option {
	return func(c *Client) { c.maxRetries = n }
}

// New returns a client for the given secret key. The key's prefix
// (dgw_test_ or dgw_live_) is what decides whether real money moves — there
// is no separate sandbox host or mode flag to forget to set.
func New(apiKey string, opts ...Option) *Client {
	c := &Client{
		apiKey:  apiKey,
		baseURL: DefaultBaseURL,
		// Mobile money providers are slow; 30s is deliberately generous.
		httpClient: &http.Client{Timeout: 30 * time.Second},
		maxRetries: 2,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// IsTestMode reports whether this client is using a test key, so your own
// code can refuse to show a live-looking receipt for a test payment.
func (c *Client) IsTestMode() bool {
	return strings.HasPrefix(c.apiKey, "dgw_test_")
}

// ── Payments ────────────────────────────────────────────────────────────

// Collect charges a customer's phone. The returned transaction is "pending"
// until the customer approves the prompt; watch for the webhook.
func (c *Client) Collect(ctx context.Context, p CollectParams) (*Transaction, error) {
	var txn Transaction
	err := c.do(ctx, http.MethodPost, "/v1/payments/collect", p, nil, &txn)
	return &txn, err
}

// Disburse sends money out, to a phone or — with Method "bank" — to a bank
// account identified by BankID or BankCode.
func (c *Client) Disburse(ctx context.Context, p DisburseParams) (*Transaction, error) {
	var txn Transaction
	err := c.do(ctx, http.MethodPost, "/v1/payments/disburse", p, nil, &txn)
	return &txn, err
}

// GetTransaction fetches one transaction by the reference returned from
// Collect or Disburse.
func (c *Client) GetTransaction(ctx context.Context, reference string) (*Transaction, error) {
	var txn Transaction
	err := c.do(ctx, http.MethodGet, "/v1/payments/transactions/"+url.PathEscape(reference), nil, nil, &txn)
	return &txn, err
}

// ListTransactions returns a page of transactions, newest first.
func (c *Client) ListTransactions(ctx context.Context, p ListTransactionsParams) (*TransactionPage, error) {
	var page TransactionPage
	err := c.doRaw(ctx, http.MethodGet, "/v1/payments/transactions", nil, p.query(), &page)
	return &page, err
}

// ListBanks returns the banks available for bank-transfer disbursement. Pass
// a bank's ProviderBankID back as DisburseParams.BankID.
func (c *Client) ListBanks(ctx context.Context) ([]Bank, error) {
	var banks []Bank
	err := c.do(ctx, http.MethodGet, "/v1/payments/banks", nil, nil, &banks)
	return banks, err
}

// VerifyTransaction asks the server to re-check a transaction with the
// provider. Use it when a webhook was missed; it does not replace them.
func (c *Client) VerifyTransaction(ctx context.Context, reference string) (*Transaction, error) {
	var txn Transaction
	err := c.do(ctx, http.MethodPost, "/v1/webhooks/verify", map[string]string{"reference": reference}, nil, &txn)
	return &txn, err
}

// ── Money in the account ────────────────────────────────────────────────

// GetBalance returns the app's collected, frozen and withdrawable totals.
func (c *Client) GetBalance(ctx context.Context) (*Balance, error) {
	var b Balance
	err := c.do(ctx, http.MethodGet, "/v1/balance", nil, nil, &b)
	return &b, err
}

// ListWallets returns the per-provider wallet balances.
func (c *Client) ListWallets(ctx context.Context) ([]Wallet, error) {
	var w []Wallet
	err := c.do(ctx, http.MethodGet, "/v1/wallets", nil, nil, &w)
	return w, err
}

// CreateWithdrawal requests a payout of collected funds.
func (c *Client) CreateWithdrawal(ctx context.Context, p WithdrawalParams) (*Withdrawal, error) {
	var w Withdrawal
	err := c.do(ctx, http.MethodPost, "/v1/withdrawals", p, nil, &w)
	return &w, err
}

// ListWithdrawals returns a page of payout requests.
func (c *Client) ListWithdrawals(ctx context.Context, page, pageSize int) (*WithdrawalPage, error) {
	q := url.Values{}
	if page > 0 {
		q.Set("page", fmt.Sprint(page))
	}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprint(pageSize))
	}
	var out WithdrawalPage
	err := c.doRaw(ctx, http.MethodGet, "/v1/withdrawals", nil, q, &out)
	return &out, err
}

// ListWithdrawalPhones returns the numbers this app may pay out to.
func (c *Client) ListWithdrawalPhones(ctx context.Context) ([]WithdrawalPhone, error) {
	var phones []WithdrawalPhone
	err := c.do(ctx, http.MethodGet, "/v1/withdrawal-phones", nil, nil, &phones)
	return phones, err
}

// AddWithdrawalPhone registers a new payout destination.
func (c *Client) AddWithdrawalPhone(ctx context.Context, phoneNumber, label string) (*WithdrawalPhone, error) {
	var p WithdrawalPhone
	body := map[string]string{"phone_number": phoneNumber}
	if label != "" {
		body["label"] = label
	}
	err := c.do(ctx, http.MethodPost, "/v1/withdrawal-phones", body, nil, &p)
	return &p, err
}

// RemoveWithdrawalPhone deletes a payout destination.
func (c *Client) RemoveWithdrawalPhone(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/v1/withdrawal-phones/%d", id), nil, nil, nil)
}

// ── Subscriptions ───────────────────────────────────────────────────────

// CreatePlan defines a recurring price customers can be subscribed to.
func (c *Client) CreatePlan(ctx context.Context, p CreatePlanParams) (*Plan, error) {
	var plan Plan
	err := c.do(ctx, http.MethodPost, "/v1/subscriptions/plans", p, nil, &plan)
	return &plan, err
}

// ListPlans returns every plan on the app.
func (c *Client) ListPlans(ctx context.Context) ([]Plan, error) {
	var plans []Plan
	err := c.do(ctx, http.MethodGet, "/v1/subscriptions/plans", nil, nil, &plans)
	return plans, err
}

// GetPlan fetches one plan.
func (c *Client) GetPlan(ctx context.Context, id int64) (*Plan, error) {
	var plan Plan
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v1/subscriptions/plans/%d", id), nil, nil, &plan)
	return &plan, err
}

// UpdatePlan changes a plan. Existing subscriptions keep their agreed price.
func (c *Client) UpdatePlan(ctx context.Context, id int64, p CreatePlanParams) (*Plan, error) {
	var plan Plan
	err := c.do(ctx, http.MethodPut, fmt.Sprintf("/v1/subscriptions/plans/%d", id), p, nil, &plan)
	return &plan, err
}

// DeletePlan removes a plan.
func (c *Client) DeletePlan(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, fmt.Sprintf("/v1/subscriptions/plans/%d", id), nil, nil, nil)
}

// CreateSubscription puts a customer on a plan.
func (c *Client) CreateSubscription(ctx context.Context, p CreateSubscriptionParams) (*Subscription, error) {
	var sub Subscription
	err := c.do(ctx, http.MethodPost, "/v1/subscriptions", p, nil, &sub)
	return &sub, err
}

// ListSubscriptions returns a page of subscriptions.
func (c *Client) ListSubscriptions(ctx context.Context, page, pageSize int, status string) (*SubscriptionPage, error) {
	q := url.Values{}
	if page > 0 {
		q.Set("page", fmt.Sprint(page))
	}
	if pageSize > 0 {
		q.Set("page_size", fmt.Sprint(pageSize))
	}
	if status != "" {
		q.Set("status", status)
	}
	var out SubscriptionPage
	err := c.doRaw(ctx, http.MethodGet, "/v1/subscriptions", nil, q, &out)
	return &out, err
}

// GetSubscription fetches one subscription.
func (c *Client) GetSubscription(ctx context.Context, id int64) (*Subscription, error) {
	var sub Subscription
	err := c.do(ctx, http.MethodGet, fmt.Sprintf("/v1/subscriptions/%d", id), nil, nil, &sub)
	return &sub, err
}

// CancelSubscription ends a subscription at the end of its current cycle.
func (c *Client) CancelSubscription(ctx context.Context, id int64) (*Subscription, error) {
	return c.subscriptionAction(ctx, id, "cancel")
}

// PauseSubscription suspends billing without cancelling.
func (c *Client) PauseSubscription(ctx context.Context, id int64) (*Subscription, error) {
	return c.subscriptionAction(ctx, id, "pause")
}

// ResumeSubscription restarts a paused subscription.
func (c *Client) ResumeSubscription(ctx context.Context, id int64) (*Subscription, error) {
	return c.subscriptionAction(ctx, id, "resume")
}

func (c *Client) subscriptionAction(ctx context.Context, id int64, action string) (*Subscription, error) {
	var sub Subscription
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v1/subscriptions/%d/%s", id, action), nil, nil, &sub)
	return &sub, err
}

// ChargeSubscription bills a cycle now — for example to retry a renewal
// that failed because the customer had no balance.
//
// phoneNumber is required for mobile money, because MTN and Airtel will not
// debit anyone who has not just approved a prompt. Pass "" for a card-backed
// subscription: the stored card is charged off-session and no phone is
// involved at all.
func (c *Client) ChargeSubscription(ctx context.Context, id int64, phoneNumber, provider string) (*SubscriptionCharge, error) {
	body := map[string]string{}
	if phoneNumber != "" {
		body["phone_number"] = phoneNumber
	}
	if provider != "" {
		body["provider"] = provider
	}
	var charge SubscriptionCharge
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v1/subscriptions/%d/charge", id), body, nil, &charge)
	return &charge, err
}

// SetupSubscriptionCard opens a Stripe SetupIntent so a customer can store
// a card that later cycles are billed against automatically.
//
// Mobile money cannot do this — every debit needs the customer to approve a
// prompt, so those subscriptions stay notify-and-wait. Saving a card here
// switches the subscription to charging itself each cycle.
//
// Three steps, because the card never touches your server:
//
//  1. SetupSubscriptionCard → ClientSecret
//  2. the customer enters the card into Stripe Elements in the browser
//  3. ConfirmSubscriptionCard with the setup intent id
//
// Step 3 is not a formality: the server reads the payment method back from
// Stripe rather than trusting what the browser reports, so a client cannot
// attach a card that is not theirs.
func (c *Client) SetupSubscriptionCard(ctx context.Context, id int64) (*CardSetup, error) {
	var out CardSetup
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v1/subscriptions/%d/card-setup", id), nil, nil, &out)
	return &out, err
}

// ConfirmSubscriptionCard stores the card the customer just entered and
// turns on automatic billing.
func (c *Client) ConfirmSubscriptionCard(ctx context.Context, id int64, setupIntentID string) (*CardSetupResult, error) {
	var out CardSetupResult
	body := map[string]string{"setup_intent_id": setupIntentID}
	err := c.do(ctx, http.MethodPost, fmt.Sprintf("/v1/subscriptions/%d/card-setup/confirm", id), body, nil, &out)
	return &out, err
}

// RemoveSubscriptionCard drops the stored card. The subscription goes back
// to needing the customer to approve each payment.
func (c *Client) RemoveSubscriptionCard(ctx context.Context, id int64) (*CardSetupResult, error) {
	var out CardSetupResult
	err := c.do(ctx, http.MethodDelete, fmt.Sprintf("/v1/subscriptions/%d/card", id), nil, nil, &out)
	return &out, err
}

// ── Transport ───────────────────────────────────────────────────────────

// do unwraps the {"data": ...} envelope every v1 endpoint returns.
func (c *Client) do(ctx context.Context, method, path string, body any, query url.Values, out any) error {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := c.doRaw(ctx, method, path, body, query, &envelope); err != nil {
		return err
	}
	if out == nil || len(envelope.Data) == 0 {
		return nil
	}
	return json.Unmarshal(envelope.Data, out)
}

func (c *Client) doRaw(ctx context.Context, method, path string, body any, query url.Values, out any) error {
	if strings.TrimSpace(c.apiKey) == "" {
		// Without this the server answers 401 and the cause looks like a
		// permissions problem rather than an unset environment variable.
		return &Error{
			Code:    "MISSING_API_KEY",
			Message: "no API key: pass one to dgateway.New, e.g. from os.Getenv(\"DGATEWAY_API_KEY\")",
		}
	}

	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		if err != nil {
			return &Error{Code: "ENCODE_ERROR", Message: err.Error()}
		}
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		var reader io.Reader
		if payload != nil {
			reader = bytes.NewReader(payload)
		}

		req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			return &Error{Code: "REQUEST_ERROR", Message: err.Error()}
		}
		req.Header.Set("X-API-Key", c.apiKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", userAgent)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			// A timeout is ambiguous: the payment may well have been
			// created. Callers are told so explicitly.
			lastErr = &Error{Code: "NETWORK_ERROR", Message: err.Error()}
			if ctx.Err() != nil || attempt == c.maxRetries {
				return lastErr
			}
			sleep(ctx, attempt)
			continue
		}

		respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = &Error{Code: "READ_ERROR", Message: readErr.Error(), StatusCode: resp.StatusCode}
			if attempt == c.maxRetries {
				return lastErr
			}
			sleep(ctx, attempt)
			continue
		}

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if out == nil || len(respBody) == 0 {
				return nil
			}
			if err := json.Unmarshal(respBody, out); err != nil {
				return &Error{Code: "DECODE_ERROR", Message: err.Error(), StatusCode: resp.StatusCode}
			}
			return nil
		}

		apiErr := parseError(respBody, resp.StatusCode)
		lastErr = apiErr
		if !apiErr.Retryable() || attempt == c.maxRetries {
			return apiErr
		}
		sleep(ctx, attempt)
	}

	return lastErr
}

// sleep backs off exponentially with jitter, so an outage does not produce a
// synchronised retry spike from every server you run.
func sleep(ctx context.Context, attempt int) {
	backoff := time.Duration(250*(1<<attempt))*time.Millisecond +
		time.Duration(rand.Intn(250))*time.Millisecond
	select {
	case <-ctx.Done():
	case <-time.After(backoff):
	}
}
