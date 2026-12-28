package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	paymentprovider "github.com/Fuzzyslippers412/Mycasapro/app/internal/payment"
)

func TestExpiredCheckoutCanBeStartedAgain(t *testing.T) {
	provider := &fakePaymentProvider{
		account:  paymentprovider.ConnectedAccount{ID: "acct_test", ChargesEnabled: true, PayoutsEnabled: true, DetailsSubmitted: true},
		link:     paymentprovider.OnboardingLink{URL: "https://example.test/onboard", ExpiresAt: time.Now().Add(time.Hour)},
		checkout: paymentprovider.CheckoutSession{ID: "cs_first", URL: "https://example.test/first", ExpiresAt: time.Now().Add(-time.Minute)},
	}
	j := newJourney(t, func(cfg *config.Config) {
		cfg.OpenRequestsEnabled = true
		cfg.PaymentsProvider = "stripe"
		cfg.StripeSecretKey = "test"
		cfg.StripeWebhookSecret = "test"
		cfg.StripeCurrency = "usd"
	}, provider)
	organizationID, projectID := j.openAward()
	estimateID := j.estimate(projectID, 10000).text("id")
	j.must(&j.home, "POST", j.homePath("/projects/"+projectID+"/estimates/"+estimateID+"/approve"), nil)
	ready := func() bool {
		return j.must(&j.home, "GET", j.homePath("/projects/"+projectID), nil).json["online_payment_ready"].(bool)
	}
	if ready() {
		t.Fatal("online payment offered before the contractor finished setup")
	}
	j.must(&j.pro, "POST", j.proPath("/organizations/"+organizationID+"/payment-account/onboarding"), map[string]any{})
	invoiceID := j.invoice(projectID, estimateID, 10000).text("id")
	if !ready() {
		t.Fatal("online payment missing after setup")
	}
	checkout := j.homePath("/projects/" + projectID + "/invoices/" + invoiceID + "/checkout")

	first := j.must(&j.home, "POST", checkout, nil).text("id")
	provider.checkout = paymentprovider.CheckoutSession{ID: "cs_second", URL: "https://example.test/second", ExpiresAt: time.Now().Add(time.Hour)}
	second := j.do(&j.home, "POST", checkout, nil)
	if second.code >= http.StatusMultipleChoices || second.text("id") == first {
		t.Fatalf("expired checkout was not replaced: %d %s", second.code, second.body)
	}
	if again := j.must(&j.home, "POST", checkout, nil); again.text("id") != second.text("id") {
		t.Fatalf("open checkout was not reused: %s", again.body)
	}
}
