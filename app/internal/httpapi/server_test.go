package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/filestore"
	paymentprovider "github.com/Fuzzyslippers412/Mycasapro/app/internal/payment"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

type fakePaymentProvider struct {
	account       paymentprovider.ConnectedAccount
	link          paymentprovider.OnboardingLink
	createCalls   int
	getCalls      int
	linkCalls     int
	lastCreate    paymentprovider.CreateConnectedAccountInput
	checkout      paymentprovider.CheckoutSession
	checkoutCalls int
	lastCheckout  paymentprovider.CreateCheckoutSessionInput
	webhook       paymentprovider.WebhookEvent
	webhookErr    error
	webhookCalls  int
}

type checkoutTestStore struct {
	store.Store
	preparation store.InvoiceCheckoutPreparation
	attached    domain.PaymentAttempt
}

type webhookTestStore struct {
	store.Store
	result store.ApplyProviderPaymentResult
	err    error
	input  store.ApplyProviderPaymentInput
	calls  int
}

func (s *webhookTestStore) ApplyProviderPayment(_ context.Context, input store.ApplyProviderPaymentInput) (store.ApplyProviderPaymentResult, error) {
	s.calls++
	s.input = input
	return s.result, s.err
}

func (s *checkoutTestStore) PrepareInvoiceCheckout(context.Context, store.PrepareInvoiceCheckoutInput) (store.InvoiceCheckoutPreparation, error) {
	preparation := s.preparation
	if s.attached.ID != "" {
		preparation.Attempt = s.attached
	}
	return preparation, nil
}

func (s *checkoutTestStore) AttachInvoiceCheckoutSession(_ context.Context, input store.AttachInvoiceCheckoutSessionInput) (domain.PaymentAttempt, error) {
	attempt := s.preparation.Attempt
	attempt.ProviderSessionID = input.ProviderSessionID
	attempt.CheckoutURL = input.CheckoutURL
	expiresAt := input.ExpiresAt
	attempt.CheckoutExpiresAt = &expiresAt
	attempt.UpdatedAt = input.Now
	s.attached = attempt
	return attempt, nil
}

func (p *fakePaymentProvider) CreateConnectedAccount(_ context.Context, input paymentprovider.CreateConnectedAccountInput) (paymentprovider.ConnectedAccount, error) {
	p.createCalls++
	p.lastCreate = input
	return p.account, nil
}

func (p *fakePaymentProvider) GetConnectedAccount(_ context.Context, _ string) (paymentprovider.ConnectedAccount, error) {
	p.getCalls++
	return p.account, nil
}

func (p *fakePaymentProvider) CreateOnboardingLink(_ context.Context, _ paymentprovider.CreateOnboardingLinkInput) (paymentprovider.OnboardingLink, error) {
	p.linkCalls++
	return p.link, nil
}

func (p *fakePaymentProvider) CreateCheckoutSession(_ context.Context, input paymentprovider.CreateCheckoutSessionInput) (paymentprovider.CheckoutSession, error) {
	p.checkoutCalls++
	p.lastCheckout = input
	return p.checkout, nil
}

func (p *fakePaymentProvider) ParseWebhook(_ []byte, _ string) (paymentprovider.WebhookEvent, error) {
	p.webhookCalls++
	return p.webhook, p.webhookErr
}

func newTestServer() *http.Server {
	return newSecuredTestServer(testConfig(), store.NewMemoryStore())
}

func newSecuredTestServer(cfg config.Config, repository store.Store) *http.Server {
	server := NewServerWithStore(cfg, repository)
	return secureTestServer(server)
}

func secureTestServer(server *http.Server) *http.Server {
	securedHandler := server.Handler
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scope, actorID, scoped := scopedActorPath(r.URL.Path)
		if scoped {
			role := domain.RoleHomeowner
			if scope == "contractors" {
				role = domain.RoleContractor
			}
			r = r.WithContext(context.WithValue(r.Context(), principalContextKey{}, domain.User{ID: actorID, Role: role}))
		}
		securedHandler.ServeHTTP(w, r)
	})
	return server
}

func newRawTestServer() *http.Server {
	return NewServerWithStore(testConfig(), store.NewMemoryStore())
}

func testConfig() config.Config {
	return config.Config{
		Addr:           ":0",
		Env:            "test",
		AppName:        "MyCasaPro",
		WebURL:         "http://localhost:3000",
		AllowedOrigins: []string{"http://localhost:3000"},
	}
}

func publishWorkRequestForTest(t *testing.T, server *http.Server, homeownerID string, workRequestID string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPatch,
		"/api/v1/homeowners/"+homeownerID+"/work-requests/"+workRequestID+"/visibility",
		bytes.NewBufferString(`{"visibility":"qualified_marketplace"}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("publish work request: got=%d body=%s", response.Code, response.Body.String())
	}
}

func expressOpportunityInterestForTest(t *testing.T, server *http.Server, contractorID string, organizationID string, workRequestID string) domain.OpportunityInterest {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/contractors/"+contractorID+"/organizations/"+organizationID+"/opportunities/"+workRequestID+"/interest",
		bytes.NewBufferString(`{"message":"Available to review the job."}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("express opportunity interest: got=%d body=%s", response.Code, response.Body.String())
	}
	var interest domain.OpportunityInterest
	if err := json.Unmarshal(response.Body.Bytes(), &interest); err != nil {
		t.Fatalf("unmarshal opportunity interest: %v", err)
	}
	return interest
}

func awardOpportunityForTest(t *testing.T, server *http.Server, homeownerID string, workRequestID string, interestID string) domain.Project {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"interest_id": interestID})
	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/homeowners/"+homeownerID+"/work-requests/"+workRequestID+"/awards", bytes.NewBuffer(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("award opportunity: got=%d body=%s", response.Code, response.Body.String())
	}
	var project domain.Project
	if err := json.Unmarshal(response.Body.Bytes(), &project); err != nil {
		t.Fatalf("unmarshal awarded project: %v", err)
	}
	return project
}

func TestRegisterCurrentUserAndLogout(t *testing.T) {
	server := newRawTestServer()
	registerBody := `{
		"display_name":"Amina Diallo",
		"email":"amina@example.com",
		"password":"correct-horse-battery",
		"role":"homeowner"
	}`
	registerReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(registerBody))
	registerReq.Header.Set("Content-Type", "application/json")
	registerResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(registerResp, registerReq)
	if registerResp.Code != http.StatusCreated {
		t.Fatalf("register status mismatch: got=%d body=%s", registerResp.Code, registerResp.Body.String())
	}

	result := registerResp.Result()
	cookies := result.Cookies()
	if len(cookies) != 1 || cookies[0].Name != sessionCookieName || !cookies[0].HttpOnly {
		t.Fatalf("expected secure session cookie, got=%v", cookies)
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.AddCookie(cookies[0])
	meResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(meResp, meReq)
	if meResp.Code != http.StatusOK {
		t.Fatalf("me status mismatch: got=%d body=%s", meResp.Code, meResp.Body.String())
	}

	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.AddCookie(cookies[0])
	logoutResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(logoutResp, logoutReq)
	if logoutResp.Code != http.StatusNoContent {
		t.Fatalf("logout status mismatch: got=%d", logoutResp.Code)
	}

	meAfterLogoutReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meAfterLogoutReq.AddCookie(cookies[0])
	meAfterLogoutResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(meAfterLogoutResp, meAfterLogoutReq)
	if meAfterLogoutResp.Code != http.StatusUnauthorized {
		t.Fatalf("expected logged out session, got=%d", meAfterLogoutResp.Code)
	}
}

func TestScopedRoutesRequireMatchingAuthenticatedUser(t *testing.T) {
	server := newRawTestServer()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/usr-private/dashboard", nil)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized route, got=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestContractorPaymentOnboardingCreatesAndRefreshesConnectedAccount(t *testing.T) {
	repository := store.NewMemoryStore()
	organization, err := repository.CreateOrganization(context.Background(), store.CreateOrganizationInput{
		ContractorUserID: "contractor-payments",
		Name:             "Bodhan Home Services",
	})
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakePaymentProvider{
		account: paymentprovider.ConnectedAccount{ID: "acct_bodhan", DetailsSubmitted: true, ChargesEnabled: true, PayoutsEnabled: true},
		link:    paymentprovider.OnboardingLink{URL: "https://connect.stripe.test/onboard", ExpiresAt: time.Now().UTC().Add(time.Hour)},
	}
	cfg := testConfig()
	cfg.PaymentsProvider = "stripe"
	cfg.WebURL = "https://home.example.com"
	server := secureTestServer(NewServerWithPaymentProvider(cfg, repository, filestore.NewMemoryStore(), provider))

	onboardRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/contractors/contractor-payments/organizations/"+organization.ID+"/payment-account/onboarding",
		bytes.NewBufferString(`{"country":"us"}`))
	onboardRequest.Header.Set("Content-Type", "application/json")
	onboardResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(onboardResponse, onboardRequest)
	if onboardResponse.Code != http.StatusCreated {
		t.Fatalf("onboarding failed: got=%d body=%s", onboardResponse.Code, onboardResponse.Body.String())
	}
	if provider.createCalls != 1 || provider.linkCalls != 1 || provider.lastCreate.IdempotencyKey != "mycasapro-connect-"+organization.ID+"-v1" {
		t.Fatalf("unexpected provider calls: %+v", provider)
	}
	if strings.Contains(onboardResponse.Body.String(), "acct_bodhan") {
		t.Fatal("provider account identifiers must not be exposed to the browser")
	}
	var onboarding struct {
		Organization  domain.Organization `json:"organization"`
		OnboardingURL string              `json:"onboarding_url"`
	}
	if err := json.Unmarshal(onboardResponse.Body.Bytes(), &onboarding); err != nil {
		t.Fatal(err)
	}
	if onboarding.OnboardingURL != provider.link.URL || !onboarding.Organization.PaymentReady {
		t.Fatalf("unexpected onboarding response: %+v", onboarding)
	}

	statusRequest := httptest.NewRequest(http.MethodGet,
		"/api/v1/contractors/contractor-payments/organizations/"+organization.ID+"/payment-account", nil)
	statusResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(statusResponse, statusRequest)
	if statusResponse.Code != http.StatusOK {
		t.Fatalf("payment status failed: got=%d body=%s", statusResponse.Code, statusResponse.Body.String())
	}
	if provider.getCalls != 1 {
		t.Fatalf("expected provider status refresh, got %d calls", provider.getCalls)
	}

	retryRequest := httptest.NewRequest(http.MethodPost,
		"/api/v1/contractors/contractor-payments/organizations/"+organization.ID+"/payment-account/onboarding",
		bytes.NewBufferString(`{}`))
	retryResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(retryResponse, retryRequest)
	if retryResponse.Code != http.StatusCreated {
		t.Fatalf("onboarding retry failed: got=%d body=%s", retryResponse.Code, retryResponse.Body.String())
	}
	if provider.createCalls != 1 {
		t.Fatalf("onboarding retry created a duplicate connected account: %d", provider.createCalls)
	}
}

func TestHomeownerInvoiceCheckoutUsesExactOutstandingBalanceAndReusesSession(t *testing.T) {
	now := time.Now().UTC()
	repository := &checkoutTestStore{
		Store: store.NewMemoryStore(),
		preparation: store.InvoiceCheckoutPreparation{
			Attempt: domain.PaymentAttempt{
				ID: "pat-invoice", InvoiceID: "inv-invoice", ProjectID: "proj-invoice",
				HomeownerUserID: "homeowner-invoice", ContractorOrgID: "org-invoice",
				Provider: "stripe", AmountCents: 24500, Currency: "usd",
				Status: domain.PaymentAttemptPending, CreatedAt: now, UpdatedAt: now,
			},
			Invoice:      domain.Invoice{ID: "inv-invoice", ProjectID: "proj-invoice", Summary: "Install seven locks", OutstandingAmountCents: 24500},
			Organization: domain.Organization{ID: "org-invoice", PaymentAccountID: "acct_bodhan", PaymentReady: true},
		},
	}
	provider := &fakePaymentProvider{checkout: paymentprovider.CheckoutSession{
		ID: "cs_invoice", URL: "https://checkout.stripe.test/pay", ExpiresAt: now.Add(time.Hour),
	}}
	cfg := testConfig()
	cfg.WebURL = "https://home.example.com"
	cfg.PaymentsProvider = "stripe"
	cfg.StripeSecretKey = "sk_test_example"
	cfg.StripeWebhookSecret = "whsec_example"
	cfg.StripeCurrency = "usd"
	server := secureTestServer(NewServerWithPaymentProvider(cfg, repository, filestore.NewMemoryStore(), provider))
	path := "/api/v1/homeowners/homeowner-invoice/projects/proj-invoice/invoices/inv-invoice/checkout"

	request := httptest.NewRequest(http.MethodPost, path, nil)
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("checkout failed: got=%d body=%s", response.Code, response.Body.String())
	}
	if provider.checkoutCalls != 1 || provider.lastCheckout.AmountCents != 24500 || provider.lastCheckout.DestinationAccountID != "acct_bodhan" {
		t.Fatalf("provider checkout mismatch: %+v", provider.lastCheckout)
	}
	if provider.lastCheckout.IdempotencyKey != "mycasapro-checkout-pat-invoice-v1" {
		t.Fatalf("checkout idempotency key mismatch: %s", provider.lastCheckout.IdempotencyKey)
	}
	if strings.Contains(response.Body.String(), "cs_invoice") || strings.Contains(response.Body.String(), "acct_bodhan") {
		t.Fatal("provider identifiers must not be exposed to the browser")
	}

	retryRequest := httptest.NewRequest(http.MethodPost, path, nil)
	retryResponse := httptest.NewRecorder()
	server.Handler.ServeHTTP(retryResponse, retryRequest)
	if retryResponse.Code != http.StatusOK {
		t.Fatalf("checkout retry failed: got=%d body=%s", retryResponse.Code, retryResponse.Body.String())
	}
	if provider.checkoutCalls != 1 {
		t.Fatalf("valid checkout session should be reused, got %d provider calls", provider.checkoutCalls)
	}
}

