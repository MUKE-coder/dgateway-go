package dgateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// SignatureHeader is where DGateway puts the HMAC of the request body.
const SignatureHeader = "X-DGateway-Signature"

// ErrInvalidSignature is returned when a webhook body does not match its
// signature. Treat it as hostile input: respond 400 and process nothing.
var ErrInvalidSignature = errors.New("dgateway: webhook signature did not match")

// VerifyWebhook checks a webhook against your signing secret and decodes it.
//
// Pass the RAW body exactly as received. Decoding to a struct and
// re-encoding re-orders keys and drops whitespace, and the signature covers
// the original bytes — that is the most common reason verification
// "mysteriously" fails.
//
//	func handler(w http.ResponseWriter, r *http.Request) {
//		body, _ := io.ReadAll(r.Body)
//		event, err := dgateway.VerifyWebhook(body, r.Header.Get(dgateway.SignatureHeader), secret)
//		if err != nil {
//			http.Error(w, "bad signature", http.StatusBadRequest)
//			return
//		}
//		if event.Status == "completed" {
//			fulfil(event.Reference)
//		}
//		w.WriteHeader(http.StatusOK)
//	}
func VerifyWebhook(rawBody []byte, signature, secret string) (*WebhookEvent, error) {
	if secret == "" {
		return nil, errors.New("dgateway: no webhook secret provided")
	}
	if signature == "" {
		return nil, ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	expected := hex.EncodeToString(mac.Sum(nil))

	// Constant time: a plain == leaks, through timing, how much of a guessed
	// signature was correct.
	if !hmac.Equal([]byte(expected), []byte(signature)) {
		return nil, ErrInvalidSignature
	}

	var event WebhookEvent
	if err := json.Unmarshal(rawBody, &event); err != nil {
		return nil, err
	}
	return &event, nil
}

// WebhookHandler wraps a typed handler in signature verification, so the
// inner function only ever sees events that are genuinely from DGateway.
//
//	http.Handle("/webhooks/dgateway", dgateway.WebhookHandler(secret, func(w http.ResponseWriter, r *http.Request, e *dgateway.WebhookEvent) {
//		if e.Status == "completed" { fulfil(e.Reference) }
//	}))
//
// It always replies 200 once the signature checks out. A webhook endpoint
// that returns 500 because your own fulfilment failed will be retried, which
// is rarely what you want — record the event, then do the work.
func WebhookHandler(secret string, fn func(http.ResponseWriter, *http.Request, *WebhookEvent)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "could not read body", http.StatusBadRequest)
			return
		}

		event, err := VerifyWebhook(body, r.Header.Get(SignatureHeader), secret)
		if err != nil {
			http.Error(w, "invalid signature", http.StatusBadRequest)
			return
		}

		fn(w, r, event)
	})
}
