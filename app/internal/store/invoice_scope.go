package store

import (
	"strings"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

func normalizeManualPaymentDetails(rawMethod, rawReference, rawNote string) (string, string, string, bool) {
	method := strings.ToLower(strings.TrimSpace(rawMethod))
	reference := strings.TrimSpace(rawReference)
	note := strings.TrimSpace(rawNote)
	switch method {
	case "cash", "check", "bank_transfer", "card", "other":
	default:
		return "", "", "", false
	}
	if len([]rune(reference)) > 200 || len([]rune(note)) > 2000 {
		return "", "", "", false
	}
	return method, reference, note, true
}

func normalizeInvoiceAllocations(raw []InvoiceAllocationInput, invoiceAmount int64) ([]InvoiceAllocationInput, bool) {
	if len(raw) == 0 || len(raw) > 100 || invoiceAmount <= 0 {
		return nil, false
	}
	out := make([]InvoiceAllocationInput, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	var total int64
	for _, allocation := range raw {
		allocation.SourceID = strings.TrimSpace(allocation.SourceID)
		if allocation.SourceID == "" || allocation.AmountCents <= 0 ||
			(allocation.SourceType != domain.InvoiceScopeEstimate && allocation.SourceType != domain.InvoiceScopeChangeOrder) {
			return nil, false
		}
		key := string(allocation.SourceType) + "\x00" + allocation.SourceID
		if _, duplicate := seen[key]; duplicate {
			return nil, false
		}
		seen[key] = struct{}{}
		if total > invoiceAmount-allocation.AmountCents {
			return nil, false
		}
		total += allocation.AmountCents
		out = append(out, allocation)
	}
	return out, total == invoiceAmount
}
