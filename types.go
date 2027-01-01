package dgateway

import (
	"encoding/json"
	"fmt"
	"net/url"
	"time"
)

// CollectParams charges a customer's phone.
type CollectParams struct {
	// Amount is in major units: 50000 means UGX 50,000, not 500.00.
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency"`
	PhoneNumber string  `json:"phone_number"`
	Description string  `json:"description,omitempty"`
	// Provider is optional: leave it empty and DGateway routes by currency
	// and by the phone number's network.
	Provider string `json:"provider,omitempty"`
	// CallbackURL overrides the app-level webhook for this one payment.
	CallbackURL string         `json:"callback_url,omitempty"`
	Metadata    map[string]any `json:"metadata,omitempty"`
}

// DisburseParams sends money out.
type DisburseParams struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	// PhoneNumber is required for mobile money; leave it empty when Method
	// is "bank".
	PhoneNumber string `json:"phone_number,omitempty"`
	Description string `json:"description,omitempty"`
	Provider    string `json:"provider,omitempty"`
	// Method is "mobile_money" (default) or "bank".
	Method string `json:"method,omitempty"`

	// Bank destination. Set one of BankID or BankCode.
	BankID           string `json:"bank_id,omitempty"`
	BankCode         string `json:"bank_code,omitempty"`
	BankTransferType string `json:"bank_transfer_type,omitempty"`
	AccountNumber    string `json:"account_number,omitempty"`
	AccountName      string `json:"account_name,omitempty"`
}

// Transaction is a payment in either direction.
type Transaction struct {
	Reference   string `json:"reference"`
	Provider    string `json:"provider"`
	ProviderRef string `json:"provider_ref,omitempty"`
	// Status is pending, processing, completed, failed or cancelled.
	Status        string         `json:"status"`
	Direction     string         `json:"direction,omitempty"`
	Amount        float64        `json:"amount"`
	Currency      string         `json:"currency"`
	PhoneNumber   string         `json:"phone_number,omitempty"`
	Description   string         `json:"description,omitempty"`
	FailureReason string         `json:"failure_reason,omitempty"`
	CreatedAt     *time.Time     `json:"created_at,omitempty"`
	UpdatedAt     *time.Time     `json:"updated_at,omitempty"`
	RawResponse   map[string]any `json:"raw_response,omitempty"`

	// Stripe card payments only — hand these to Stripe Elements.
	ClientSecret         string `json:"client_secret,omitempty"`
	StripePublishableKey string `json:"stripe_publishable_key,omitempty"`
}

// Completed reports whether the money has actually moved. Prefer this to
// comparing the status string in your own code.
func (t *Transaction) Completed() bool { return t.Status == "completed" }

// Pending reports whether the customer has yet to approve the prompt.
func (t *Transaction) Pending() bool { return t.Status == "pending" || t.Status == "processing" }

// ListTransactionsParams filters a transaction listing.
type ListTransactionsParams struct {
	Page      int
	PageSize  int
	Status    string
	Direction string
	Provider  string
	Currency  string
	Search    string
	From      string // YYYY-MM-DD
	To        string // YYYY-MM-DD
}

func (p ListTransactionsParams) query() url.Values {
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	if p.Page > 0 {
		q.Set("page", fmt.Sprint(p.Page))
	}
	if p.PageSize > 0 {
		q.Set("page_size", fmt.Sprint(p.PageSize))
	}
	set("status", p.Status)
	set("direction", p.Direction)
	set("provider", p.Provider)
	set("currency", p.Currency)
	set("search", p.Search)
	set("from", p.From)
	set("to", p.To)
	return q
}

// Meta is the pagination envelope on list endpoints.
type Meta struct {
	Total    int64 `json:"total"`
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Pages    int   `json:"pages"`
}

// TransactionPage is one page of transactions.
type TransactionPage struct {
	Data []Transaction `json:"data"`
	Meta Meta          `json:"meta"`
}