func TestStripeWebhookAppliesOnlyVerifiedProviderEvent(t *testing.T) {
	now := time.Now().UTC()
	repository := &webhookTestStore{Store: store.NewMemoryStore()}
	provider := &fakePaymentProvider{webhook: paymentprovider.WebhookEvent{
		ID: "evt_verified", Type: paymentprovider.EventPaymentIntentSucceeded,
		ProviderPaymentID: "pi_verified", AmountCents: 24500, Currency: "usd", OccurredAt: now,
		Metadata: map[string]string{
			"mycasapro_attempt_id": "pat-invoice", "mycasapro_invoice_id": "inv-invoice",
			"mycasapro_project_id": "proj-invoice", "mycasapro_homeowner_id": "homeowner-invoice",
		},
	}}
	cfg := testConfig()
	cfg.PaymentsProvider = "stripe"
	cfg.StripeSecretKey = "sk_test_example"
	cfg.StripeWebhookSecret = "whsec_example"
	server := NewServerWithPaymentProvider(cfg, repository, filestore.NewMemoryStore(), provider)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/stripe", bytes.NewBufferString(`{"id":"evt_verified"}`))
	request.Header.Set("Stripe-Signature", "signed")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("webhook failed: got=%d body=%s", response.Code, response.Body.String())
	}
	if provider.webhookCalls != 1 || repository.calls != 1 {
		t.Fatalf("expected one parse and apply call: provider=%d store=%d", provider.webhookCalls, repository.calls)
	}
	if repository.input.AttemptID != "pat-invoice" || repository.input.ProviderPaymentID != "pi_verified" ||
		repository.input.AmountCents != 24500 || len(repository.input.PayloadSHA256) != 64 {
		t.Fatalf("webhook input mismatch: %+v", repository.input)
	}
}

func TestStripeWebhookRejectsInvalidSignatureAndIgnoresUnrelatedEvents(t *testing.T) {
	cfg := testConfig()
	cfg.PaymentsProvider = "stripe"
	cfg.StripeSecretKey = "sk_test_example"
	cfg.StripeWebhookSecret = "whsec_example"

	repository := &webhookTestStore{Store: store.NewMemoryStore()}
	invalidProvider := &fakePaymentProvider{webhookErr: errors.New("invalid signature")}
	server := NewServerWithPaymentProvider(cfg, repository, filestore.NewMemoryStore(), invalidProvider)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/stripe", bytes.NewBufferString(`{"id":"bad"}`))
	request.Header.Set("Stripe-Signature", "bad")
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || repository.calls != 0 {
		t.Fatalf("invalid signature should not reach store: got=%d calls=%d body=%s", response.Code, repository.calls, response.Body.String())
	}

	repository = &webhookTestStore{Store: store.NewMemoryStore()}
	ignoredProvider := &fakePaymentProvider{webhook: paymentprovider.WebhookEvent{ID: "evt_other", Type: "account.updated", OccurredAt: time.Now().UTC()}}
	server = NewServerWithPaymentProvider(cfg, repository, filestore.NewMemoryStore(), ignoredProvider)
	request = httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/stripe", bytes.NewBufferString(`{"id":"evt_other"}`))
	request.Header.Set("Stripe-Signature", "signed")
	response = httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK || repository.calls != 0 || !strings.Contains(response.Body.String(), `"ignored":true`) {
		t.Fatalf("unrelated event was not ignored safely: got=%d calls=%d body=%s", response.Code, repository.calls, response.Body.String())
	}
}

