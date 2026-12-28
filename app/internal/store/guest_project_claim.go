package store

import (
	"strings"
	"time"
)

const maxClaimConfirmationsPerHour = 3

// RequestGuestProjectClaimInput asks to email a one-time confirmation to the address on the estimate.
type RequestGuestProjectClaimInput struct {
	ContractorUserID      string
	TokenHash             string
	ConfirmationTokenHash string
	EmailSubject          string
	EmailTextBody         string
	EmailHTMLBody         string
	ExpiresAt             time.Time
	Now                   time.Time
}

func (input RequestGuestProjectClaimInput) valid() bool {
	return strings.TrimSpace(input.ContractorUserID) != "" && strings.TrimSpace(input.TokenHash) != "" &&
		len(input.ConfirmationTokenHash) == 64 && input.EmailSubject != "" && input.EmailTextBody != "" && input.EmailHTMLBody != "" &&
		!input.Now.IsZero() && input.ExpiresAt.After(input.Now)
}

// ConfirmGuestProjectClaimInput completes a claim. The same account must request and confirm.
type ConfirmGuestProjectClaimInput struct {
	ContractorUserID      string
	ConfirmationTokenHash string
	Now                   time.Time
}

func (input ConfirmGuestProjectClaimInput) valid() bool {
	return strings.TrimSpace(input.ContractorUserID) != "" && len(input.ConfirmationTokenHash) == 64 && !input.Now.IsZero()
}