// Bank is a destination for bank-transfer disbursement. Pass
// ProviderBankID back as DisburseParams.BankID.
type Bank struct {
	Name           string `json:"name"`
	Code           string `json:"code"`
	ProviderBankID string `json:"provider_bank_id"`
}

// Balance is the app's money, split by what can be withdrawn.
type Balance struct {
	Balance         float64 `json:"balance"`
	AvailableTotal  float64 `json:"available_total"`
	FrozenTotal     float64 `json:"frozen_total"`
	CollectTotal    float64 `json:"collect_total"`
	WithdrawalTotal float64 `json:"withdrawal_total"`
	Currency        string  `json:"currency,omitempty"`
}

// Wallet is a per-provider balance.
type Wallet struct {
	Provider string  `json:"provider"`
	Currency string  `json:"currency"`
	Balance  float64 `json:"balance"`
}

// WithdrawalParams requests a payout of collected funds.
type WithdrawalParams struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	// Method is "mobile_money" or "bank_transfer".
	Method string `json:"method"`
	// Destination is a phone number, or an account number for a bank.
	Destination     string `json:"destination"`
	DestinationName string `json:"destination_name,omitempty"`
	BankName        string `json:"bank_name,omitempty"`
	Provider        string `json:"provider,omitempty"`
	Note            string `json:"note,omitempty"`
}

// Withdrawal is a payout request.
type Withdrawal struct {
	ID          int64      `json:"id"`
	Amount      float64    `json:"amount"`
	Currency    string     `json:"currency"`
	Status      string     `json:"status"`
	Method      string     `json:"method"`
	Destination string     `json:"destination"`
	CreatedAt   *time.Time `json:"created_at,omitempty"`
}

// WithdrawalPage is one page of payout requests.
type WithdrawalPage struct {
	Data []Withdrawal `json:"data"`
	Meta Meta         `json:"meta"`
}

// WithdrawalPhone is a number this app may pay out to.
type WithdrawalPhone struct {
	ID          int64  `json:"id"`
	PhoneNumber string `json:"phone_number"`
	Label       string `json:"label,omitempty"`
	IsEnabled   bool   `json:"is_enabled"`
}

