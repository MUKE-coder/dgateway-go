package dgateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const testSecret = "whsec_test"

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testSecret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyWebhookAcceptsGenuineEvent(t *testing.T) {
	body := []byte(`{"event":"transaction.updated","reference":"dgw_ref_1","status":"completed","amount":50000}`)

	event, err := VerifyWebhook(body, sign(body), testSecret)
	if err != nil {
		t.Fatalf("a correctly signed webhook was rejected: %v", err)
	}
	if event.Reference != "dgw_ref_1" || event.Status != "completed" {
		t.Errorf("decoded the wrong event: %+v", event)
	}
}

func TestVerifyWebhookRejectsTamperedBody(t *testing.T) {
	original := []byte(`{"reference":"dgw_ref_1","amount":1000}`)
	signature := sign(original)
	tampered := []byte(`{"reference":"dgw_ref_1","amount":100000}`)

	if _, err := VerifyWebhook(tampered, signature, testSecret); err == nil {
		t.Error("a body edited after signing was accepted")
	}
}

func TestVerifyWebhookRejectsMissingSignature(t *testing.T) {
	if _, err := VerifyWebhook([]byte("{}"), "", testSecret); err == nil {
		t.Error("an unsigned request was accepted")
	}
}

func TestCollectSendsKeyAndUnwrapsEnvelope(t *testing.T) {
	var gotKey string
	var gotBody CollectParams

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-API-Key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"reference":"dgw_ref_9","status":"pending","amount":50000,"currency":"UGX","provider":"iotec"}}`))
	}))
	defer srv.Close()

	client := New("dgw_test_abc", WithBaseURL(srv.URL))
	txn, err := client.Collect(context.Background(), CollectParams{
		Amount: 50000, Currency: "UGX", PhoneNumber: "256771234567",
	})
	if err != nil {
		t.Fatalf("collect failed: %v", err)
	}

	if gotKey != "dgw_test_abc" {
		t.Errorf("API key header = %q", gotKey)
	}
	if gotBody.Amount != 50000 {
		t.Errorf("amount sent = %v", gotBody.Amount)
	}
	if txn.Reference != "dgw_ref_9" || !txn.Pending() {
		t.Errorf("unwrapped transaction = %+v", txn)
	}
}

func TestClientErrorIsNotRetried(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"INVALID_PHONE","message":"Phone number is not valid"}}`))
	}))
	defer srv.Close()

	client := New("dgw_test_abc", WithBaseURL(srv.URL), WithMaxRetries(3))
	_, err := client.Collect(context.Background(), CollectParams{Amount: 1, Currency: "UGX", PhoneNumber: "123"})

	var apiErr *Error
	if !errorAs(err, &apiErr) {
		t.Fatalf("expected *Error, got %T", err)
	}
	if apiErr.Code != "INVALID_PHONE" {
		t.Errorf("error code = %q", apiErr.Code)
	}
	if calls != 1 {
		t.Errorf("a 400 was sent %d times; it fails identically every time", calls)
	}
}

func TestServerErrorIsRetried(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client := New("dgw_test_abc", WithBaseURL(srv.URL), WithMaxRetries(2))
	if _, err := client.GetBalance(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
	if calls != 3 {
		t.Errorf("attempts = %d, want 3 (one try plus two retries)", calls)
	}
}

func TestIsTestModeReadsTheKeyPrefix(t *testing.T) {
	if !New("dgw_test_abc").IsTestMode() {
		t.Error("a dgw_test_ key was not recognised as test mode")
	}
	if New("dgw_live_abc").IsTestMode() {
		t.Error("a dgw_live_ key was treated as test mode")
	}
}

// errorAs is errors.As, kept local so the test file needs no extra import
// block churn if the helper grows.
func errorAs(err error, target **Error) bool {
	if e, ok := err.(*Error); ok {
		*target = e
		return true
	}
	return false
}

func TestMissingAPIKeyFailsWithAClearCause(t *testing.T) {
	// An unset env var should not look like a permissions problem.
	client := New("")

	_, err := client.GetBalance(context.Background())

	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "MISSING_API_KEY" {
		t.Fatalf("want MISSING_API_KEY, got %v", err)
	}
}

func TestWithTimeoutDoesNotMutateASharedHTTPClient(t *testing.T) {
	shared := &http.Client{Timeout: 5 * time.Second}

	_ = New("dgw_test_k", WithHTTPClient(shared), WithTimeout(time.Second))

	if shared.Timeout != 5*time.Second {
		t.Fatalf("WithTimeout mutated the caller's client: %v", shared.Timeout)
	}
}
