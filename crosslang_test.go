package dgateway

import "testing"

// The digest below was produced by PHP's hash_hmac and matches Node's
// createHmac byte for byte; this pins the Go SDK to the same contract.
func TestVerifyWebhookAcceptsDigestFromOtherLanguages(t *testing.T) {
	const (
		body   = `{"event":"transaction.updated","reference":"ORD-1","status":"completed","amount":5000}`
		secret = "whsec_test_abc123"
		shared = "ba9b0184735a053eb8d4a2e878a5e628d5dd6ee73c14e7fd010a9650b230427b"
	)

	event, err := VerifyWebhook([]byte(body), shared, secret)
	if err != nil {
		t.Fatalf("Go rejected a signature PHP and Node both produce: %v", err)
	}
	if event.Reference != "ORD-1" || event.Status != "completed" {
		t.Fatalf("parsed the wrong event: %+v", event)
	}

	if _, err := VerifyWebhook([]byte(body+" "), shared, secret); err == nil {
		t.Fatal("a body with one extra byte must not verify")
	}
}
