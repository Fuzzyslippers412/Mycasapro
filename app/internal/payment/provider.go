package payment

import (
	"context"
	"time"
)

const EventPaymentIntentSucceeded = "payment_intent.succeeded"

type ConnectedAccount struct {
	ID               string
	ChargesEnabled   bool
	PayoutsEnabled   bool
	DetailsSubmitted bool
}

type CreateConnectedAccountInput struct {
	OrganizationID   string
	OrganizationName string
	Country          string
	IdempotencyKey   string
}

type CreateOnboardingLinkInput struct {
	AccountID  string
	RefreshURL string
	ReturnURL  string
}

type OnboardingLink struct {
	URL       string
	ExpiresAt time.Time
}

type CreateCheckoutSessionInput struct {
	AttemptID            string
	InvoiceID            string
	ProjectID            string
	HomeownerUserID      string
	DestinationAccountID string
	Description          string
	AmountCents          int64
	Currency             string
	SuccessURL           string
	CancelURL            string
	IdempotencyKey       string
}

type CheckoutSession struct {
	ID        string
	URL       string
	ExpiresAt time.Time
}

type WebhookEvent struct {
	ID                string
	Type              string
	ProviderPaymentID string
	AmountCents       int64
	Currency          string
	Metadata          map[string]string
	OccurredAt        time.Time
}

// Provider isolates external payment APIs from MyCasaPro's local truth model.
// Provider responses are never payment receipts; webhooks establish settlement.
type Provider interface {
	CreateConnectedAccount(context.Context, CreateConnectedAccountInput) (ConnectedAccount, error)
	GetConnectedAccount(context.Context, string) (ConnectedAccount, error)
	CreateOnboardingLink(context.Context, CreateOnboardingLinkInput) (OnboardingLink, error)
	CreateCheckoutSession(context.Context, CreateCheckoutSessionInput) (CheckoutSession, error)
	ParseWebhook([]byte, string) (WebhookEvent, error)
}