// CreatePlanParams defines a recurring price.
type CreatePlanParams struct {
	Name     string  `json:"name"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
	// Interval is daily, weekly, monthly, yearly or custom.
	Interval    string `json:"interval"`
	Description string `json:"description,omitempty"`
	// IntervalDays is required when Interval is "custom".
	IntervalDays int      `json:"interval_days,omitempty"`
	TrialDays    int      `json:"trial_days,omitempty"`
	GraceDays    int      `json:"grace_days,omitempty"`
	Providers    []string `json:"providers,omitempty"`
	SetupFee     float64  `json:"setup_fee,omitempty"`
	// MaxCycles 0 means bill forever.
	MaxCycles int            `json:"max_cycles,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

// Plan is a stored recurring price.
type Plan struct {
	ID int64 `json:"id"`
	CreatePlanParams
	CreatedAt *time.Time `json:"created_at,omitempty"`
}

// CreateSubscriptionParams puts a customer on a plan.
type CreateSubscriptionParams struct {
	PlanID        int64  `json:"plan_id"`
	CustomerEmail string `json:"customer_email"`
	CustomerName  string `json:"customer_name"`
	CustomerPhone string `json:"customer_phone"`
	// StartNow charges immediately instead of waiting for the first cycle.
	StartNow bool           `json:"start_now,omitempty"`
	Provider string         `json:"provider,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Subscription is a customer's place on a plan.
type Subscription struct {
	ID     int64 `json:"id"`
	PlanID int64 `json:"plan_id"`
	// Status is trialing, active, past_due, paused or cancelled.
	Status           string     `json:"status"`
	CustomerEmail    string     `json:"customer_email"`
	CustomerName     string     `json:"customer_name"`
	CustomerPhone    string     `json:"customer_phone"`
	CurrentPeriodEnd *time.Time `json:"current_period_end,omitempty"`
	CreatedAt        *time.Time `json:"created_at,omitempty"`
}

// SubscriptionPage is one page of subscriptions.
type SubscriptionPage struct {
	Data []Subscription `json:"data"`
	Meta Meta           `json:"meta"`
}

// WebhookEvent is the body DGateway POSTs to your webhook URL.
type WebhookEvent struct {
	Event       string    `json:"event"`
	Reference   string    `json:"reference"`
	Provider    string    `json:"provider"`
	ProviderRef string    `json:"provider_ref"`
	Direction   string    `json:"direction"`
	Amount      float64   `json:"amount"`
	Currency    string    `json:"currency"`
	Status      string    `json:"status"`
	PhoneNumber string    `json:"phone_number"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Error is an API failure, carrying the server's machine-readable code so
// callers can branch on it without matching message text that may be
// reworded later.
type Error struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	StatusCode int    `json:"-"`
}

func (e *Error) Error() string {
	if e.Code == "" {
		return e.Message
	}
	return fmt.Sprintf("dgateway: %s: %s", e.Code, e.Message)
}

// Retryable reports whether re-sending could plausibly succeed: timeouts,
// 429 and 5xx. A 400 fails identically however many times it is sent.
func (e *Error) Retryable() bool {
	return e.StatusCode == 0 || e.StatusCode == 429 || e.StatusCode >= 500
}

func parseError(body []byte, status int) *Error {
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err == nil && envelope.Error.Code != "" {
		return &Error{Code: envelope.Error.Code, Message: envelope.Error.Message, StatusCode: status}
	}
	msg := string(body)
	if len(msg) > 500 {
		msg = msg[:500]
	}
	return &Error{Code: "HTTP_ERROR", Message: fmt.Sprintf("status %d: %s", status, msg), StatusCode: status}
}

// SubscriptionCharge is what charging a cycle returns.
//
// A mobile-money charge comes back "pending" — the customer still has to
// approve the prompt, and the result arrives at your webhook. A card charge
// is settled by the time this returns, or declined.
type SubscriptionCharge struct {
	Reference       string  `json:"reference"`
	Provider        string  `json:"provider"`
	Status          string  `json:"status"`
	Amount          float64 `json:"amount"`
	Currency        string  `json:"currency"`
	SubscriptionRef string  `json:"subscription_ref"`
	CycleNumber     int     `json:"cycle_number"`

	// OffSession is true when the card was debited with nobody present.
	OffSession bool `json:"off_session,omitempty"`
	// RequiresAction means the bank wants the cardholder to authenticate.
	// Retrying off-session declines identically every time; the only cure
	// is asking the customer to re-enter the card.
	RequiresAction  bool   `json:"requires_action,omitempty"`
	NextStep        string `json:"next_step,omitempty"`
	DeclineCode     string `json:"decline_code,omitempty"`
	ProviderMessage string `json:"provider_message,omitempty"`

	// Stripe one-off card payments only.
	ClientSecret         string `json:"client_secret,omitempty"`
	StripePublishableKey string `json:"stripe_publishable_key,omitempty"`
}

// CardSetup is returned by SetupSubscriptionCard. Hand ClientSecret and
// StripePublishableKey to Stripe Elements in the browser.
type CardSetup struct {
	ClientSecret         string `json:"client_secret"`
	SetupIntentID        string `json:"setup_intent_id"`
	StripePublishableKey string `json:"stripe_publishable_key"`
	SubscriptionRef      string `json:"subscription_ref"`
	CustomerEmail        string `json:"customer_email,omitempty"`
}

// CardSetupResult reports how a subscription is billed after a card change.
type CardSetupResult struct {
	SubscriptionRef   string `json:"subscription_ref"`
	PaymentMethodType string `json:"payment_method_type"`
	// AutoRenews is true once a card is stored: later cycles bill themselves.
	AutoRenews bool `json:"auto_renews"`
}