func TestLoginRateLimit(t *testing.T) {
	server := newRawTestServer()
	body := `{"email":"nobody@example.com","password":"wrong-password"}`

	for attempt := 0; attempt < loginRateLimitAttempts; attempt++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.Handler.ServeHTTP(resp, req)

		if resp.Code == http.StatusTooManyRequests {
			t.Fatalf("rate limited too early at attempt %d: %s", attempt+1, resp.Body.String())
		}
		if resp.Code != http.StatusUnauthorized {
			t.Fatalf("expected unauthorized before limit, got=%d body=%s", resp.Code, resp.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("expected rate limit after %d attempts, got=%d body=%s", loginRateLimitAttempts, resp.Code, resp.Body.String())
	}
	if strings.TrimSpace(resp.Header().Get("Retry-After")) == "" {
		t.Fatalf("expected Retry-After header on rate limit response")
	}
}

func TestRegisterRateLimit(t *testing.T) {
	server := newRawTestServer()
	body := `{"display_name":"Amina Diallo","email":"amina-rate@example.com","password":"correct-horse-battery","role":"homeowner"}`

	for attempt := 0; attempt < registerRateLimitAttempts; attempt++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.Handler.ServeHTTP(resp, req)

		if resp.Code == http.StatusTooManyRequests {
			t.Fatalf("rate limited too early at attempt %d: %s", attempt+1, resp.Body.String())
		}
		if resp.Code != http.StatusCreated && resp.Code != http.StatusConflict {
			t.Fatalf("expected created/conflict before limit, got=%d body=%s", resp.Code, resp.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("expected rate limit after %d attempts, got=%d body=%s", registerRateLimitAttempts, resp.Code, resp.Body.String())
	}
	if strings.TrimSpace(resp.Header().Get("Retry-After")) == "" {
		t.Fatalf("expected Retry-After header on rate limit response")
	}
}

func TestGuestInviteMutationRateLimit(t *testing.T) {
	server := newRawTestServer()
	path := "/api/v1/invites/private-token/messages"

	for attempt := 0; attempt < inviteRateLimitAttempts; attempt++ {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"body":"Checking the job status."}`))
		req.Header.Set("Content-Type", "application/json")
		resp := httptest.NewRecorder()
		server.Handler.ServeHTTP(resp, req)

		if resp.Code == http.StatusTooManyRequests {
			t.Fatalf("guest mutation rate limited too early at attempt %d: %s", attempt+1, resp.Body.String())
		}
		if resp.Code != http.StatusNotFound {
			t.Fatalf("expected invalid invite to remain not found before limit, got=%d body=%s", resp.Code, resp.Body.String())
		}
	}

	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"body":"Checking the job status."}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("expected guest mutation rate limit after %d attempts, got=%d body=%s", inviteRateLimitAttempts, resp.Code, resp.Body.String())
	}
	if strings.TrimSpace(resp.Header().Get("Retry-After")) == "" {
		t.Fatal("expected Retry-After header on guest mutation rate limit response")
	}

	// Limits are isolated per private link so abuse of one link does not block another contractor.
	isolatedReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/another-private-token/messages", bytes.NewBufferString(`{"body":"Different job."}`))
	isolatedReq.Header.Set("Content-Type", "application/json")
	isolatedResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(isolatedResp, isolatedReq)
	if isolatedResp.Code != http.StatusNotFound {
		t.Fatalf("expected a different invite token to have its own limit, got=%d body=%s", isolatedResp.Code, isolatedResp.Body.String())
	}

	// Read-only status checks remain available while a mutation key is limited.
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/private-token", nil)
	getResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(getResp, getReq)
	if getResp.Code != http.StatusNotFound {
		t.Fatalf("expected invite reads to bypass the mutation limit, got=%d body=%s", getResp.Code, getResp.Body.String())
	}
}

func TestHealthRoute(t *testing.T) {
	server := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status mismatch: got=%d want=%d", resp.Code, http.StatusOK)
	}

	var payload map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload["service"] != "mycasapro-app" {
		t.Fatalf("service mismatch: got=%v", payload["service"])
	}
}

type failingHealthStore struct {
	store.Store
}

func (failingHealthStore) Ping(context.Context) error {
	return errors.New("database unavailable")
}

func TestHealthRouteFailsWhenStoreIsUnavailable(t *testing.T) {
	repository := store.NewMemoryStore()
	server := NewServerWithStore(testConfig(), failingHealthStore{Store: repository})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusServiceUnavailable || !strings.Contains(resp.Body.String(), `"ok":false`) {
		t.Fatalf("unhealthy store response: got=%d body=%s", resp.Code, resp.Body.String())
	}
}

type failingDashboardStore struct {
	store.Store
}

func (f failingDashboardStore) GetHomeownerDashboard(context.Context, string) (domain.HomeownerDashboard, error) {
	return domain.HomeownerDashboard{}, errors.New("dial tcp 10.0.0.7:5432: connect: connection refused")
}

func TestRequestsIncludeRequestIDHeader(t *testing.T) {
	server := newRawTestServer()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	resp := httptest.NewRecorder()

	server.Handler.ServeHTTP(resp, req)

	requestID := strings.TrimSpace(resp.Header().Get("X-Request-Id"))
	if requestID == "" {
		t.Fatal("expected X-Request-Id header")
	}
}

func TestInternalErrorsAreSanitized(t *testing.T) {
	server := newSecuredTestServer(testConfig(), failingDashboardStore{Store: store.NewMemoryStore()})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/homeowner-1/dashboard", nil)
	resp := httptest.NewRecorder()

	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected internal error status, got=%d body=%s", resp.Code, resp.Body.String())
	}
	if strings.Contains(resp.Body.String(), "dial tcp") {
		t.Fatalf("response leaked internal error details: %s", resp.Body.String())
	}
	if !strings.Contains(resp.Body.String(), "dashboard is temporarily unavailable") {
		t.Fatalf("expected sanitized dashboard error, got=%s", resp.Body.String())
	}
}

func TestMetaRoute(t *testing.T) {
	server := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status mismatch: got=%d want=%d", resp.Code, http.StatusOK)
	}

	var payload struct {
		Product       string   `json:"product"`
		Modules       []string `json:"modules"`
		EmailDelivery bool     `json:"email_delivery"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if payload.Product != "home-maintenance" {
		t.Fatalf("product mismatch: got=%q", payload.Product)
	}
	if len(payload.Modules) == 0 {
		t.Fatal("expected modules")
	}
	if payload.EmailDelivery {
		t.Fatal("email delivery should be disabled in the default test environment")
	}
}

func TestMetaReportsEmailDeliveryCapability(t *testing.T) {
	cfg := testConfig()
	cfg.MailMode = "smtp"
	server := newSecuredTestServer(cfg, store.NewMemoryStore())
	req := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("status mismatch: got=%d", resp.Code)
	}
	var payload struct {
		EmailDelivery bool `json:"email_delivery"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.EmailDelivery {
		t.Fatal("configured email delivery capability was not reported")
	}
}

func TestEmailInvitationQueuesDurableDelivery(t *testing.T) {
	repository := store.NewMemoryStore()
	cfg := testConfig()
	cfg.MailMode = "smtp"
	server := newSecuredTestServer(cfg, repository)
	ctx := context.Background()
	property, err := repository.CreateProperty(ctx, store.CreatePropertyInput{
		HomeownerUserID: "homeowner-email", Label: "Home", AddressLine1: "1 Main St", City: "Oakland", Region: "CA", PostalCode: "94607",
	})
	if err != nil {
		t.Fatal(err)
	}
	workRequest, err := repository.CreateWorkRequest(ctx, store.CreateWorkRequestInput{
		HomeownerUserID: "homeowner-email", PropertyID: property.ID, Title: "Repair the porch light", Category: "electrical",
		Area: "front porch", Urgency: "medium", Description: "The light no longer turns on.",
	})
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/v1/homeowners/homeowner-email/work-requests/" + workRequest.ID + "/invites"
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"recipient_name":"Jordan Lee","recipient_email":"JORDAN@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create emailed invite: got=%d body=%s", resp.Code, resp.Body.String())
	}
	var payload struct {
		Invite   domain.WorkRequestInvite `json:"invite"`
		ShareURL string                   `json:"share_url"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Invite.RecipientEmail != "jordan@example.com" || payload.Invite.DeliveryStatus != domain.EmailDeliveryQueued {
		t.Fatalf("queued invite mismatch: %+v", payload.Invite)
	}

	queued, err := repository.ClaimEmailNotifications(ctx, time.Now().UTC().Add(time.Second), time.Now().UTC().Add(time.Minute), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(queued) != 1 || queued[0].AggregateID != payload.Invite.ID || !strings.Contains(queued[0].TextBody, payload.ShareURL) {
		t.Fatalf("email outbox mismatch: %+v", queued)
	}
	if err := repository.MarkEmailNotificationSent(ctx, queued[0].ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	invites, err := repository.ListWorkRequestInvites(ctx, "homeowner-email", workRequest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(invites) != 1 || invites[0].DeliveryStatus != domain.EmailDeliverySent {
		t.Fatalf("sent invitation status mismatch: %+v", invites)
	}
}

func TestEmailInvitationRequiresConfiguredDelivery(t *testing.T) {
	repository := store.NewMemoryStore()
	server := newSecuredTestServer(testConfig(), repository)
	ctx := context.Background()
	property, err := repository.CreateProperty(ctx, store.CreatePropertyInput{
		HomeownerUserID: "homeowner-no-email", Label: "Home", AddressLine1: "2 Main St", City: "Oakland", Region: "CA", PostalCode: "94607",
	})
	if err != nil {
		t.Fatal(err)
	}
	workRequest, err := repository.CreateWorkRequest(ctx, store.CreateWorkRequestInput{
		HomeownerUserID: "homeowner-no-email", PropertyID: property.ID, Title: "Repair", Category: "general",
		Area: "entry", Urgency: "medium", Description: "Repair needed.",
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/homeowners/homeowner-no-email/work-requests/" + workRequest.ID + "/invites"
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{"recipient_email":"contractor@example.com"}`))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)
	if resp.Code != http.StatusServiceUnavailable || !strings.Contains(resp.Body.String(), "email_unavailable") {
		t.Fatalf("email-disabled response: got=%d body=%s", resp.Code, resp.Body.String())
	}
	invites, err := repository.ListWorkRequestInvites(ctx, "homeowner-no-email", workRequest.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(invites) != 0 {
		t.Fatalf("disabled email should not create invite: %+v", invites)
	}
}

func TestCreatePropertyAndDashboardFlow(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-1"

	propertyBody := `{
		"label":"Main House",
		"address_line_1":"123 Cedar St",
		"city":"Oakland",
		"region":"CA",
		"postal_code":"94607",
		"country_code":"US"
	}`
	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(propertyBody))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)

	if propertyResp.Code != http.StatusCreated {
		t.Fatalf("create property status mismatch: got=%d body=%s", propertyResp.Code, propertyResp.Body.String())
	}

	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal property: %v", err)
	}
	if property.ID == "" {
		t.Fatal("expected property id")
	}

	workRequestBody, _ := json.Marshal(map[string]string{
		"property_id":      property.ID,
		"title":            "Kitchen sink leak",
		"category":         "plumbing",
		"area":             "kitchen",
		"urgency":          "high",
		"description":      "Water is pooling under the sink every night.",
		"preferred_timing": "weekday mornings",
	})
	workReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBuffer(workRequestBody))
	workReq.Header.Set("Content-Type", "application/json")
	workResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workResp, workReq)

	if workResp.Code != http.StatusCreated {
		t.Fatalf("create work request status mismatch: got=%d body=%s", workResp.Code, workResp.Body.String())
	}

	dashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/dashboard", nil)
	dashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(dashboardResp, dashboardReq)

	if dashboardResp.Code != http.StatusOK {
		t.Fatalf("dashboard status mismatch: got=%d body=%s", dashboardResp.Code, dashboardResp.Body.String())
	}

	var dashboard domain.HomeownerDashboard
	if err := json.Unmarshal(dashboardResp.Body.Bytes(), &dashboard); err != nil {
		t.Fatalf("unmarshal dashboard: %v", err)
	}
	if dashboard.Summary.PropertyCount != 1 {
		t.Fatalf("property count mismatch: got=%d", dashboard.Summary.PropertyCount)
	}
	if dashboard.Summary.OpenRepairCount != 1 {
		t.Fatalf("open repair count mismatch: got=%d", dashboard.Summary.OpenRepairCount)
	}
	if len(dashboard.Properties) != 1 {
		t.Fatalf("properties length mismatch: got=%d", len(dashboard.Properties))
	}
	if len(dashboard.WorkRequests) != 1 {
		t.Fatalf("work requests length mismatch: got=%d", len(dashboard.WorkRequests))
	}
}

func TestCreateWorkRequestRequiresOwnedProperty(t *testing.T) {
	server := newTestServer()

	body := `{
		"property_id":"prop-missing",
		"title":"Broken window latch",
		"category":"windows",
		"area":"bedroom",
		"urgency":"medium",
		"description":"Latch no longer closes."
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/homeowner-2/work-requests", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusNotFound {
		t.Fatalf("status mismatch: got=%d body=%s", resp.Code, resp.Body.String())
	}
}

func TestListPropertiesEmptyState(t *testing.T) {
	server := newTestServer()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/homeowner-empty/properties", nil)
	resp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resp, req)

	if resp.Code != http.StatusOK {
		t.Fatalf("status mismatch: got=%d body=%s", resp.Code, resp.Body.String())
	}

	var payload struct {
		Properties []domain.Property `json:"properties"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if len(payload.Properties) != 0 {
		t.Fatalf("expected empty properties, got=%d", len(payload.Properties))
	}
}

func TestHomeownerControlsMarketplaceVisibilityAndAwards(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-3"
	contractorID := "contractor-1"

	propertyBody := `{
		"label":"Rental House",
		"address_line_1":"8 Pine Ave",
		"city":"Portland",
		"region":"OR",
		"postal_code":"97205",
		"country_code":"US"
	}`
	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(propertyBody))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)

	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal property: %v", err)
	}

	workRequestBody, _ := json.Marshal(map[string]string{
		"property_id": property.ID,
		"title":       "Bathroom fan replacement",
		"category":    "electrical",
		"area":        "bathroom",
		"urgency":     "medium",
		"description": "The fan no longer turns on.",
	})
	workReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBuffer(workRequestBody))
	workReq.Header.Set("Content-Type", "application/json")
	workResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workResp, workReq)

	var createdRequest domain.WorkRequest
	if err := json.Unmarshal(workResp.Body.Bytes(), &createdRequest); err != nil {
		t.Fatalf("unmarshal work request: %v", err)
	}

	orgReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/organizations", bytes.NewBufferString(`{"name":"Northside Repairs"}`))
	orgReq.Header.Set("Content-Type", "application/json")
	orgResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(orgResp, orgReq)

	if orgResp.Code != http.StatusCreated {
		t.Fatalf("create org status mismatch: got=%d body=%s", orgResp.Code, orgResp.Body.String())
	}

	var organization domain.Organization
	if err := json.Unmarshal(orgResp.Body.Bytes(), &organization); err != nil {
		t.Fatalf("unmarshal org: %v", err)
	}

	dashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/contractors/"+contractorID+"/dashboard", nil)
	dashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(dashboardResp, dashboardReq)
	if dashboardResp.Code != http.StatusOK {
		t.Fatalf("dashboard status mismatch: got=%d body=%s", dashboardResp.Code, dashboardResp.Body.String())
	}

	var dashboard domain.ContractorDashboard
	if err := json.Unmarshal(dashboardResp.Body.Bytes(), &dashboard); err != nil {
		t.Fatalf("unmarshal contractor dashboard: %v", err)
	}
	if dashboard.Summary.AvailableRequestCount != 0 {
		t.Fatalf("private request leaked to contractor dashboard: got=%d", dashboard.Summary.AvailableRequestCount)
	}

	publishWorkRequestForTest(t, server, homeownerID, createdRequest.ID)
	dashboardResp = httptest.NewRecorder()
	server.Handler.ServeHTTP(dashboardResp, dashboardReq)
	if err := json.Unmarshal(dashboardResp.Body.Bytes(), &dashboard); err != nil {
		t.Fatalf("unmarshal published contractor dashboard: %v", err)
	}
	if dashboard.Summary.AvailableRequestCount != 1 || len(dashboard.AvailableRequests) != 1 {
		t.Fatalf("published request missing from contractor dashboard: %+v", dashboard.Summary)
	}
	if dashboard.AvailableRequests[0].Property.City != "Portland" || len(dashboard.AvailableRequests[0].WorkRequest.Attachments) != 0 {
		t.Fatalf("marketplace opportunity was not redacted: %+v", dashboard.AvailableRequests[0])
	}

	interest := expressOpportunityInterestForTest(t, server, contractorID, organization.ID, createdRequest.ID)
	interestsReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/work-requests/"+createdRequest.ID+"/interests", nil)
	interestsResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(interestsResp, interestsReq)
	if interestsResp.Code != http.StatusOK || !strings.Contains(interestsResp.Body.String(), organization.Name) {
		t.Fatalf("homeowner interests response mismatch: got=%d body=%s", interestsResp.Code, interestsResp.Body.String())
	}
	project := awardOpportunityForTest(t, server, homeownerID, createdRequest.ID, interest.ID)
	if project.ContractorOrgID != organization.ID {
		t.Fatalf("awarded project organization mismatch: got=%s want=%s", project.ContractorOrgID, organization.ID)
	}

	dashboardResp = httptest.NewRecorder()
	server.Handler.ServeHTTP(dashboardResp, dashboardReq)
	if dashboardResp.Code != http.StatusOK {
		t.Fatalf("dashboard status mismatch after convert: got=%d body=%s", dashboardResp.Code, dashboardResp.Body.String())
	}
	if err := json.Unmarshal(dashboardResp.Body.Bytes(), &dashboard); err != nil {
		t.Fatalf("unmarshal contractor dashboard: %v", err)
	}
	if dashboard.Summary.AvailableRequestCount != 0 {
		t.Fatalf("expected no available requests after convert, got=%d", dashboard.Summary.AvailableRequestCount)
	}
	if dashboard.Summary.ActiveProjectCount != 1 {
		t.Fatalf("expected one active project, got=%d", dashboard.Summary.ActiveProjectCount)
	}
}

func TestHomeownerProjectDetailAfterConversion(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-4"
	contractorID := "contractor-4"

	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(`{
		"label":"Townhouse",
		"address_line_1":"22 Harbor Way",
		"city":"San Diego",
		"region":"CA",
		"postal_code":"92101",
		"country_code":"US"
	}`))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)

	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal property: %v", err)
	}

	workRequestReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBufferString(`{
		"property_id":"`+property.ID+`",
		"title":"Water heater issue",
		"category":"plumbing",
		"area":"garage",
		"urgency":"high",
		"description":"Pilot light will not stay on."
	}`))
	workRequestReq.Header.Set("Content-Type", "application/json")
	workRequestResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workRequestResp, workRequestReq)

	var workRequest domain.WorkRequest
	if err := json.Unmarshal(workRequestResp.Body.Bytes(), &workRequest); err != nil {
		t.Fatalf("unmarshal work request: %v", err)
	}

	orgReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/organizations", bytes.NewBufferString(`{"name":"Harbor Mechanical"}`))
	orgReq.Header.Set("Content-Type", "application/json")
	orgResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(orgResp, orgReq)

	var organization domain.Organization
	if err := json.Unmarshal(orgResp.Body.Bytes(), &organization); err != nil {
		t.Fatalf("unmarshal organization: %v", err)
	}

	publishWorkRequestForTest(t, server, homeownerID, workRequest.ID)
	interest := expressOpportunityInterestForTest(t, server, contractorID, organization.ID, workRequest.ID)
	project := awardOpportunityForTest(t, server, homeownerID, workRequest.ID, interest.ID)

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID, nil)
	detailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(detailResp, detailReq)
	if detailResp.Code != http.StatusOK {
		t.Fatalf("detail status mismatch: got=%d body=%s", detailResp.Code, detailResp.Body.String())
	}

	var detail domain.ProjectDetail
	if err := json.Unmarshal(detailResp.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal detail: %v", err)
	}
	if detail.ViewerRole != "homeowner" {
		t.Fatalf("viewer role mismatch: got=%s", detail.ViewerRole)
	}
	if detail.Item.Project.ID != project.ID {
		t.Fatalf("project mismatch: got=%s want=%s", detail.Item.Project.ID, project.ID)
	}
	if detail.Item.WorkRequest == nil || detail.Item.WorkRequest.ID != workRequest.ID {
		t.Fatalf("expected linked work request in detail")
	}
	if len(detail.Timeline) == 0 {
		t.Fatal("expected project timeline")
	}
}

func TestEstimateWorkflowRoutes(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-5"
	contractorID := "contractor-5"

	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(`{
		"label":"Duplex",
		"address_line_1":"40 Linden Ave",
		"city":"Sacramento",
		"region":"CA",
		"postal_code":"95814",
		"country_code":"US"
	}`))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)

	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal property: %v", err)
	}

	workRequestReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBufferString(`{
		"property_id":"`+property.ID+`",
		"title":"Front door repair",
		"category":"carpentry",
		"area":"entry",
		"urgency":"medium",
		"description":"Door sticks and the deadbolt is misaligned."
	}`))
	workRequestReq.Header.Set("Content-Type", "application/json")
	workRequestResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workRequestResp, workRequestReq)

	var workRequest domain.WorkRequest
	if err := json.Unmarshal(workRequestResp.Body.Bytes(), &workRequest); err != nil {
		t.Fatalf("unmarshal work request: %v", err)
	}

	orgReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/organizations", bytes.NewBufferString(`{"name":"Door Doctor"}`))
	orgReq.Header.Set("Content-Type", "application/json")
	orgResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(orgResp, orgReq)

	var organization domain.Organization
	if err := json.Unmarshal(orgResp.Body.Bytes(), &organization); err != nil {
		t.Fatalf("unmarshal organization: %v", err)
	}

	publishWorkRequestForTest(t, server, homeownerID, workRequest.ID)
	interest := expressOpportunityInterestForTest(t, server, contractorID, organization.ID, workRequest.ID)
	project := awardOpportunityForTest(t, server, homeownerID, workRequest.ID, interest.ID)

	estimateReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/estimates", bytes.NewBufferString(`{
		"summary":"Replace strike plate and plane front door",
		"deposit_amount_cents":6000,
		"line_items":[
			{"label":"Labor","amount_cents":14000},
			{"label":"Materials","amount_cents":4000}
		]
	}`))
	estimateReq.Header.Set("Content-Type", "application/json")
	estimateResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(estimateResp, estimateReq)
	if estimateResp.Code != http.StatusCreated {
		t.Fatalf("create estimate status mismatch: got=%d body=%s", estimateResp.Code, estimateResp.Body.String())
	}

	var estimate domain.Estimate
	if err := json.Unmarshal(estimateResp.Body.Bytes(), &estimate); err != nil {
		t.Fatalf("unmarshal estimate: %v", err)
	}
	if estimate.Status != domain.EstimateStatusSent {
		t.Fatalf("estimate status mismatch: got=%s", estimate.Status)
	}

	approveReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/estimates/"+estimate.ID+"/approve", bytes.NewBuffer(nil))
	approveResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(approveResp, approveReq)
	if approveResp.Code != http.StatusOK {
		t.Fatalf("approve estimate status mismatch: got=%d body=%s", approveResp.Code, approveResp.Body.String())
	}

	appointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/appointments", bytes.NewBufferString(`{
		"title":"On-site visit",
		"notes":"Confirm measurements and hardware finish.",
		"starts_at":"2026-08-01T17:00:00Z",
		"ends_at":"2026-08-01T18:00:00Z"
	}`))
	appointmentReq.Header.Set("Content-Type", "application/json")
	appointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(appointmentResp, appointmentReq)
	if appointmentResp.Code != http.StatusCreated {
		t.Fatalf("create appointment status mismatch: got=%d body=%s", appointmentResp.Code, appointmentResp.Body.String())
	}
	var appointment domain.Appointment
	if err := json.Unmarshal(appointmentResp.Body.Bytes(), &appointment); err != nil {
		t.Fatalf("unmarshal appointment: %v", err)
	}
	if appointment.Status != domain.AppointmentStatusProposed {
		t.Fatalf("appointment proposal status mismatch: got=%s", appointment.Status)
	}
	confirmAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/appointments/"+appointment.ID+"/approve", bytes.NewBufferString(`{
		"note":"Front gate will be open."
	}`))
	confirmAppointmentReq.Header.Set("Content-Type", "application/json")
	confirmAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(confirmAppointmentResp, confirmAppointmentReq)
	if confirmAppointmentResp.Code != http.StatusOK {
		t.Fatalf("confirm appointment status mismatch: got=%d body=%s", confirmAppointmentResp.Code, confirmAppointmentResp.Body.String())
	}

	invoiceBody, _ := json.Marshal(map[string]any{
		"summary": "Deposit request for materials", "notes": "Covers lockset and trim replacement parts.",
		"amount_cents": 6000, "due_at": "2026-08-03T17:00:00Z",
		"allocations": []map[string]any{{"source_type": "estimate", "source_id": estimate.ID, "amount_cents": 6000}},
	})
	invoiceReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/invoices", bytes.NewBuffer(invoiceBody))
	invoiceReq.Header.Set("Content-Type", "application/json")
	invoiceResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(invoiceResp, invoiceReq)
	if invoiceResp.Code != http.StatusCreated {
		t.Fatalf("create invoice status mismatch: got=%d body=%s", invoiceResp.Code, invoiceResp.Body.String())
	}

	var invoice domain.Invoice
	if err := json.Unmarshal(invoiceResp.Body.Bytes(), &invoice); err != nil {
		t.Fatalf("unmarshal invoice: %v", err)
	}
	if len(invoice.Allocations) != 1 || invoice.Allocations[0].SourceID != estimate.ID {
		t.Fatalf("invoice scope allocation mismatch: %+v", invoice.Allocations)
	}

	paymentReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/invoices/"+invoice.ID+"/payments", bytes.NewBufferString(`{
		"amount_cents":6000,
		"method":"bank_transfer",
		"reference":"BANK-API-001",
		"note":"Paid from the homeowner dashboard."
	}`))
	paymentReq.Header.Set("Content-Type", "application/json")
	paymentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(paymentResp, paymentReq)
	if paymentResp.Code != http.StatusOK {
		t.Fatalf("record payment status mismatch: got=%d body=%s", paymentResp.Code, paymentResp.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID, nil)
	detailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(detailResp, detailReq)
	if detailResp.Code != http.StatusOK {
		t.Fatalf("detail status mismatch: got=%d body=%s", detailResp.Code, detailResp.Body.String())
	}

	var detail domain.ProjectDetail
	if err := json.Unmarshal(detailResp.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal detail: %v", err)
	}
	if len(detail.Estimates) != 1 {
		t.Fatalf("estimate count mismatch: got=%d", len(detail.Estimates))
	}
	if detail.Estimates[0].Status != domain.EstimateStatusApproved {
		t.Fatalf("approved estimate mismatch: got=%s", detail.Estimates[0].Status)
	}
	if detail.Item.Project.Status != domain.ProjectStatusScheduled {
		t.Fatalf("project status mismatch: got=%s", detail.Item.Project.Status)
	}
	if len(detail.Appointments) != 1 {
		t.Fatalf("appointment count mismatch: got=%d", len(detail.Appointments))
	}
	if detail.Appointments[0].Status != domain.AppointmentStatusScheduled || detail.Appointments[0].DecisionNote != "Front gate will be open." {
		t.Fatalf("confirmed appointment mismatch: %+v", detail.Appointments[0])
	}
	if len(detail.Invoices) != 1 {
		t.Fatalf("invoice count mismatch: got=%d", len(detail.Invoices))
	}
	if detail.Invoices[0].Status != domain.InvoiceStatusPaid {
		t.Fatalf("invoice status mismatch: got=%s", detail.Invoices[0].Status)
	}
	if len(detail.Invoices[0].Payments) != 1 {
		t.Fatalf("invoice payment count mismatch: got=%d", len(detail.Invoices[0].Payments))
	}
	if detail.Invoices[0].Payments[0].Method != "bank_transfer" || detail.Invoices[0].Payments[0].Reference != "BANK-API-001" || detail.Invoices[0].Payments[0].Source != "manual" {
		t.Fatalf("invoice payment receipt details mismatch: %+v", detail.Invoices[0].Payments[0])
	}
	if len(detail.Invoices[0].Allocations) != 1 || detail.Invoices[0].Allocations[0].SourceID != estimate.ID {
		t.Fatalf("invoice scope allocation missing from detail: %+v", detail.Invoices[0].Allocations)
	}
	cancelAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/appointments/"+appointment.ID+"/cancel", bytes.NewBufferString(`{"note":"Parts shipment was delayed."}`))
	cancelAppointmentReq.Header.Set("Content-Type", "application/json")
	cancelAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancelAppointmentResp, cancelAppointmentReq)
	if cancelAppointmentResp.Code != http.StatusOK {
		t.Fatalf("cancel appointment status mismatch: got=%d body=%s", cancelAppointmentResp.Code, cancelAppointmentResp.Body.String())
	}
	var cancelledAppointment domain.Appointment
	if err := json.Unmarshal(cancelAppointmentResp.Body.Bytes(), &cancelledAppointment); err != nil {
		t.Fatalf("unmarshal cancelled appointment: %v", err)
	}
	if cancelledAppointment.Status != domain.AppointmentStatusCancelled || cancelledAppointment.CancellationNote != "Parts shipment was delayed." {
		t.Fatalf("cancelled appointment mismatch: %+v", cancelledAppointment)
	}
	postCancelDetailReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID, nil)
	postCancelDetailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(postCancelDetailResp, postCancelDetailReq)
	if postCancelDetailResp.Code != http.StatusOK {
		t.Fatalf("post-cancel detail status mismatch: got=%d body=%s", postCancelDetailResp.Code, postCancelDetailResp.Body.String())
	}
	if err := json.Unmarshal(postCancelDetailResp.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal post-cancel detail: %v", err)
	}
	if detail.Item.Project.Status != domain.ProjectStatusApproved || detail.Appointments[0].Status != domain.AppointmentStatusCancelled {
		t.Fatalf("post-cancel project mismatch: %+v", detail)
	}
	startWorkReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/start", nil)
	startWorkResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(startWorkResp, startWorkReq)
	if startWorkResp.Code != http.StatusOK {
		t.Fatalf("start work status mismatch: got=%d body=%s", startWorkResp.Code, startWorkResp.Body.String())
	}
	var startedProject domain.Project
	if err := json.Unmarshal(startWorkResp.Body.Bytes(), &startedProject); err != nil {
		t.Fatalf("unmarshal started project: %v", err)
	}
	if startedProject.Status != domain.ProjectStatusInProgress || startedProject.StartedAt == nil {
		t.Fatalf("started project mismatch: %+v", startedProject)
	}
	progressReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/work-updates", bytes.NewBufferString(`{"kind":"progress","summary":"Removed the old lockset and confirmed the replacement dimensions."}`))
	progressReq.Header.Set("Content-Type", "application/json")
	progressResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(progressResp, progressReq)
	if progressResp.Code != http.StatusCreated || !strings.Contains(progressResp.Body.String(), `"kind":"progress"`) {
		t.Fatalf("progress update mismatch: got=%d body=%s", progressResp.Code, progressResp.Body.String())
	}
	blockedReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/work-updates", bytes.NewBufferString(`{"kind":"blocked","summary":"The replacement through-bolt is too short for this door."}`))
	blockedReq.Header.Set("Content-Type", "application/json")
	blockedResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(blockedResp, blockedReq)
	if blockedResp.Code != http.StatusCreated || !strings.Contains(blockedResp.Body.String(), `"kind":"blocked"`) {
		t.Fatalf("blocked update mismatch: got=%d body=%s", blockedResp.Code, blockedResp.Body.String())
	}
	blockedCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/completion-claims", bytes.NewBufferString(`{"summary":"This must not submit while blocked."}`))
	blockedCompletionReq.Header.Set("Content-Type", "application/json")
	blockedCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(blockedCompletionResp, blockedCompletionReq)
	if blockedCompletionResp.Code != http.StatusConflict {
		t.Fatalf("blocked completion was accepted: got=%d body=%s", blockedCompletionResp.Code, blockedCompletionResp.Body.String())
	}
	resumeReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/work-updates", bytes.NewBufferString(`{"kind":"resumed","summary":"The correct hardware arrived and installation resumed."}`))
	resumeReq.Header.Set("Content-Type", "application/json")
	resumeResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(resumeResp, resumeReq)
	if resumeResp.Code != http.StatusCreated || !strings.Contains(resumeResp.Body.String(), `"kind":"resumed"`) {
		t.Fatalf("resume update mismatch: got=%d body=%s", resumeResp.Code, resumeResp.Body.String())
	}
	changeOrderReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/change-orders", bytes.NewBufferString(`{
		"summary":"Replace damaged strike plate",
		"reason":"Hidden framing damage was found after removing the old lockset.",
		"line_items":[{"label":"Additional labor","amount_cents":12500},{"label":"Strike plate","amount_cents":3500}]
	}`))
	changeOrderReq.Header.Set("Content-Type", "application/json")
	changeOrderResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(changeOrderResp, changeOrderReq)
	if changeOrderResp.Code != http.StatusCreated {
		t.Fatalf("create change order mismatch: got=%d body=%s", changeOrderResp.Code, changeOrderResp.Body.String())
	}
	var changeOrder domain.ChangeOrder
	if err := json.Unmarshal(changeOrderResp.Body.Bytes(), &changeOrder); err != nil {
		t.Fatalf("unmarshal change order: %v", err)
	}
	if changeOrder.TotalDeltaCents != 16000 || changeOrder.Status != domain.ChangeOrderStatusProposed {
		t.Fatalf("change order mismatch: %+v", changeOrder)
	}
	pendingChangeCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/completion-claims", bytes.NewBufferString(`{"summary":"Must wait for scope approval."}`))
	pendingChangeCompletionReq.Header.Set("Content-Type", "application/json")
	pendingChangeCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(pendingChangeCompletionResp, pendingChangeCompletionReq)
	if pendingChangeCompletionResp.Code != http.StatusConflict {
		t.Fatalf("completion bypassed pending change order: got=%d body=%s", pendingChangeCompletionResp.Code, pendingChangeCompletionResp.Body.String())
	}
	approveChangeReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/change-orders/"+changeOrder.ID+"/approve", bytes.NewBufferString(`{"note":"Proceed with the repair."}`))
	approveChangeReq.Header.Set("Content-Type", "application/json")
	approveChangeResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(approveChangeResp, approveChangeReq)
	if approveChangeResp.Code != http.StatusOK || !strings.Contains(approveChangeResp.Body.String(), `"status":"approved"`) {
		t.Fatalf("approve change order mismatch: got=%d body=%s", approveChangeResp.Code, approveChangeResp.Body.String())
	}

	completionReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/completion-claims", bytes.NewBufferString(`{
		"summary":"Adjusted the strike plate, planed the door edge, tested the deadbolt, and cleaned the entry."
	}`))
	completionReq.Header.Set("Content-Type", "application/json")
	completionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(completionResp, completionReq)
	if completionResp.Code != http.StatusCreated {
		t.Fatalf("submit completion status mismatch: got=%d body=%s", completionResp.Code, completionResp.Body.String())
	}
	var completionClaim domain.ProjectCompletionClaim
	if err := json.Unmarshal(completionResp.Body.Bytes(), &completionClaim); err != nil {
		t.Fatalf("unmarshal completion claim: %v", err)
	}
	if completionClaim.Status != domain.CompletionClaimStatusSubmitted {
		t.Fatalf("completion claim status mismatch: got=%s", completionClaim.Status)
	}

	duplicateCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/completion-claims", bytes.NewBufferString(`{"summary":"Duplicate handoff"}`))
	duplicateCompletionReq.Header.Set("Content-Type", "application/json")
	duplicateCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(duplicateCompletionResp, duplicateCompletionReq)
	if duplicateCompletionResp.Code != http.StatusConflict {
		t.Fatalf("duplicate completion claim accepted: got=%d body=%s", duplicateCompletionResp.Code, duplicateCompletionResp.Body.String())
	}
	pendingDashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/dashboard", nil)
	pendingDashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(pendingDashboardResp, pendingDashboardReq)
	var pendingDashboard domain.HomeownerDashboard
	if err := json.Unmarshal(pendingDashboardResp.Body.Bytes(), &pendingDashboard); err != nil {
		t.Fatalf("unmarshal pending completion dashboard: %v", err)
	}
	if pendingDashboard.Summary.PendingApprovalCount != 1 || pendingDashboard.Summary.ActiveProjectCount != 1 {
		t.Fatalf("pending completion dashboard mismatch: %+v", pendingDashboard.Summary)
	}

	rejectCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/completion-claims/"+completionClaim.ID+"/reject", bytes.NewBufferString(`{"note":"The deadbolt still catches when the door is warm."}`))
	rejectCompletionReq.Header.Set("Content-Type", "application/json")
	rejectCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(rejectCompletionResp, rejectCompletionReq)
	if rejectCompletionResp.Code != http.StatusOK {
		t.Fatalf("reject completion status mismatch: got=%d body=%s", rejectCompletionResp.Code, rejectCompletionResp.Body.String())
	}

	secondCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/completion-claims", bytes.NewBufferString(`{
		"summary":"Realigned the deadbolt under load and verified ten clean lock cycles."
	}`))
	secondCompletionReq.Header.Set("Content-Type", "application/json")
	secondCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(secondCompletionResp, secondCompletionReq)
	if secondCompletionResp.Code != http.StatusCreated {
		t.Fatalf("resubmit completion status mismatch: got=%d body=%s", secondCompletionResp.Code, secondCompletionResp.Body.String())
	}
	var secondCompletionClaim domain.ProjectCompletionClaim
	if err := json.Unmarshal(secondCompletionResp.Body.Bytes(), &secondCompletionClaim); err != nil {
		t.Fatalf("unmarshal second completion claim: %v", err)
	}

	pngData := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	var completionUploadBody bytes.Buffer
	completionWriter := multipart.NewWriter(&completionUploadBody)
	completionPart, err := completionWriter.CreateFormFile("file", "finished-door.png")
	if err != nil {
		t.Fatalf("create completion evidence part: %v", err)
	}
	if _, err := completionPart.Write(pngData); err != nil {
		t.Fatalf("write completion evidence: %v", err)
	}
	if err := completionWriter.Close(); err != nil {
		t.Fatalf("close completion evidence writer: %v", err)
	}
	completionUploadPath := "/api/v1/contractors/" + contractorID + "/projects/" + project.ID + "/completion-claims/" + secondCompletionClaim.ID + "/attachments"
	completionUploadReq := httptest.NewRequest(http.MethodPost, completionUploadPath, &completionUploadBody)
	completionUploadReq.Header.Set("Content-Type", completionWriter.FormDataContentType())
	completionUploadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(completionUploadResp, completionUploadReq)
	if completionUploadResp.Code != http.StatusCreated {
		t.Fatalf("upload completion evidence status mismatch: got=%d body=%s", completionUploadResp.Code, completionUploadResp.Body.String())
	}
	var completionAttachment domain.Attachment
	if err := json.Unmarshal(completionUploadResp.Body.Bytes(), &completionAttachment); err != nil {
		t.Fatalf("unmarshal completion evidence: %v", err)
	}
	if completionAttachment.ID == "" || completionAttachment.CompletionClaimID != secondCompletionClaim.ID || completionAttachment.ContentType != "image/png" {
		t.Fatalf("completion evidence mismatch: %+v", completionAttachment)
	}
	completionDownloadPath := "/api/v1/homeowners/" + homeownerID + "/projects/" + project.ID + "/completion-claims/" + secondCompletionClaim.ID + "/attachments/" + completionAttachment.ID
	completionDownloadReq := httptest.NewRequest(http.MethodGet, completionDownloadPath, nil)
	completionDownloadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(completionDownloadResp, completionDownloadReq)
	if completionDownloadResp.Code != http.StatusOK || !bytes.Equal(completionDownloadResp.Body.Bytes(), pngData) {
		t.Fatalf("download completion evidence mismatch: got=%d body=%q", completionDownloadResp.Code, completionDownloadResp.Body.Bytes())
	}

	acceptCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/completion-claims/"+secondCompletionClaim.ID+"/accept", bytes.NewBufferString(`{"note":"Checked and accepted."}`))
	acceptCompletionReq.Header.Set("Content-Type", "application/json")
	acceptCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(acceptCompletionResp, acceptCompletionReq)
	if acceptCompletionResp.Code != http.StatusOK {
		t.Fatalf("accept completion status mismatch: got=%d body=%s", acceptCompletionResp.Code, acceptCompletionResp.Body.String())
	}

	warrantyReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/warranties", bytes.NewBufferString(`{
		"title":"One-year labor warranty",
		"terms":"Covers the lock installation and alignment labor for one year."
	}`))
	warrantyReq.Header.Set("Content-Type", "application/json")
	warrantyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(warrantyResp, warrantyReq)
	if warrantyResp.Code != http.StatusCreated {
		t.Fatalf("create warranty status mismatch: got=%d body=%s", warrantyResp.Code, warrantyResp.Body.String())
	}
	var warranty domain.ProjectWarranty
	if err := json.Unmarshal(warrantyResp.Body.Bytes(), &warranty); err != nil {
		t.Fatalf("unmarshal warranty: %v", err)
	}
	if warranty.ProjectID != project.ID || warranty.Title != "One-year labor warranty" || warranty.StartsAt.IsZero() {
		t.Fatalf("warranty mismatch: %+v", warranty)
	}

	finalDetailReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID, nil)
	finalDetailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(finalDetailResp, finalDetailReq)
	if finalDetailResp.Code != http.StatusOK {
		t.Fatalf("final detail status mismatch: got=%d body=%s", finalDetailResp.Code, finalDetailResp.Body.String())
	}
	if err := json.Unmarshal(finalDetailResp.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal final detail: %v", err)
	}
	if detail.Item.Project.Status != domain.ProjectStatusCompleted || len(detail.CompletionClaims) != 2 {
		t.Fatalf("completion flow project mismatch: status=%s claims=%+v", detail.Item.Project.Status, detail.CompletionClaims)
	}
	if detail.CompletionClaims[0].Status != domain.CompletionClaimStatusAccepted || detail.CompletionClaims[1].Status != domain.CompletionClaimStatusRejected {
		t.Fatalf("completion history mismatch: %+v", detail.CompletionClaims)
	}
	if len(detail.CompletionClaims[0].Attachments) != 1 || detail.CompletionClaims[0].Attachments[0].ID != completionAttachment.ID {
		t.Fatalf("completion evidence missing from project detail: %+v", detail.CompletionClaims[0].Attachments)
	}
	if len(detail.WorkUpdates) != 3 || detail.WorkUpdates[0].Kind != domain.ProjectWorkUpdateResumed {
		t.Fatalf("project work updates mismatch: %+v", detail.WorkUpdates)
	}
	if len(detail.ChangeOrders) != 1 || detail.ChangeOrders[0].Status != domain.ChangeOrderStatusApproved || detail.ChangeOrders[0].TotalDeltaCents != 16000 {
		t.Fatalf("project change orders mismatch: %+v", detail.ChangeOrders)
	}
	if len(detail.Warranties) != 1 || detail.Warranties[0].ID != warranty.ID {
		t.Fatalf("project warranties mismatch: %+v", detail.Warranties)
	}
	completionEvents := 0
	workUpdateEvents := 0
	changeOrderEvents := 0
	warrantyEvents := 0
	for _, event := range detail.Timeline {
		if strings.HasPrefix(event.EventType, "completion_") {
			completionEvents++
		}
		if event.EventType == "work_progress" || event.EventType == "work_blocked" || event.EventType == "work_resumed" {
			workUpdateEvents++
		}
		if strings.HasPrefix(event.EventType, "change_order_") {
			changeOrderEvents++
		}
		if event.EventType == "warranty_issued" {
			warrantyEvents++
		}
	}
	if completionEvents != 4 {
		t.Fatalf("completion timeline mismatch: got=%d timeline=%+v", completionEvents, detail.Timeline)
	}
	if changeOrderEvents != 2 {
		t.Fatalf("change-order timeline mismatch: got=%d timeline=%+v", changeOrderEvents, detail.Timeline)
	}
	if workUpdateEvents != 3 {
		t.Fatalf("work update timeline mismatch: got=%d timeline=%+v", workUpdateEvents, detail.Timeline)
	}
	if warrantyEvents != 1 {
		t.Fatalf("warranty timeline mismatch: got=%d timeline=%+v", warrantyEvents, detail.Timeline)
	}

	homeownerDashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/dashboard", nil)
	homeownerDashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(homeownerDashboardResp, homeownerDashboardReq)
	var homeownerDashboard domain.HomeownerDashboard
	if err := json.Unmarshal(homeownerDashboardResp.Body.Bytes(), &homeownerDashboard); err != nil {
		t.Fatalf("unmarshal completed homeowner dashboard: %v", err)
	}
	if homeownerDashboard.Summary.ActiveProjectCount != 0 || homeownerDashboard.Summary.CompletedProjectCount != 1 || len(homeownerDashboard.ProjectHistory) != 1 {
		t.Fatalf("completed homeowner dashboard mismatch: %+v", homeownerDashboard)
	}

	contractorDashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/contractors/"+contractorID+"/dashboard", nil)
	contractorDashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(contractorDashboardResp, contractorDashboardReq)
	var contractorDashboard domain.ContractorDashboard
	if err := json.Unmarshal(contractorDashboardResp.Body.Bytes(), &contractorDashboard); err != nil {
		t.Fatalf("unmarshal completed contractor dashboard: %v", err)
	}
	if contractorDashboard.Summary.ActiveProjectCount != 0 || contractorDashboard.Summary.CompletedProjectCount != 1 || len(contractorDashboard.ProjectHistory) != 1 {
		t.Fatalf("completed contractor dashboard mismatch: %+v", contractorDashboard)
	}

	replayAcceptanceReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/completion-claims/"+secondCompletionClaim.ID+"/accept", bytes.NewBufferString(`{}`))
	replayAcceptanceReq.Header.Set("Content-Type", "application/json")
	replayAcceptanceResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(replayAcceptanceResp, replayAcceptanceReq)
	if replayAcceptanceResp.Code != http.StatusConflict {
		t.Fatalf("completion decision replay accepted: got=%d body=%s", replayAcceptanceResp.Code, replayAcceptanceResp.Body.String())
	}

	var lateUploadBody bytes.Buffer
	lateWriter := multipart.NewWriter(&lateUploadBody)
	latePart, err := lateWriter.CreateFormFile("file", "late-photo.png")
	if err != nil {
		t.Fatalf("create late completion evidence part: %v", err)
	}
	if _, err := latePart.Write(pngData); err != nil {
		t.Fatalf("write late completion evidence: %v", err)
	}
	if err := lateWriter.Close(); err != nil {
		t.Fatalf("close late completion evidence writer: %v", err)
	}
	lateUploadReq := httptest.NewRequest(http.MethodPost, completionUploadPath, &lateUploadBody)
	lateUploadReq.Header.Set("Content-Type", lateWriter.FormDataContentType())
	lateUploadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(lateUploadResp, lateUploadReq)
	if lateUploadResp.Code != http.StatusConflict {
		t.Fatalf("completion evidence changed after acceptance: got=%d body=%s", lateUploadResp.Code, lateUploadResp.Body.String())
	}
}

func TestProjectMessageRoutesRespectVisibility(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-6"
	contractorID := "contractor-6"

	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(`{
		"label":"Cottage",
		"address_line_1":"11 Cedar Point",
		"city":"Tacoma",
		"region":"WA",
		"postal_code":"98402",
		"country_code":"US"
	}`))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)

	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal property: %v", err)
	}

	workRequestReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBufferString(`{
		"property_id":"`+property.ID+`",
		"title":"Exterior light flicker",
		"category":"electrical",
		"area":"porch",
		"urgency":"medium",
		"description":"Front porch light flickers at night."
	}`))
	workRequestReq.Header.Set("Content-Type", "application/json")
	workRequestResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workRequestResp, workRequestReq)

	var workRequest domain.WorkRequest
	if err := json.Unmarshal(workRequestResp.Body.Bytes(), &workRequest); err != nil {
		t.Fatalf("unmarshal work request: %v", err)
	}

	orgReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/organizations", bytes.NewBufferString(`{"name":"Bright Wire Co"}`))
	orgReq.Header.Set("Content-Type", "application/json")
	orgResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(orgResp, orgReq)

	var organization domain.Organization
	if err := json.Unmarshal(orgResp.Body.Bytes(), &organization); err != nil {
		t.Fatalf("unmarshal organization: %v", err)
	}

	publishWorkRequestForTest(t, server, homeownerID, workRequest.ID)
	interest := expressOpportunityInterestForTest(t, server, contractorID, organization.ID, workRequest.ID)
	project := awardOpportunityForTest(t, server, homeownerID, workRequest.ID, interest.ID)

	contractorMessageReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/messages", bytes.NewBufferString(`{
		"body":"I can take a look tomorrow after 2 PM.",
		"visibility":"shared"
	}`))
	contractorMessageReq.Header.Set("Content-Type", "application/json")
	contractorMessageResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(contractorMessageResp, contractorMessageReq)
	if contractorMessageResp.Code != http.StatusCreated {
		t.Fatalf("create contractor shared message status mismatch: got=%d body=%s", contractorMessageResp.Code, contractorMessageResp.Body.String())
	}

	internalMessageReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID+"/messages", bytes.NewBufferString(`{
		"body":"Bring dimmer tester and extra bulb.",
		"visibility":"internal"
	}`))
	internalMessageReq.Header.Set("Content-Type", "application/json")
	internalMessageResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(internalMessageResp, internalMessageReq)
	if internalMessageResp.Code != http.StatusCreated {
		t.Fatalf("create contractor internal message status mismatch: got=%d body=%s", internalMessageResp.Code, internalMessageResp.Body.String())
	}

	homeownerMessageReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID+"/messages", bytes.NewBufferString(`{
		"body":"Tomorrow works. Gate code is 1122."
	}`))
	homeownerMessageReq.Header.Set("Content-Type", "application/json")
	homeownerMessageResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(homeownerMessageResp, homeownerMessageReq)
	if homeownerMessageResp.Code != http.StatusCreated {
		t.Fatalf("create homeowner message status mismatch: got=%d body=%s", homeownerMessageResp.Code, homeownerMessageResp.Body.String())
	}

	homeownerDetailReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/projects/"+project.ID, nil)
	homeownerDetailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(homeownerDetailResp, homeownerDetailReq)
	if homeownerDetailResp.Code != http.StatusOK {
		t.Fatalf("homeowner detail status mismatch: got=%d body=%s", homeownerDetailResp.Code, homeownerDetailResp.Body.String())
	}

	var homeownerDetail domain.ProjectDetail
	if err := json.Unmarshal(homeownerDetailResp.Body.Bytes(), &homeownerDetail); err != nil {
		t.Fatalf("unmarshal homeowner detail: %v", err)
	}
	if len(homeownerDetail.Messages) != 2 {
		t.Fatalf("homeowner message count mismatch: got=%d", len(homeownerDetail.Messages))
	}

	contractorDetailReq := httptest.NewRequest(http.MethodGet, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID, nil)
	contractorDetailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(contractorDetailResp, contractorDetailReq)
	if contractorDetailResp.Code != http.StatusOK {
		t.Fatalf("contractor detail status mismatch: got=%d body=%s", contractorDetailResp.Code, contractorDetailResp.Body.String())
	}

	var contractorDetail domain.ProjectDetail
	if err := json.Unmarshal(contractorDetailResp.Body.Bytes(), &contractorDetail); err != nil {
		t.Fatalf("unmarshal contractor detail: %v", err)
	}
	if len(contractorDetail.Messages) != 3 {
		t.Fatalf("contractor message count mismatch: got=%d", len(contractorDetail.Messages))
	}
	internalFound := false
	for _, message := range contractorDetail.Messages {
		if message.Visibility == domain.MessageVisibilityInternal {
			internalFound = true
			break
		}
	}
	if !internalFound {
		t.Fatal("expected internal note in contractor detail")
	}
}

func TestWorkRequestAttachmentUploadAndDownload(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-attachments"

	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(`{
		"label":"Home",
		"address_line_1":"14 Market Street",
		"city":"Oakland",
		"region":"CA",
		"postal_code":"94607",
		"country_code":"US"
	}`))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)
	if propertyResp.Code != http.StatusCreated {
		t.Fatalf("create property status mismatch: got=%d body=%s", propertyResp.Code, propertyResp.Body.String())
	}
	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal property: %v", err)
	}

	workRequestReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBufferString(`{
		"property_id":"`+property.ID+`",
		"title":"Water under sink",
		"category":"plumbing",
		"area":"kitchen",
		"urgency":"high",
		"description":"Water appears after the faucet runs."
	}`))
	workRequestReq.Header.Set("Content-Type", "application/json")
	workRequestResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workRequestResp, workRequestReq)
	if workRequestResp.Code != http.StatusCreated {
		t.Fatalf("create work request status mismatch: got=%d body=%s", workRequestResp.Code, workRequestResp.Body.String())
	}
	var workRequest domain.WorkRequest
	if err := json.Unmarshal(workRequestResp.Body.Bytes(), &workRequest); err != nil {
		t.Fatalf("unmarshal work request: %v", err)
	}

	pngData := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	var uploadBody bytes.Buffer
	writer := multipart.NewWriter(&uploadBody)
	part, err := writer.CreateFormFile("file", "leak.png")
	if err != nil {
		t.Fatalf("create multipart file: %v", err)
	}
	if _, err := part.Write(pngData); err != nil {
		t.Fatalf("write multipart file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	uploadPath := "/api/v1/homeowners/" + homeownerID + "/work-requests/" + workRequest.ID + "/attachments"
	uploadReq := httptest.NewRequest(http.MethodPost, uploadPath, &uploadBody)
	uploadReq.Header.Set("Content-Type", writer.FormDataContentType())
	uploadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(uploadResp, uploadReq)
	if uploadResp.Code != http.StatusCreated {
		t.Fatalf("upload attachment status mismatch: got=%d body=%s", uploadResp.Code, uploadResp.Body.String())
	}
	var attachment struct {
		ID          string `json:"id"`
		ContentType string `json:"content_type"`
		ContentPath string `json:"content_path"`
	}
	if err := json.Unmarshal(uploadResp.Body.Bytes(), &attachment); err != nil {
		t.Fatalf("unmarshal attachment: %v", err)
	}
	if attachment.ID == "" || attachment.ContentType != "image/png" || attachment.ContentPath == "" {
		t.Fatalf("unexpected attachment payload: %+v", attachment)
	}

	downloadReq := httptest.NewRequest(http.MethodGet, attachment.ContentPath, nil)
	downloadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(downloadResp, downloadReq)
	if downloadResp.Code != http.StatusOK {
		t.Fatalf("download attachment status mismatch: got=%d body=%s", downloadResp.Code, downloadResp.Body.String())
	}
	if !bytes.Equal(downloadResp.Body.Bytes(), pngData) {
		t.Fatal("downloaded attachment bytes do not match upload")
	}
	if got := downloadResp.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("download content type mismatch: got=%q", got)
	}
	unauthorizedPath := "/api/v1/homeowners/someone-else/work-requests/" + workRequest.ID + "/attachments/" + attachment.ID
	unauthorizedReq := httptest.NewRequest(http.MethodGet, unauthorizedPath, nil)
	unauthorizedResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(unauthorizedResp, unauthorizedReq)
	if unauthorizedResp.Code != http.StatusNotFound {
		t.Fatalf("other homeowner download status mismatch: got=%d body=%s", unauthorizedResp.Code, unauthorizedResp.Body.String())
	}

	contractorID := "contractor-attachments"
	contractorPath := "/api/v1/contractors/" + contractorID + "/work-requests/" + workRequest.ID + "/attachments/" + attachment.ID
	availableDownloadReq := httptest.NewRequest(http.MethodGet, contractorPath, nil)
	availableDownloadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(availableDownloadResp, availableDownloadReq)
	if availableDownloadResp.Code != http.StatusNotFound {
		t.Fatalf("unassigned contractor attachment leaked: got=%d body=%s", availableDownloadResp.Code, availableDownloadResp.Body.String())
	}

	contractorDashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/contractors/"+contractorID+"/dashboard", nil)
	contractorDashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(contractorDashboardResp, contractorDashboardReq)
	if contractorDashboardResp.Code != http.StatusOK {
		t.Fatalf("contractor dashboard status mismatch: got=%d body=%s", contractorDashboardResp.Code, contractorDashboardResp.Body.String())
	}
	var contractorDashboard domain.ContractorDashboard
	if err := json.Unmarshal(contractorDashboardResp.Body.Bytes(), &contractorDashboard); err != nil {
		t.Fatalf("unmarshal contractor dashboard: %v", err)
	}
	if len(contractorDashboard.AvailableRequests) != 0 {
		t.Fatalf("private request leaked into contractor inbox: %+v", contractorDashboard.AvailableRequests)
	}

	orgReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/"+contractorID+"/organizations", bytes.NewBufferString(`{"name":"Attachment Repair Co"}`))
	orgReq.Header.Set("Content-Type", "application/json")
	orgResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(orgResp, orgReq)
	if orgResp.Code != http.StatusCreated {
		t.Fatalf("create attachment contractor organization status mismatch: got=%d body=%s", orgResp.Code, orgResp.Body.String())
	}
	var organization domain.Organization
	if err := json.Unmarshal(orgResp.Body.Bytes(), &organization); err != nil {
		t.Fatalf("unmarshal attachment contractor organization: %v", err)
	}
	publishWorkRequestForTest(t, server, homeownerID, workRequest.ID)
	contractorDashboardResp = httptest.NewRecorder()
	server.Handler.ServeHTTP(contractorDashboardResp, contractorDashboardReq)
	if err := json.Unmarshal(contractorDashboardResp.Body.Bytes(), &contractorDashboard); err != nil {
		t.Fatalf("unmarshal published contractor dashboard: %v", err)
	}
	if len(contractorDashboard.AvailableRequests) != 1 || len(contractorDashboard.AvailableRequests[0].WorkRequest.Attachments) != 0 {
		t.Fatalf("marketplace opportunity should not expose attachments: %+v", contractorDashboard.AvailableRequests)
	}
	interest := expressOpportunityInterestForTest(t, server, contractorID, organization.ID, workRequest.ID)
	project := awardOpportunityForTest(t, server, homeownerID, workRequest.ID, interest.ID)

	assignedDownloadReq := httptest.NewRequest(http.MethodGet, contractorPath, nil)
	assignedDownloadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(assignedDownloadResp, assignedDownloadReq)
	if assignedDownloadResp.Code != http.StatusOK {
		t.Fatalf("assigned contractor attachment status mismatch: got=%d body=%s", assignedDownloadResp.Code, assignedDownloadResp.Body.String())
	}
	otherContractorPath := "/api/v1/contractors/other-contractor/work-requests/" + workRequest.ID + "/attachments/" + attachment.ID
	otherContractorReq := httptest.NewRequest(http.MethodGet, otherContractorPath, nil)
	otherContractorResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(otherContractorResp, otherContractorReq)
	if otherContractorResp.Code != http.StatusNotFound {
		t.Fatalf("unassigned contractor attachment status mismatch: got=%d body=%s", otherContractorResp.Code, otherContractorResp.Body.String())
	}

	projectDetailReq := httptest.NewRequest(http.MethodGet, "/api/v1/contractors/"+contractorID+"/projects/"+project.ID, nil)
	projectDetailResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(projectDetailResp, projectDetailReq)
	if projectDetailResp.Code != http.StatusOK {
		t.Fatalf("attachment project detail status mismatch: got=%d body=%s", projectDetailResp.Code, projectDetailResp.Body.String())
	}
	var projectDetail domain.ProjectDetail
	if err := json.Unmarshal(projectDetailResp.Body.Bytes(), &projectDetail); err != nil {
		t.Fatalf("unmarshal attachment project detail: %v", err)
	}
	if projectDetail.Item.WorkRequest == nil || len(projectDetail.Item.WorkRequest.Attachments) != 1 {
		t.Fatalf("project detail attachment mismatch: %+v", projectDetail.Item.WorkRequest)
	}

	dashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/dashboard", nil)
	dashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(dashboardResp, dashboardReq)
	if dashboardResp.Code != http.StatusOK {
		t.Fatalf("dashboard status mismatch: got=%d body=%s", dashboardResp.Code, dashboardResp.Body.String())
	}
	var dashboard domain.HomeownerDashboard
	if err := json.Unmarshal(dashboardResp.Body.Bytes(), &dashboard); err != nil {
		t.Fatalf("unmarshal dashboard: %v", err)
	}
	if len(dashboard.WorkRequests) != 1 || len(dashboard.WorkRequests[0].Attachments) != 1 {
		t.Fatalf("dashboard attachment mismatch: %+v", dashboard.WorkRequests)
	}
}

func TestGuestInviteEstimateFlow(t *testing.T) {
	server := newTestServer()
	homeownerID := "homeowner-invite"

	propertyReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/properties", bytes.NewBufferString(`{
		"label":"Harbor House","address_line_1":"48 Private Way","city":"Oakland","region":"CA","postal_code":"94607","country_code":"US"
	}`))
	propertyReq.Header.Set("Content-Type", "application/json")
	propertyResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(propertyResp, propertyReq)
	if propertyResp.Code != http.StatusCreated {
		t.Fatalf("create invite property: got=%d body=%s", propertyResp.Code, propertyResp.Body.String())
	}
	var property domain.Property
	if err := json.Unmarshal(propertyResp.Body.Bytes(), &property); err != nil {
		t.Fatalf("unmarshal invite property: %v", err)
	}

	workReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests", bytes.NewBufferString(`{
		"property_id":"`+property.ID+`","title":"Repair the guest bath tile","category":"general","area":"Guest bathroom",
		"urgency":"medium","description":"Three floor tiles are loose near the shower.","preferred_timing":"Weekday mornings"
	}`))
	workReq.Header.Set("Content-Type", "application/json")
	workResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(workResp, workReq)
	if workResp.Code != http.StatusCreated {
		t.Fatalf("create invite request: got=%d body=%s", workResp.Code, workResp.Body.String())
	}
	var workRequest domain.WorkRequest
	if err := json.Unmarshal(workResp.Body.Bytes(), &workRequest); err != nil {
		t.Fatalf("unmarshal invite request: %v", err)
	}

	attachmentBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'e', 'v', 'i', 'd', 'e', 'n', 'c', 'e'}
	var attachmentBody bytes.Buffer
	attachmentWriter := multipart.NewWriter(&attachmentBody)
	attachmentPart, err := attachmentWriter.CreateFormFile("file", "loose-tile.png")
	if err != nil {
		t.Fatalf("create invite attachment: %v", err)
	}
	if _, err := attachmentPart.Write(attachmentBytes); err != nil {
		t.Fatalf("write invite attachment: %v", err)
	}
	if err := attachmentWriter.Close(); err != nil {
		t.Fatalf("close invite attachment: %v", err)
	}
	attachmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/work-requests/"+workRequest.ID+"/attachments", &attachmentBody)
	attachmentReq.Header.Set("Content-Type", attachmentWriter.FormDataContentType())
	attachmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(attachmentResp, attachmentReq)
	if attachmentResp.Code != http.StatusCreated {
		t.Fatalf("upload invite attachment: got=%d body=%s", attachmentResp.Code, attachmentResp.Body.String())
	}
	var attachment domain.Attachment
	if err := json.Unmarshal(attachmentResp.Body.Bytes(), &attachment); err != nil {
		t.Fatalf("unmarshal invite attachment: %v", err)
	}

	invitePath := "/api/v1/homeowners/" + homeownerID + "/work-requests/" + workRequest.ID + "/invites"
	inviteReq := httptest.NewRequest(http.MethodPost, invitePath, nil)
	inviteResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(inviteResp, inviteReq)
	if inviteResp.Code != http.StatusCreated {
		t.Fatalf("create invite: got=%d body=%s", inviteResp.Code, inviteResp.Body.String())
	}
	var invitePayload struct {
		Invite   domain.WorkRequestInvite `json:"invite"`
		ShareURL string                   `json:"share_url"`
	}
	if err := json.Unmarshal(inviteResp.Body.Bytes(), &invitePayload); err != nil {
		t.Fatalf("unmarshal invite: %v", err)
	}
	token := strings.TrimPrefix(invitePayload.ShareURL, "http://localhost:3000/invite/")
	if token == "" || token == invitePayload.ShareURL {
		t.Fatalf("unexpected share URL: %q", invitePayload.ShareURL)
	}
	competingInviteReq := httptest.NewRequest(http.MethodPost, invitePath, nil)
	competingInviteResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(competingInviteResp, competingInviteReq)
	if competingInviteResp.Code != http.StatusCreated {
		t.Fatalf("create competing invite: got=%d body=%s", competingInviteResp.Code, competingInviteResp.Body.String())
	}
	var competingInvitePayload struct {
		ShareURL string `json:"share_url"`
	}
	if err := json.Unmarshal(competingInviteResp.Body.Bytes(), &competingInvitePayload); err != nil {
		t.Fatalf("unmarshal competing invite: %v", err)
	}
	competingToken := strings.TrimPrefix(competingInvitePayload.ShareURL, "http://localhost:3000/invite/")

	publicReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	publicResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(publicResp, publicReq)
	if publicResp.Code != http.StatusOK {
		t.Fatalf("get public invite: got=%d body=%s", publicResp.Code, publicResp.Body.String())
	}
	if strings.Contains(publicResp.Body.String(), "48 Private Way") || strings.Contains(publicResp.Body.String(), homeownerID) {
		t.Fatalf("public invite leaked private property data: %s", publicResp.Body.String())
	}
	if !strings.Contains(publicResp.Body.String(), "Oakland") || !strings.Contains(publicResp.Body.String(), "Repair the guest bath tile") {
		t.Fatalf("public invite missing scoped task data: %s", publicResp.Body.String())
	}
	publicAttachmentPath := "/api/v1/invites/" + token + "/attachments/" + attachment.ID
	if !strings.Contains(publicResp.Body.String(), publicAttachmentPath) {
		t.Fatalf("public invite missing token-scoped attachment path: %s", publicResp.Body.String())
	}
	publicAttachmentReq := httptest.NewRequest(http.MethodGet, publicAttachmentPath, nil)
	publicAttachmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(publicAttachmentResp, publicAttachmentReq)
	if publicAttachmentResp.Code != http.StatusOK || !bytes.Equal(publicAttachmentResp.Body.Bytes(), attachmentBytes) {
		t.Fatalf("download invite attachment: got=%d body=%x", publicAttachmentResp.Code, publicAttachmentResp.Body.Bytes())
	}
	wrongAttachmentReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token+"/attachments/att_unknown", nil)
	wrongAttachmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(wrongAttachmentResp, wrongAttachmentReq)
	if wrongAttachmentResp.Code != http.StatusNotFound {
		t.Fatalf("cross-attachment invite access: got=%d body=%s", wrongAttachmentResp.Code, wrongAttachmentResp.Body.String())
	}

	estimateBody := `{
		"contractor_name":"Morgan Lee","business_name":"Lee Tile Works","email":"morgan@example.com",
		"summary":"Reset and grout three loose tiles.","available_timing":"Tuesday morning",
		"line_items":[{"label":"Labor","amount_cents":24000},{"label":"Materials","amount_cents":6500}]
	}`
	estimateReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/estimates", bytes.NewBufferString(estimateBody))
	estimateReq.Header.Set("Content-Type", "application/json")
	estimateResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(estimateResp, estimateReq)
	if estimateResp.Code != http.StatusCreated {
		t.Fatalf("submit guest estimate: got=%d body=%s", estimateResp.Code, estimateResp.Body.String())
	}
	var estimate domain.GuestEstimate
	if err := json.Unmarshal(estimateResp.Body.Bytes(), &estimate); err != nil {
		t.Fatalf("unmarshal guest estimate: %v", err)
	}
	if estimate.TotalAmountCents != 30500 || len(estimate.LineItems) != 2 {
		t.Fatalf("guest estimate total mismatch: %+v", estimate)
	}
	prematureMessageReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/messages", bytes.NewBufferString(`{"body":"Can we discuss access?"}`))
	prematureMessageReq.Header.Set("Content-Type", "application/json")
	prematureMessageResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(prematureMessageResp, prematureMessageReq)
	if prematureMessageResp.Code != http.StatusConflict {
		t.Fatalf("guest message was accepted before project award: got=%d body=%s", prematureMessageResp.Code, prematureMessageResp.Body.String())
	}

	duplicateReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/estimates", bytes.NewBufferString(estimateBody))
	duplicateReq.Header.Set("Content-Type", "application/json")
	duplicateResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(duplicateResp, duplicateReq)
	if duplicateResp.Code != http.StatusConflict {
		t.Fatalf("duplicate estimate status: got=%d body=%s", duplicateResp.Code, duplicateResp.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/work-requests/"+workRequest.ID+"/guest-estimates", nil)
	listResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(listResp, listReq)
	if listResp.Code != http.StatusOK || !strings.Contains(listResp.Body.String(), "Morgan Lee") {
		t.Fatalf("list guest estimates: got=%d body=%s", listResp.Code, listResp.Body.String())
	}

	approvePath := "/api/v1/homeowners/" + homeownerID + "/work-requests/" + workRequest.ID + "/guest-estimates/" + estimate.ID + "/approve"
	approveReq := httptest.NewRequest(http.MethodPost, approvePath, bytes.NewBufferString(`{"note":"Scope and timing approved."}`))
	approveReq.Header.Set("Content-Type", "application/json")
	approveResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(approveResp, approveReq)
	if approveResp.Code != http.StatusOK {
		t.Fatalf("approve guest estimate: got=%d body=%s", approveResp.Code, approveResp.Body.String())
	}
	var decision domain.GuestEstimateDecision
	if err := json.Unmarshal(approveResp.Body.Bytes(), &decision); err != nil {
		t.Fatalf("unmarshal guest estimate decision: %v", err)
	}
	if decision.Estimate.Status != domain.GuestEstimateStatusApproved || decision.Project == nil || decision.Project.ContractorOrgID == "" {
		t.Fatalf("approved guest estimate mismatch: %+v", decision)
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	statusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(statusResp, statusReq)
	if statusResp.Code != http.StatusOK || !strings.Contains(statusResp.Body.String(), `"status":"approved"`) || !strings.Contains(statusResp.Body.String(), decision.Project.ID) {
		t.Fatalf("guest decision status mismatch: got=%d body=%s", statusResp.Code, statusResp.Body.String())
	}
	if !strings.Contains(statusResp.Body.String(), "48 Private Way") {
		t.Fatalf("selected guest did not receive awarded work site: %s", statusResp.Body.String())
	}
	homeownerMessageReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+decision.Project.ID+"/messages", bytes.NewBufferString(`{"body":"Please use the side entrance when you arrive."}`))
	homeownerMessageReq.Header.Set("Content-Type", "application/json")
	homeownerMessageResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(homeownerMessageResp, homeownerMessageReq)
	if homeownerMessageResp.Code != http.StatusCreated {
		t.Fatalf("create homeowner message for guest: got=%d body=%s", homeownerMessageResp.Code, homeownerMessageResp.Body.String())
	}
	guestMessageReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/messages", bytes.NewBufferString(`{"body":"Understood. I will text when I am on the way."}`))
	guestMessageReq.Header.Set("Content-Type", "application/json")
	guestMessageResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestMessageResp, guestMessageReq)
	if guestMessageResp.Code != http.StatusCreated || !strings.Contains(guestMessageResp.Body.String(), "Lee Tile Works") {
		t.Fatalf("create guest project message: got=%d body=%s", guestMessageResp.Code, guestMessageResp.Body.String())
	}
	if strings.Contains(guestMessageResp.Body.String(), "project_id") || strings.Contains(guestMessageResp.Body.String(), "author_user_id") {
		t.Fatalf("guest message response leaked internal identifiers: %s", guestMessageResp.Body.String())
	}
	messageStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	messageStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(messageStatusResp, messageStatusReq)
	if messageStatusResp.Code != http.StatusOK || !strings.Contains(messageStatusResp.Body.String(), "Please use the side entrance") || !strings.Contains(messageStatusResp.Body.String(), "I will text when I am on the way") {
		t.Fatalf("guest project messages missing from invite: got=%d body=%s", messageStatusResp.Code, messageStatusResp.Body.String())
	}
	if strings.Contains(messageStatusResp.Body.String(), "author_user_id") {
		t.Fatalf("guest message history leaked user identifiers: %s", messageStatusResp.Body.String())
	}
	guestAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/appointments", bytes.NewBufferString(`{
		"title":"Tile repair visit","notes":"Bringing matching grout.",
		"starts_at":"2026-08-04T16:00:00Z","ends_at":"2026-08-04T18:00:00Z"
	}`))
	guestAppointmentReq.Header.Set("Content-Type", "application/json")
	guestAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestAppointmentResp, guestAppointmentReq)
	if guestAppointmentResp.Code != http.StatusCreated {
		t.Fatalf("guest appointment proposal: got=%d body=%s", guestAppointmentResp.Code, guestAppointmentResp.Body.String())
	}
	var guestAppointment domain.Appointment
	if err := json.Unmarshal(guestAppointmentResp.Body.Bytes(), &guestAppointment); err != nil {
		t.Fatalf("unmarshal guest appointment: %v", err)
	}
	if guestAppointment.Status != domain.AppointmentStatusProposed || guestAppointment.ProjectID != decision.Project.ID {
		t.Fatalf("guest appointment mismatch: %+v", guestAppointment)
	}
	duplicateAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/appointments", bytes.NewBufferString(`{
		"title":"Second visit","starts_at":"2026-08-05T16:00:00Z","ends_at":"2026-08-05T18:00:00Z"
	}`))
	duplicateAppointmentReq.Header.Set("Content-Type", "application/json")
	duplicateAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(duplicateAppointmentResp, duplicateAppointmentReq)
	if duplicateAppointmentResp.Code != http.StatusConflict {
		t.Fatalf("duplicate guest appointment was accepted: got=%d body=%s", duplicateAppointmentResp.Code, duplicateAppointmentResp.Body.String())
	}
	confirmGuestAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+decision.Project.ID+"/appointments/"+guestAppointment.ID+"/approve", bytes.NewBufferString(`{"note":"Side gate will be open."}`))
	confirmGuestAppointmentReq.Header.Set("Content-Type", "application/json")
	confirmGuestAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(confirmGuestAppointmentResp, confirmGuestAppointmentReq)
	if confirmGuestAppointmentResp.Code != http.StatusOK {
		t.Fatalf("confirm guest appointment: got=%d body=%s", confirmGuestAppointmentResp.Code, confirmGuestAppointmentResp.Body.String())
	}
	confirmedStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	confirmedStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(confirmedStatusResp, confirmedStatusReq)
	if confirmedStatusResp.Code != http.StatusOK || !strings.Contains(confirmedStatusResp.Body.String(), `"status":"scheduled"`) || !strings.Contains(confirmedStatusResp.Body.String(), "Side gate will be open.") {
		t.Fatalf("guest appointment status mismatch: got=%d body=%s", confirmedStatusResp.Code, confirmedStatusResp.Body.String())
	}
	var approvedTask struct {
		Invite struct {
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"invite"`
	}
	if err := json.Unmarshal(confirmedStatusResp.Body.Bytes(), &approvedTask); err != nil {
		t.Fatalf("unmarshal approved guest task: %v", err)
	}
	if !approvedTask.Invite.ExpiresAt.After(invitePayload.Invite.ExpiresAt.Add(80 * 24 * time.Hour)) {
		t.Fatalf("selected contractor project link was not extended: original=%s extended=%s", invitePayload.Invite.ExpiresAt, approvedTask.Invite.ExpiresAt)
	}
	cancelGuestAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/appointments/"+guestAppointment.ID+"/cancel", bytes.NewBufferString(`{"note":"Matching grout delivery was delayed."}`))
	cancelGuestAppointmentReq.Header.Set("Content-Type", "application/json")
	cancelGuestAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancelGuestAppointmentResp, cancelGuestAppointmentReq)
	if cancelGuestAppointmentResp.Code != http.StatusOK {
		t.Fatalf("cancel guest appointment: got=%d body=%s", cancelGuestAppointmentResp.Code, cancelGuestAppointmentResp.Body.String())
	}
	var cancelledGuestAppointment domain.Appointment
	if err := json.Unmarshal(cancelGuestAppointmentResp.Body.Bytes(), &cancelledGuestAppointment); err != nil {
		t.Fatalf("unmarshal cancelled guest appointment: %v", err)
	}
	if cancelledGuestAppointment.Status != domain.AppointmentStatusCancelled || cancelledGuestAppointment.CancellationNote != "Matching grout delivery was delayed." || cancelledGuestAppointment.CancelledAt == nil {
		t.Fatalf("cancelled guest appointment mismatch: %+v", cancelledGuestAppointment)
	}
	repeatGuestCancellationReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/appointments/"+guestAppointment.ID+"/cancel", bytes.NewBufferString(`{}`))
	repeatGuestCancellationReq.Header.Set("Content-Type", "application/json")
	repeatGuestCancellationResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(repeatGuestCancellationResp, repeatGuestCancellationReq)
	if repeatGuestCancellationResp.Code != http.StatusConflict {
		t.Fatalf("repeat guest cancellation was accepted: got=%d body=%s", repeatGuestCancellationResp.Code, repeatGuestCancellationResp.Body.String())
	}
	cancelledStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	cancelledStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(cancelledStatusResp, cancelledStatusReq)
	if cancelledStatusResp.Code != http.StatusOK {
		t.Fatalf("get cancelled guest appointment status: got=%d body=%s", cancelledStatusResp.Code, cancelledStatusResp.Body.String())
	}
	var cancelledTask struct {
		Project      domain.Project       `json:"project"`
		Appointments []domain.Appointment `json:"appointments"`
	}
	if err := json.Unmarshal(cancelledStatusResp.Body.Bytes(), &cancelledTask); err != nil {
		t.Fatalf("unmarshal cancelled guest task: %v", err)
	}
	if cancelledTask.Project.Status != domain.ProjectStatusApproved || len(cancelledTask.Appointments) != 1 || cancelledTask.Appointments[0].Status != domain.AppointmentStatusCancelled {
		t.Fatalf("cancelled guest task mismatch: %+v", cancelledTask)
	}
	replacementGuestAppointmentReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/appointments", bytes.NewBufferString(`{
		"title":"Rescheduled tile repair","notes":"Grout is now in stock.",
		"starts_at":"2030-08-06T16:00:00Z","ends_at":"2030-08-06T18:00:00Z"
	}`))
	replacementGuestAppointmentReq.Header.Set("Content-Type", "application/json")
	replacementGuestAppointmentResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(replacementGuestAppointmentResp, replacementGuestAppointmentReq)
	if replacementGuestAppointmentResp.Code != http.StatusCreated {
		t.Fatalf("replacement guest appointment proposal: got=%d body=%s", replacementGuestAppointmentResp.Code, replacementGuestAppointmentResp.Body.String())
	}
	var replacementGuestAppointment domain.Appointment
	if err := json.Unmarshal(replacementGuestAppointmentResp.Body.Bytes(), &replacementGuestAppointment); err != nil {
		t.Fatalf("unmarshal replacement guest appointment: %v", err)
	}
	confirmReplacementReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+decision.Project.ID+"/appointments/"+replacementGuestAppointment.ID+"/approve", bytes.NewBufferString(`{}`))
	confirmReplacementReq.Header.Set("Content-Type", "application/json")
	confirmReplacementResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(confirmReplacementResp, confirmReplacementReq)
	if confirmReplacementResp.Code != http.StatusOK {
		t.Fatalf("confirm replacement guest appointment: got=%d body=%s", confirmReplacementResp.Code, confirmReplacementResp.Body.String())
	}
	startGuestWorkReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/project/start", nil)
	startGuestWorkResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(startGuestWorkResp, startGuestWorkReq)
	if startGuestWorkResp.Code != http.StatusOK || !strings.Contains(startGuestWorkResp.Body.String(), `"status":"in_progress"`) || !strings.Contains(startGuestWorkResp.Body.String(), `"started_at"`) {
		t.Fatalf("start guest work: got=%d body=%s", startGuestWorkResp.Code, startGuestWorkResp.Body.String())
	}
	guestBlockReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/project/work-updates", bytes.NewBufferString(`{"kind":"blocked","summary":"Waiting for the matching grout delivery."}`))
	guestBlockReq.Header.Set("Content-Type", "application/json")
	guestBlockResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestBlockResp, guestBlockReq)
	if guestBlockResp.Code != http.StatusCreated || !strings.Contains(guestBlockResp.Body.String(), `"kind":"blocked"`) {
		t.Fatalf("guest block update: got=%d body=%s", guestBlockResp.Code, guestBlockResp.Body.String())
	}
	guestBlockedStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	guestBlockedStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestBlockedStatusResp, guestBlockedStatusReq)
	if guestBlockedStatusResp.Code != http.StatusOK || !strings.Contains(guestBlockedStatusResp.Body.String(), `"status":"blocked"`) || !strings.Contains(guestBlockedStatusResp.Body.String(), "matching grout delivery") {
		t.Fatalf("guest blocked status missing: got=%d body=%s", guestBlockedStatusResp.Code, guestBlockedStatusResp.Body.String())
	}
	guestResumeReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/project/work-updates", bytes.NewBufferString(`{"kind":"resumed","summary":"Matching grout arrived and work resumed."}`))
	guestResumeReq.Header.Set("Content-Type", "application/json")
	guestResumeResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestResumeResp, guestResumeReq)
	if guestResumeResp.Code != http.StatusCreated || !strings.Contains(guestResumeResp.Body.String(), `"kind":"resumed"`) {
		t.Fatalf("guest resume update: got=%d body=%s", guestResumeResp.Code, guestResumeResp.Body.String())
	}
	guestChangeOrderReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/project/change-orders", bytes.NewBufferString(`{
		"summary":"Replace damaged backer board",
		"reason":"Water damage was hidden behind the cracked tile.",
		"line_items":[{"label":"Backer board and labor","amount_cents":18500}]
	}`))
	guestChangeOrderReq.Header.Set("Content-Type", "application/json")
	guestChangeOrderResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestChangeOrderResp, guestChangeOrderReq)
	if guestChangeOrderResp.Code != http.StatusCreated {
		t.Fatalf("guest change order: got=%d body=%s", guestChangeOrderResp.Code, guestChangeOrderResp.Body.String())
	}
	var guestChangeOrder domain.ChangeOrder
	if err := json.Unmarshal(guestChangeOrderResp.Body.Bytes(), &guestChangeOrder); err != nil {
		t.Fatalf("unmarshal guest change order: %v", err)
	}
	guestChangeStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	guestChangeStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestChangeStatusResp, guestChangeStatusReq)
	if guestChangeStatusResp.Code != http.StatusOK || !strings.Contains(guestChangeStatusResp.Body.String(), "Replace damaged backer board") {
		t.Fatalf("guest change order status unsafe or missing: got=%d body=%s", guestChangeStatusResp.Code, guestChangeStatusResp.Body.String())
	}
	guestPendingChangeCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/completion-claims", bytes.NewBufferString(`{"summary":"Must wait for change approval."}`))
	guestPendingChangeCompletionReq.Header.Set("Content-Type", "application/json")
	guestPendingChangeCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestPendingChangeCompletionResp, guestPendingChangeCompletionReq)
	if guestPendingChangeCompletionResp.Code != http.StatusConflict {
		t.Fatalf("guest completion bypassed pending change order: got=%d body=%s", guestPendingChangeCompletionResp.Code, guestPendingChangeCompletionResp.Body.String())
	}
	approveGuestChangeReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+decision.Project.ID+"/change-orders/"+guestChangeOrder.ID+"/approve", bytes.NewBufferString(`{"note":"Approved after reviewing the photo."}`))
	approveGuestChangeReq.Header.Set("Content-Type", "application/json")
	approveGuestChangeResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(approveGuestChangeResp, approveGuestChangeReq)
	if approveGuestChangeResp.Code != http.StatusOK {
		t.Fatalf("approve guest change order: got=%d body=%s", approveGuestChangeResp.Code, approveGuestChangeResp.Body.String())
	}
	guestCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/completion-claims", bytes.NewBufferString(`{
		"summary":"Replaced the cracked tile, matched the grout, tested the repair, and cleaned the work area."
	}`))
	guestCompletionReq.Header.Set("Content-Type", "application/json")
	guestCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestCompletionResp, guestCompletionReq)
	if guestCompletionResp.Code != http.StatusCreated {
		t.Fatalf("guest completion submission: got=%d body=%s", guestCompletionResp.Code, guestCompletionResp.Body.String())
	}
	var guestCompletion domain.ProjectCompletionClaim
	if err := json.Unmarshal(guestCompletionResp.Body.Bytes(), &guestCompletion); err != nil {
		t.Fatalf("unmarshal guest completion submission: %v", err)
	}
	if guestCompletion.ProjectID != decision.Project.ID || guestCompletion.Status != domain.CompletionClaimStatusSubmitted {
		t.Fatalf("guest completion mismatch: %+v", guestCompletion)
	}
	guestEvidenceBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'f', 'i', 'n', 'i', 's', 'h', 'e', 'd'}
	var guestEvidenceBody bytes.Buffer
	guestEvidenceWriter := multipart.NewWriter(&guestEvidenceBody)
	guestEvidencePart, err := guestEvidenceWriter.CreateFormFile("file", "finished-tile.png")
	if err != nil {
		t.Fatalf("create guest completion evidence: %v", err)
	}
	if _, err := guestEvidencePart.Write(guestEvidenceBytes); err != nil {
		t.Fatalf("write guest completion evidence: %v", err)
	}
	if err := guestEvidenceWriter.Close(); err != nil {
		t.Fatalf("close guest completion evidence: %v", err)
	}
	guestEvidencePath := "/api/v1/invites/" + token + "/completion-claims/" + guestCompletion.ID + "/attachments"
	guestEvidenceReq := httptest.NewRequest(http.MethodPost, guestEvidencePath, &guestEvidenceBody)
	guestEvidenceReq.Header.Set("Content-Type", guestEvidenceWriter.FormDataContentType())
	guestEvidenceResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestEvidenceResp, guestEvidenceReq)
	if guestEvidenceResp.Code != http.StatusCreated {
		t.Fatalf("upload guest completion evidence: got=%d body=%s", guestEvidenceResp.Code, guestEvidenceResp.Body.String())
	}
	var guestEvidence struct {
		ID          string `json:"id"`
		ContentPath string `json:"content_path"`
	}
	if err := json.Unmarshal(guestEvidenceResp.Body.Bytes(), &guestEvidence); err != nil {
		t.Fatalf("unmarshal guest completion evidence: %v", err)
	}
	if guestEvidence.ID == "" || guestEvidence.ContentPath == "" || strings.Contains(guestEvidenceResp.Body.String(), "storage_key") || strings.Contains(guestEvidenceResp.Body.String(), "uploaded_by_user_id") {
		t.Fatalf("guest completion evidence payload mismatch: %s", guestEvidenceResp.Body.String())
	}
	guestEvidenceDownloadReq := httptest.NewRequest(http.MethodGet, guestEvidence.ContentPath, nil)
	guestEvidenceDownloadResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestEvidenceDownloadResp, guestEvidenceDownloadReq)
	if guestEvidenceDownloadResp.Code != http.StatusOK || !bytes.Equal(guestEvidenceDownloadResp.Body.Bytes(), guestEvidenceBytes) {
		t.Fatalf("download guest completion evidence: got=%d body=%x", guestEvidenceDownloadResp.Code, guestEvidenceDownloadResp.Body.Bytes())
	}
	duplicateGuestCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/invites/"+token+"/completion-claims", bytes.NewBufferString(`{"summary":"Duplicate handoff"}`))
	duplicateGuestCompletionReq.Header.Set("Content-Type", "application/json")
	duplicateGuestCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(duplicateGuestCompletionResp, duplicateGuestCompletionReq)
	if duplicateGuestCompletionResp.Code != http.StatusConflict {
		t.Fatalf("duplicate guest completion accepted: got=%d body=%s", duplicateGuestCompletionResp.Code, duplicateGuestCompletionResp.Body.String())
	}
	guestCompletionStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	guestCompletionStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(guestCompletionStatusResp, guestCompletionStatusReq)
	if guestCompletionStatusResp.Code != http.StatusOK || !strings.Contains(guestCompletionStatusResp.Body.String(), guestCompletion.ID) || !strings.Contains(guestCompletionStatusResp.Body.String(), `"status":"completion_review"`) || !strings.Contains(guestCompletionStatusResp.Body.String(), `"evidence_count":1`) || !strings.Contains(guestCompletionStatusResp.Body.String(), guestEvidence.ContentPath) {
		t.Fatalf("guest completion status missing: got=%d body=%s", guestCompletionStatusResp.Code, guestCompletionStatusResp.Body.String())
	}
	if strings.Contains(guestCompletionStatusResp.Body.String(), "storage_key") || strings.Contains(guestCompletionStatusResp.Body.String(), "uploaded_by_user_id") {
		t.Fatalf("guest completion status leaked private attachment fields: %s", guestCompletionStatusResp.Body.String())
	}
	rejectGuestCompletionReq := httptest.NewRequest(http.MethodPost, "/api/v1/homeowners/"+homeownerID+"/projects/"+decision.Project.ID+"/completion-claims/"+guestCompletion.ID+"/reject", bytes.NewBufferString(`{"note":"Please reseal the grout edge."}`))
	rejectGuestCompletionReq.Header.Set("Content-Type", "application/json")
	rejectGuestCompletionResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(rejectGuestCompletionResp, rejectGuestCompletionReq)
	if rejectGuestCompletionResp.Code != http.StatusOK {
		t.Fatalf("reject guest completion: got=%d body=%s", rejectGuestCompletionResp.Code, rejectGuestCompletionResp.Body.String())
	}
	var lateGuestEvidenceBody bytes.Buffer
	lateGuestEvidenceWriter := multipart.NewWriter(&lateGuestEvidenceBody)
	lateGuestEvidencePart, err := lateGuestEvidenceWriter.CreateFormFile("file", "late-evidence.png")
	if err != nil {
		t.Fatalf("create late guest evidence: %v", err)
	}
	if _, err := lateGuestEvidencePart.Write(guestEvidenceBytes); err != nil {
		t.Fatalf("write late guest evidence: %v", err)
	}
	if err := lateGuestEvidenceWriter.Close(); err != nil {
		t.Fatalf("close late guest evidence: %v", err)
	}
	lateGuestEvidenceReq := httptest.NewRequest(http.MethodPost, guestEvidencePath, &lateGuestEvidenceBody)
	lateGuestEvidenceReq.Header.Set("Content-Type", lateGuestEvidenceWriter.FormDataContentType())
	lateGuestEvidenceResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(lateGuestEvidenceResp, lateGuestEvidenceReq)
	if lateGuestEvidenceResp.Code != http.StatusConflict {
		t.Fatalf("late guest completion evidence was accepted: got=%d body=%s", lateGuestEvidenceResp.Code, lateGuestEvidenceResp.Body.String())
	}
	rejectedGuestStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	rejectedGuestStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(rejectedGuestStatusResp, rejectedGuestStatusReq)
	if rejectedGuestStatusResp.Code != http.StatusOK || !strings.Contains(rejectedGuestStatusResp.Body.String(), "Please reseal the grout edge.") || !strings.Contains(rejectedGuestStatusResp.Body.String(), `"status":"in_progress"`) {
		t.Fatalf("guest completion rejection status missing: got=%d body=%s", rejectedGuestStatusResp.Code, rejectedGuestStatusResp.Body.String())
	}
	competingStatusReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+competingToken, nil)
	competingStatusResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(competingStatusResp, competingStatusReq)
	if competingStatusResp.Code != http.StatusGone {
		t.Fatalf("competing invite remained open after award: got=%d body=%s", competingStatusResp.Code, competingStatusResp.Body.String())
	}

	projectReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/projects/"+decision.Project.ID, nil)
	projectResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(projectResp, projectReq)
	if projectResp.Code != http.StatusOK {
		t.Fatalf("get guest-created project: got=%d body=%s", projectResp.Code, projectResp.Body.String())
	}
	var projectDetail domain.ProjectDetail
	if err := json.Unmarshal(projectResp.Body.Bytes(), &projectDetail); err != nil {
		t.Fatalf("unmarshal guest-created project: %v", err)
	}
	if len(projectDetail.Estimates) != 1 || projectDetail.Estimates[0].Status != domain.EstimateStatusApproved || projectDetail.Estimates[0].TotalAmountCents != 30500 {
		t.Fatalf("guest-created project estimate mismatch: %+v", projectDetail.Estimates)
	}
	if len(projectDetail.Messages) != 2 || projectDetail.Messages[1].AuthorLabel != "Lee Tile Works" {
		t.Fatalf("guest-created project messages mismatch: %+v", projectDetail.Messages)
	}
	if len(projectDetail.ChangeOrders) != 1 || projectDetail.ChangeOrders[0].Status != domain.ChangeOrderStatusApproved {
		t.Fatalf("guest-created project change order mismatch: %+v", projectDetail.ChangeOrders)
	}

	claimReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/guest-contractor/invites/"+token+"/claim", nil)
	claimResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(claimResp, claimReq)
	if claimResp.Code != http.StatusOK {
		t.Fatalf("claim guest project: got=%d body=%s", claimResp.Code, claimResp.Body.String())
	}
	contractorDashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/contractors/guest-contractor/dashboard", nil)
	contractorDashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(contractorDashboardResp, contractorDashboardReq)
	if contractorDashboardResp.Code != http.StatusOK {
		t.Fatalf("claimed contractor dashboard: got=%d body=%s", contractorDashboardResp.Code, contractorDashboardResp.Body.String())
	}
	var contractorDashboard domain.ContractorDashboard
	if err := json.Unmarshal(contractorDashboardResp.Body.Bytes(), &contractorDashboard); err != nil {
		t.Fatalf("unmarshal claimed contractor dashboard: %v", err)
	}
	if len(contractorDashboard.Organizations) != 1 || len(contractorDashboard.ActiveProjects) != 1 || contractorDashboard.ActiveProjects[0].Project.ID != decision.Project.ID {
		t.Fatalf("claimed contractor workspace mismatch: %+v", contractorDashboard)
	}
	secondClaimReq := httptest.NewRequest(http.MethodPost, "/api/v1/contractors/other-guest-contractor/invites/"+token+"/claim", nil)
	secondClaimResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(secondClaimResp, secondClaimReq)
	if secondClaimResp.Code != http.StatusConflict {
		t.Fatalf("second contractor claimed guest project: got=%d body=%s", secondClaimResp.Code, secondClaimResp.Body.String())
	}

	dashboardReq := httptest.NewRequest(http.MethodGet, "/api/v1/homeowners/"+homeownerID+"/dashboard", nil)
	dashboardResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(dashboardResp, dashboardReq)
	var dashboard domain.HomeownerDashboard
	if err := json.Unmarshal(dashboardResp.Body.Bytes(), &dashboard); err != nil {
		t.Fatalf("unmarshal invite dashboard: %v", err)
	}
	if len(dashboard.WorkRequests) != 1 || dashboard.WorkRequests[0].GuestEstimateCount != 1 || dashboard.WorkRequests[0].Status != domain.WorkRequestStatusConverted || len(dashboard.ActiveProjects) != 1 {
		t.Fatalf("invite dashboard state mismatch: %+v", dashboard.WorkRequests)
	}

	revokeReq := httptest.NewRequest(http.MethodPost, invitePath+"/"+invitePayload.Invite.ID+"/revoke", nil)
	revokeResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(revokeResp, revokeReq)
	if revokeResp.Code != http.StatusOK {
		t.Fatalf("revoke invite: got=%d body=%s", revokeResp.Code, revokeResp.Body.String())
	}
	revokedReq := httptest.NewRequest(http.MethodGet, "/api/v1/invites/"+token, nil)
	revokedResp := httptest.NewRecorder()
	server.Handler.ServeHTTP(revokedResp, revokedReq)
	if revokedResp.Code != http.StatusGone {
		t.Fatalf("revoked invite status: got=%d body=%s", revokedResp.Code, revokedResp.Body.String())
	}
	if got := requestLogPath("/api/v1/invites/" + token + "/estimates"); got != "/api/v1/invites/[redacted]" {
		t.Fatalf("invite log path was not redacted: %q", got)
	}
	if got := requestLogPath("/api/v1/contractors/guest-contractor/invites/" + token + "/claim"); got != "/api/v1/invites/[redacted]" {
		t.Fatalf("claim log path was not redacted: %q", got)
	}
}
