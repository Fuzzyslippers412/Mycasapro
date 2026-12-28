package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func stripeTestSignature(secret string, timestamp int64, payload []byte) string {
	message := fmt.Sprintf("%d.%s", timestamp, payload)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(message))
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

func TestStripeProviderParseWebhookVerifiesSignatureAndNormalizesPayment(t *testing.T) {
	secret := "whsec_test"
	now := time.Now().UTC().Truncate(time.Second)
	payload := []byte(fmt.Sprintf(`{
		"id":"evt_verified",
		"object":"event",
		"api_version":%q,
		"created":%d,
		"type":"payment_intent.succeeded",
		"data":{"object":{
			"id":"pi_verified",
			"object":"payment_intent",
			"amount_received":12500,
			"currency":"usd",
			"metadata":{"mycasapro_attempt_id":"pat_verified"}
		}}
	}`, stripe.APIVersion, now.Unix()))
	provider := NewStripeProvider("sk_test_unused", secret)

	event, err := provider.ParseWebhook(payload, stripeTestSignature(secret, now.Unix(), payload))
	if err != nil {
		t.Fatalf("parse signed webhook: %v", err)
	}
	if event.ID != "evt_verified" || event.Type != EventPaymentIntentSucceeded || event.ProviderPaymentID != "pi_verified" ||
		event.AmountCents != 12500 || event.Currency != "usd" || event.Metadata["mycasapro_attempt_id"] != "pat_verified" {
		t.Fatalf("normalized webhook mismatch: %+v", event)
	}

	tampered := append([]byte(nil), payload...)
	tampered[len(tampered)-2] = ' '
	if _, err := provider.ParseWebhook(tampered, stripeTestSignature(secret, now.Unix(), payload)); err == nil {
		t.Fatal("tampered payload passed signature verification")
	}
}
