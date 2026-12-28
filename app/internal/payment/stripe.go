package payment

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"
)

type StripeProvider struct {
	client        *stripe.Client
	webhookSecret string
}

func NewStripeProvider(secretKey string, webhookSecret string) *StripeProvider {
	return &StripeProvider{client: stripe.NewClient(strings.TrimSpace(secretKey)), webhookSecret: strings.TrimSpace(webhookSecret)}
}

func (p *StripeProvider) ParseWebhook(payload []byte, signature string) (WebhookEvent, error) {
	if len(payload) == 0 || strings.TrimSpace(signature) == "" || p.webhookSecret == "" {
		return WebhookEvent{}, errors.New("signed webhook payload is required")
	}
	event, err := webhook.ConstructEvent(payload, strings.TrimSpace(signature), p.webhookSecret)
	if err != nil {
		return WebhookEvent{}, err
	}
	result := WebhookEvent{ID: event.ID, Type: string(event.Type), OccurredAt: time.Unix(event.Created, 0).UTC()}
	if event.Type != stripe.EventTypePaymentIntentSucceeded {
		return result, nil
	}
	var intent stripe.PaymentIntent
	if err := json.Unmarshal(event.Data.Raw, &intent); err != nil {
		return WebhookEvent{}, err
	}
	result.ProviderPaymentID = intent.ID
	result.AmountCents = intent.AmountReceived
	result.Currency = string(intent.Currency)
	result.Metadata = intent.Metadata
	return result, nil
}

func (p *StripeProvider) CreateConnectedAccount(ctx context.Context, input CreateConnectedAccountInput) (ConnectedAccount, error) {
	if strings.TrimSpace(input.OrganizationID) == "" || strings.TrimSpace(input.OrganizationName) == "" || strings.TrimSpace(input.IdempotencyKey) == "" {
		return ConnectedAccount{}, errors.New("organization and idempotency key are required")
	}
	country := strings.ToUpper(strings.TrimSpace(input.Country))
	if country == "" {
		country = "US"
	}
	params := &stripe.AccountCreateParams{
		Type:    stripe.String(string(stripe.AccountTypeExpress)),
		Country: stripe.String(country),
		BusinessProfile: &stripe.AccountCreateBusinessProfileParams{
			Name: stripe.String(strings.TrimSpace(input.OrganizationName)),
		},
		Capabilities: &stripe.AccountCreateCapabilitiesParams{
			Transfers: &stripe.AccountCreateCapabilitiesTransfersParams{Requested: stripe.Bool(true)},
		},
	}
	params.AddMetadata("mycasapro_organization_id", strings.TrimSpace(input.OrganizationID))
	params.SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey))
	account, err := p.client.V1Accounts.Create(ctx, params)
	if err != nil {
		return ConnectedAccount{}, err
	}
	return connectedAccountFromStripe(account), nil
}

func (p *StripeProvider) GetConnectedAccount(ctx context.Context, accountID string) (ConnectedAccount, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return ConnectedAccount{}, errors.New("account id is required")
	}
	account, err := p.client.V1Accounts.GetByID(ctx, accountID, nil)
	if err != nil {
		return ConnectedAccount{}, err
	}
	return connectedAccountFromStripe(account), nil
}

func (p *StripeProvider) CreateOnboardingLink(ctx context.Context, input CreateOnboardingLinkInput) (OnboardingLink, error) {
	if strings.TrimSpace(input.AccountID) == "" || strings.TrimSpace(input.RefreshURL) == "" || strings.TrimSpace(input.ReturnURL) == "" {
		return OnboardingLink{}, errors.New("account, refresh URL, and return URL are required")
	}
	link, err := p.client.V1AccountLinks.Create(ctx, &stripe.AccountLinkCreateParams{
		Account:    stripe.String(strings.TrimSpace(input.AccountID)),
		RefreshURL: stripe.String(strings.TrimSpace(input.RefreshURL)),
		ReturnURL:  stripe.String(strings.TrimSpace(input.ReturnURL)),
		Type:       stripe.String(string(stripe.AccountLinkTypeAccountOnboarding)),
	})
	if err != nil {
		return OnboardingLink{}, err
	}
	return OnboardingLink{URL: link.URL, ExpiresAt: time.Unix(link.ExpiresAt, 0).UTC()}, nil
}

func (p *StripeProvider) CreateCheckoutSession(ctx context.Context, input CreateCheckoutSessionInput) (CheckoutSession, error) {
	if strings.TrimSpace(input.AttemptID) == "" || strings.TrimSpace(input.InvoiceID) == "" ||
		strings.TrimSpace(input.ProjectID) == "" || strings.TrimSpace(input.HomeownerUserID) == "" ||
		strings.TrimSpace(input.DestinationAccountID) == "" || input.AmountCents <= 0 ||
		strings.TrimSpace(input.Currency) == "" || strings.TrimSpace(input.SuccessURL) == "" ||
		strings.TrimSpace(input.CancelURL) == "" || strings.TrimSpace(input.IdempotencyKey) == "" {
		return CheckoutSession{}, errors.New("complete checkout details are required")
	}
	metadata := map[string]string{
		"mycasapro_attempt_id":   input.AttemptID,
		"mycasapro_invoice_id":   input.InvoiceID,
		"mycasapro_project_id":   input.ProjectID,
		"mycasapro_homeowner_id": input.HomeownerUserID,
	}
	params := &stripe.CheckoutSessionCreateParams{
		Mode:              stripe.String(string(stripe.CheckoutSessionModePayment)),
		ClientReferenceID: stripe.String(input.AttemptID),
		SuccessURL:        stripe.String(strings.TrimSpace(input.SuccessURL)),
		CancelURL:         stripe.String(strings.TrimSpace(input.CancelURL)),
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{{
			Quantity: stripe.Int64(1),
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency:   stripe.String(strings.ToLower(strings.TrimSpace(input.Currency))),
				UnitAmount: stripe.Int64(input.AmountCents),
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{
					Name: stripe.String(strings.TrimSpace(input.Description)),
				},
			},
		}},
		PaymentIntentData: &stripe.CheckoutSessionCreatePaymentIntentDataParams{
			Metadata: metadata,
			TransferData: &stripe.CheckoutSessionCreatePaymentIntentDataTransferDataParams{
				Destination: stripe.String(strings.TrimSpace(input.DestinationAccountID)),
			},
		},
		Metadata: metadata,
	}
	params.SetIdempotencyKey(strings.TrimSpace(input.IdempotencyKey))
	session, err := p.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return CheckoutSession{}, err
	}
	return CheckoutSession{ID: session.ID, URL: session.URL, ExpiresAt: time.Unix(session.ExpiresAt, 0).UTC()}, nil
}

func connectedAccountFromStripe(account *stripe.Account) ConnectedAccount {
	if account == nil {
		return ConnectedAccount{}
	}
	return ConnectedAccount{
		ID:               account.ID,
		ChargesEnabled:   account.ChargesEnabled,
		PayoutsEnabled:   account.PayoutsEnabled,
		DetailsSubmitted: account.DetailsSubmitted,
	}
}
