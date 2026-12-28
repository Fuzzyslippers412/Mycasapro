package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	paymentprovider "github.com/Fuzzyslippers412/Mycasapro/app/internal/payment"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

const maxPaymentWebhookBody = 1 << 20

func (s *Server) handleStripeWebhook(w http.ResponseWriter, r *http.Request) {
	if s.payments == nil || !s.cfg.StripeEnabled() {
		writeError(w, http.StatusServiceUnavailable, "payments_not_configured", "online payments are not configured for this installation")
		return
	}
	signature := strings.TrimSpace(r.Header.Get("Stripe-Signature"))
	if signature == "" {
		writeError(w, http.StatusBadRequest, "invalid_webhook_signature", "a valid provider signature is required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPaymentWebhookBody)
	payload, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "webhook_too_large", "the webhook payload is too large")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_webhook", "the webhook payload could not be read")
		return
	}
	event, err := s.payments.ParseWebhook(payload, signature)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_webhook_signature", "the webhook signature or payload is invalid")
		return
	}
	if event.Type != paymentprovider.EventPaymentIntentSucceeded {
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "ignored": true})
		return
	}
	payloadDigest := sha256.Sum256(payload)
	result, err := s.store.ApplyProviderPayment(r.Context(), store.ApplyProviderPaymentInput{
		Provider:          "stripe",
		ProviderEventID:   event.ID,
		EventType:         event.Type,
		PayloadSHA256:     hex.EncodeToString(payloadDigest[:]),
		AttemptID:         strings.TrimSpace(event.Metadata["mycasapro_attempt_id"]),
		InvoiceID:         strings.TrimSpace(event.Metadata["mycasapro_invoice_id"]),
		ProjectID:         strings.TrimSpace(event.Metadata["mycasapro_project_id"]),
		HomeownerUserID:   strings.TrimSpace(event.Metadata["mycasapro_homeowner_id"]),
		ProviderPaymentID: strings.TrimSpace(event.ProviderPaymentID),
		AmountCents:       event.AmountCents,
		Currency:          strings.ToLower(strings.TrimSpace(event.Currency)),
		OccurredAt:        event.OccurredAt,
		Now:               time.Now().UTC(),
	})
	if err != nil {
		if errors.Is(err, store.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "invalid_webhook", "the webhook event conflicts with a previously received event")
			return
		}
		writeInternalError(w, r, "payment_webhook_failed", err)
		return
	}
	status := "processed"
	if result.Duplicate {
		status = "duplicate"
	} else if result.Rejected {
		status = "rejected"
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true, "status": status})
}
