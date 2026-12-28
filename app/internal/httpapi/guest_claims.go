package httpapi

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/notification"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

const claimConfirmationLifetime = 24 * time.Hour

type confirmGuestClaimRequest struct {
	Token string `json:"token"`
}

// handleRequestGuestProjectClaim emails a one-time link to the address on the estimate.
// Holding the private invitation is not enough, because it may have been forwarded.
func (s *Server) handleRequestGuestProjectClaim(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	if !s.cfg.EmailDeliveryEnabled() {
		writeError(w, http.StatusServiceUnavailable, "email_unavailable", "this installation cannot send the confirmation email; keep using your private project link")
		return
	}
	confirmation, confirmationHash, err := newInviteToken()
	if err != nil {
		writeInternalError(w, r, "project_claim_failed", err)
		return
	}
	now := time.Now().UTC()
	expiresAt := now.Add(claimConfirmationLifetime)
	// The token follows # so it never reaches server or proxy logs.
	confirmURL := strings.TrimRight(s.cfg.WebURL, "/") + "/contractor/claim#" + confirmation
	message := notification.GuestClaimConfirmation(s.cfg.AppName, confirmURL, expiresAt)
	email, err := s.store.RequestGuestProjectClaim(r.Context(), store.RequestGuestProjectClaimInput{
		ContractorUserID: contractorID, TokenHash: tokenHash, ConfirmationTokenHash: confirmationHash,
		EmailSubject: message.Subject, EmailTextBody: message.TextBody, EmailHTMLBody: message.HTMLBody,
		ExpiresAt: expiresAt, Now: now,
	})
	if err != nil {
		writeGuestClaimError(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"sent_to": maskEmail(email), "expires_at": expiresAt})
}

func (s *Server) handleConfirmGuestProjectClaim(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	var req confirmGuestClaimRequest
	if err := decodeJSON(r, &req); err != nil {
		writeGuestClaimError(w, r, store.ErrClaimConfirmationInvalid)
		return
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(req.Token))
	if err != nil || len(raw) != 32 {
		writeGuestClaimError(w, r, store.ErrClaimConfirmationInvalid)
		return
	}
	digest := sha256.Sum256(raw)
	claim, err := s.store.ConfirmGuestProjectClaim(r.Context(), store.ConfirmGuestProjectClaimInput{
		ContractorUserID: contractorID, ConfirmationTokenHash: hex.EncodeToString(digest[:]), Now: time.Now().UTC(),
	})
	if err != nil {
		writeGuestClaimError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, claim)
}

func writeGuestClaimError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrClaimConfirmationInvalid):
		writeError(w, http.StatusGone, "claim_confirmation_invalid", "this confirmation link has expired or belongs to another account; sign in with the account that asked for it, or request a new one")
	case errors.Is(err, store.ErrInviteRateLimited):
		w.Header().Set("Retry-After", "3600")
		writeError(w, http.StatusTooManyRequests, "claim_rate_limited", "several confirmation emails were already sent; check the inbox or try again in an hour")
	case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
		writeInviteStoreError(w, err)
	case errors.Is(err, store.ErrEstimateUnavailable), errors.Is(err, store.ErrProjectNotFound):
		writeError(w, http.StatusConflict, "project_not_ready", "the homeowner must approve this estimate before the project can be added")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusConflict, "project_already_claimed", "this contractor workspace has already been claimed")
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_claim", "this project invitation cannot be claimed")
	default:
		writeInternalError(w, r, "project_claim_failed", err)
	}
}

func maskEmail(email string) string {
	name, domainName, ok := strings.Cut(email, "@")
	if !ok || name == "" {
		return "the email on the estimate"
	}
	return string([]rune(name)[:1]) + "***@" + domainName
}
