package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/filestore"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/notification"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

const inviteLifetime = 7 * 24 * time.Hour

type createGuestEstimateRequest struct {
	ContractorName  string                         `json:"contractor_name"`
	BusinessName    string                         `json:"business_name"`
	Email           string                         `json:"email"`
	Summary         string                         `json:"summary"`
	Notes           string                         `json:"notes"`
	AvailableTiming string                         `json:"available_timing"`
	LineItems       []guestEstimateLineItemRequest `json:"line_items"`
}

type guestEstimateLineItemRequest struct {
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
}

type createWorkRequestInviteRequest struct {
	RecipientName  string `json:"recipient_name"`
	RecipientEmail string `json:"recipient_email"`
}

type decideGuestEstimateRequest struct {
	Note string `json:"note"`
}

type createGuestCompletionClaimRequest struct {
	Summary string `json:"summary"`
}

func (s *Server) handleCreateWorkRequestInvite(w http.ResponseWriter, r *http.Request) {
	homeownerID, workRequestID, ok := attachmentPathValues(w, r)
	if !ok {
		return
	}
	token, tokenHash, err := newInviteToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "invite_failed", "unable to create a secure share link")
		return
	}
	var req createWorkRequestInviteRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_invitation", "send a valid contractor name and email")
			return
		}
	}
	req.RecipientName = strings.TrimSpace(req.RecipientName)
	req.RecipientEmail = strings.ToLower(strings.TrimSpace(req.RecipientEmail))
	if len(req.RecipientName) > 120 {
		writeError(w, http.StatusBadRequest, "invalid_invitation", "contractor name is too long")
		return
	}
	shareURL := strings.TrimRight(s.cfg.WebURL, "/") + "/invite/" + token
	expiresAt := time.Now().UTC().Add(inviteLifetime)
	message := notification.Message{}
	if req.RecipientEmail != "" {
		address, parseErr := mail.ParseAddress(req.RecipientEmail)
		if parseErr != nil || !strings.EqualFold(address.Address, req.RecipientEmail) || len(req.RecipientEmail) > 320 {
			writeError(w, http.StatusBadRequest, "invalid_invitation", "enter a valid contractor email")
			return
		}
		if !s.cfg.EmailDeliveryEnabled() {
			writeError(w, http.StatusServiceUnavailable, "email_unavailable", "email delivery is not configured; create a private link instead")
			return
		}
		message = notification.WorkRequestInvitation(s.cfg.AppName, req.RecipientName, shareURL, expiresAt)
	}
	invite, err := s.store.CreateWorkRequestInvite(r.Context(), store.CreateWorkRequestInviteInput{
		HomeownerUserID: homeownerID,
		WorkRequestID:   workRequestID,
		TokenHash:       tokenHash,
		RecipientName:   req.RecipientName,
		RecipientEmail:  req.RecipientEmail,
		EmailSubject:    message.Subject,
		EmailTextBody:   message.TextBody,
		EmailHTMLBody:   message.HTMLBody,
		ExpiresAt:       expiresAt,
	})
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"invite":    invite,
		"share_url": shareURL,
	})
}

func (s *Server) handleListWorkRequestInvites(w http.ResponseWriter, r *http.Request) {
	homeownerID, workRequestID, ok := attachmentPathValues(w, r)
	if !ok {
		return
	}
	invites, err := s.store.ListWorkRequestInvites(r.Context(), homeownerID, workRequestID)
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": invites})
}

func (s *Server) handleRevokeWorkRequestInvite(w http.ResponseWriter, r *http.Request) {
	homeownerID, workRequestID, ok := attachmentPathValues(w, r)
	if !ok {
		return
	}
	inviteID, ok := requirePathValue(w, r, "inviteID")
	if !ok {
		return
	}
	invite, err := s.store.RevokeWorkRequestInvite(r.Context(), homeownerID, workRequestID, inviteID, time.Now().UTC())
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, invite)
}

func (s *Server) handleGetInviteTask(w http.ResponseWriter, r *http.Request) {
	token, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	task, err := s.store.GetInviteTask(r.Context(), tokenHash, time.Now().UTC())
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	awarded := task.Project != nil
	withheldFiles := 0
	attachments := make([]map[string]any, 0, len(task.WorkRequest.Attachments))
	for index, attachment := range task.WorkRequest.Attachments {
		fileName := attachment.FileName
		if !awarded {
			if !shareableBeforeAward(attachment.ContentType) {
				withheldFiles++
				continue
			}
			fileName = preAwardFileName(index, attachment.ContentType)
		}
		attachments = append(attachments, map[string]any{
			"id": attachment.ID, "file_name": fileName, "content_type": attachment.ContentType,
			"size_bytes":   attachment.SizeBytes,
			"content_path": "/api/v1/invites/" + token + "/attachments/" + attachment.ID,
		})
	}
	completionClaims := make([]map[string]any, 0, len(task.CompletionClaims))
	for _, claim := range task.CompletionClaims {
		evidence := make([]map[string]any, 0, len(claim.Attachments))
		for _, attachment := range claim.Attachments {
			evidence = append(evidence, guestCompletionAttachmentPayload(attachment, token, claim.ID))
		}
		completionClaims = append(completionClaims, map[string]any{
			"id": claim.ID, "summary": claim.Summary, "status": claim.Status,
			"decision_note": claim.DecisionNote, "created_at": claim.CreatedAt,
			"updated_at": claim.UpdatedAt, "decided_at": claim.DecidedAt,
			"evidence_count": len(claim.Attachments), "attachments": evidence,
		})
	}
	messages := make([]map[string]any, 0, len(task.Messages))
	for _, message := range task.Messages {
		messages = append(messages, publicInviteMessage(message))
	}
	workUpdates := make([]map[string]any, 0, len(task.WorkUpdates))
	for _, update := range task.WorkUpdates {
		workUpdates = append(workUpdates, map[string]any{
			"id": update.ID, "kind": update.Kind, "summary": update.Summary, "created_at": update.CreatedAt,
		})
	}
	changeOrders := make([]map[string]any, 0, len(task.ChangeOrders))
	for _, changeOrder := range task.ChangeOrders {
		items := make([]map[string]any, 0, len(changeOrder.LineItems))
		for _, item := range changeOrder.LineItems {
			items = append(items, map[string]any{
				"id": item.ID, "label": item.Label, "amount_cents": item.AmountCents, "position": item.Position,
			})
		}
		changeOrders = append(changeOrders, map[string]any{
			"id": changeOrder.ID, "summary": changeOrder.Summary, "reason": changeOrder.Reason,
			"total_delta_cents": changeOrder.TotalDeltaCents, "status": changeOrder.Status,
			"decision_note": changeOrder.DecisionNote, "line_items": items,
			"created_at": changeOrder.CreatedAt, "updated_at": changeOrder.UpdatedAt, "decided_at": changeOrder.DecidedAt,
		})
	}
	warranties := make([]map[string]any, 0, len(task.Warranties))
	for _, warranty := range task.Warranties {
		warranties = append(warranties, map[string]any{
			"id": warranty.ID, "title": warranty.Title, "terms": warranty.Terms,
			"starts_at": warranty.StartsAt, "expires_at": warranty.ExpiresAt, "created_at": warranty.CreatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"invite": map[string]any{
			"id": task.Invite.ID, "expires_at": task.Invite.ExpiresAt, "created_at": task.Invite.CreatedAt,
		},
		"property": task.Property,
		"work_request": map[string]any{
			"id": task.WorkRequest.ID, "title": task.WorkRequest.Title, "category": task.WorkRequest.Category,
			"area": task.WorkRequest.Area, "urgency": task.WorkRequest.Urgency,
			"description": task.WorkRequest.Description, "preferred_timing": task.WorkRequest.PreferredTiming,
			"attachments": attachments, "withheld_file_count": withheldFiles, "status": task.WorkRequest.Status, "created_at": task.WorkRequest.CreatedAt,
		},
		"response":          task.Response,
		"project":           task.Project,
		"appointments":      task.Appointments,
		"messages":          messages,
		"completion_claims": completionClaims,
		"work_updates":      workUpdates,
		"change_orders":     changeOrders,
		"warranties":        warranties,
	})
}

func (s *Server) handleDownloadInviteAttachment(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	attachmentID, ok := requirePathValue(w, r, "attachmentID")
	if !ok {
		return
	}
	now := time.Now().UTC()
	task, err := s.store.GetInviteTask(r.Context(), tokenHash, now)
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	attachment, err := s.store.GetWorkRequestAttachmentForInvite(r.Context(), tokenHash, attachmentID, now)
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	if task.Project != nil {
		s.serveAttachment(w, r, attachment)
		return
	}
	s.servePreAwardPhoto(w, r, task, attachment)
}

// servePreAwardPhoto cleans the file again as it is sent, which also covers
// photos stored before uploads were cleaned.
func (s *Server) servePreAwardPhoto(w http.ResponseWriter, r *http.Request, task domain.InviteTask, attachment domain.Attachment) {
	if !shareableBeforeAward(attachment.ContentType) {
		writeError(w, http.StatusForbidden, "attachment_withheld", "this file is shared after the homeowner awards the job")
		return
	}
	data, err := s.files.Read(r.Context(), attachment.StorageKey)
	if err != nil {
		if errors.Is(err, filestore.ErrNotFound) {
			writeError(w, http.StatusNotFound, "attachment_missing", "the file is no longer available")
		} else {
			writeError(w, http.StatusInternalServerError, "attachment_unavailable", "unable to read the file")
		}
		return
	}
	data, err = stripPhotoMetadata(attachment.ContentType, data)
	if err != nil {
		writeError(w, http.StatusForbidden, "attachment_withheld", "this file is shared after the homeowner awards the job")
		return
	}
	digest := sha256.Sum256(data)
	attachment.SHA256 = hex.EncodeToString(digest[:])
	attachment.FileName = preAwardFileName(0, attachment.ContentType)
	for index, candidate := range task.WorkRequest.Attachments {
		if candidate.ID == attachment.ID {
			attachment.FileName = preAwardFileName(index, attachment.ContentType)
			break
		}
	}
	writeAttachmentContent(w, attachment, data)
}

// preAwardFileName hides the original name, which often contains an address or a person.
func preAwardFileName(index int, contentType string) string {
	extension := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}[contentType]
	return fmt.Sprintf("photo-%d%s", index+1, extension)
}

func (s *Server) handleCreateGuestEstimate(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createGuestEstimateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_estimate", "send valid estimate details")
		return
	}
	lineItems := make([]store.GuestEstimateLineItemInput, 0, len(req.LineItems))
	for _, item := range req.LineItems {
		lineItems = append(lineItems, store.GuestEstimateLineItemInput{Label: item.Label, AmountCents: item.AmountCents})
	}
	estimate, err := s.store.CreateGuestEstimate(r.Context(), store.CreateGuestEstimateInput{
		TokenHash: tokenHash, ContractorName: req.ContractorName, BusinessName: req.BusinessName, Email: req.Email,
		Summary: req.Summary, Notes: req.Notes, AvailableTiming: req.AvailableTiming, LineItems: lineItems, Now: time.Now().UTC(),
	})
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, estimate)
}

func (s *Server) handleCreateGuestAppointment(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createAppointmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_appointment", "send a valid visit title, start time, and end time")
		return
	}
	appointment, err := s.store.CreateGuestAppointment(r.Context(), store.CreateGuestAppointmentInput{
		TokenHash: tokenHash, Title: req.Title, Notes: req.Notes, StartsAt: req.StartsAt, EndsAt: req.EndsAt, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_appointment", "visit title, start time, and end time are required")
		case errors.Is(err, store.ErrAppointmentUnavailable):
			writeError(w, http.StatusConflict, "appointment_unavailable", "the project is not ready for a new visit proposal")
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		default:
			writeInternalError(w, r, "appointment_create_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, appointment)
}

func (s *Server) handleCancelGuestAppointment(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	appointmentID, ok := requirePathValue(w, r, "appointmentID")
	if !ok {
		return
	}
	var req decideAppointmentRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	appointment, err := s.store.CancelGuestAppointment(r.Context(), store.CancelGuestAppointmentInput{
		TokenHash: tokenHash, AppointmentID: appointmentID, Note: req.Note, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_appointment_cancellation", "appointment cancellation is invalid")
		case errors.Is(err, store.ErrAppointmentNotFound):
			writeError(w, http.StatusNotFound, "appointment_not_found", "appointment not found")
		case errors.Is(err, store.ErrAppointmentUnavailable):
			writeError(w, http.StatusConflict, "appointment_unavailable", "this appointment can no longer be cancelled")
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		default:
			writeInternalError(w, r, "appointment_cancellation_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, appointment)
}

func (s *Server) handleCreateGuestProjectMessage(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createMessageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	message, err := s.store.CreateGuestProjectMessage(r.Context(), store.CreateGuestProjectMessageInput{
		TokenHash: tokenHash, Body: req.Body, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_message", "message body is required and must be 5,000 characters or less")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusConflict, "project_not_ready", "the homeowner must approve this estimate before project messages are available")
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		default:
			writeInternalError(w, r, "message_create_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, publicInviteMessage(message))
}

func publicInviteMessage(message domain.ProjectMessage) map[string]any {
	return map[string]any{
		"id": message.ID, "author_role": message.AuthorRole, "author_label": message.AuthorLabel,
		"body": message.Body, "created_at": message.CreatedAt,
	}
}

func (s *Server) handleCreateGuestCompletionClaim(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createGuestCompletionClaimRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_completion_claim", "describe the completed work")
		return
	}
	claim, err := s.store.CreateGuestCompletionClaim(r.Context(), store.CreateGuestCompletionClaimInput{
		TokenHash: tokenHash,
		Summary:   req.Summary,
		Now:       time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_completion_claim", "describe the completed work")
		case errors.Is(err, store.ErrCompletionClaimUnavailable):
			writeError(w, http.StatusConflict, "completion_claim_unavailable", "the project is not ready for another completion handoff")
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		default:
			writeInternalError(w, r, "completion_claim_create_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, claim)
}

func (s *Server) handleStartGuestProjectWork(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	project, err := s.store.StartGuestProjectWork(r.Context(), store.StartGuestProjectWorkInput{
		TokenHash: tokenHash,
		Now:       time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		case errors.Is(err, store.ErrProjectUnavailable):
			writeError(w, http.StatusConflict, "project_unavailable", "this project cannot be started from its current status")
		default:
			writeInternalError(w, r, "project_start_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) handleCreateGuestProjectWorkUpdate(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createProjectWorkUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_work_update", "send a valid update type and summary")
		return
	}
	update, err := s.store.CreateGuestProjectWorkUpdate(r.Context(), store.CreateGuestProjectWorkUpdateInput{
		TokenHash: tokenHash,
		Kind:      req.Kind,
		Summary:   req.Summary,
		Now:       time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_work_update", "choose progress, blocked, or resumed and add a summary")
		case errors.Is(err, store.ErrProjectUnavailable):
			writeError(w, http.StatusConflict, "project_unavailable", "this work update is not allowed from the current project status")
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		default:
			writeInternalError(w, r, "project_work_update_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, update)
}

func (s *Server) handleCreateGuestChangeOrder(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createChangeOrderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_change_order", "send a summary, reason, and valid added-work line items")
		return
	}
	lineItems := make([]store.ChangeOrderLineItemInput, 0, len(req.LineItems))
	for _, item := range req.LineItems {
		lineItems = append(lineItems, store.ChangeOrderLineItemInput{Label: item.Label, AmountCents: item.AmountCents})
	}
	changeOrder, err := s.store.CreateGuestChangeOrder(r.Context(), store.CreateGuestChangeOrderInput{
		TokenHash: tokenHash, Summary: req.Summary, Reason: req.Reason,
		LineItems: lineItems, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_change_order", "summary, reason, and at least one positive added-work line item are required")
		case errors.Is(err, store.ErrChangeOrderUnavailable), errors.Is(err, store.ErrProjectUnavailable):
			writeError(w, http.StatusConflict, "change_order_unavailable", "resolve the current change order or move the project into active work before proposing another")
		default:
			writeInternalError(w, r, "change_order_create_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, changeOrder)
}

func (s *Server) handleCreateGuestProjectWarranty(w http.ResponseWriter, r *http.Request) {
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	var req createProjectWarrantyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_warranty", "send valid warranty terms and dates")
		return
	}
	warranty, err := s.store.CreateGuestProjectWarranty(r.Context(), store.CreateGuestProjectWarrantyInput{
		TokenHash: tokenHash, Title: req.Title, Terms: req.Terms,
		StartsAt: req.StartsAt, ExpiresAt: req.ExpiresAt, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInviteNotFound), errors.Is(err, store.ErrInviteExpired), errors.Is(err, store.ErrInviteRevoked):
			writeInviteStoreError(w, err)
		default:
			writeProjectWarrantyError(w, r, err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": warranty.ID, "title": warranty.Title, "terms": warranty.Terms,
		"starts_at": warranty.StartsAt, "expires_at": warranty.ExpiresAt, "created_at": warranty.CreatedAt,
	})
}

func (s *Server) handleListGuestEstimates(w http.ResponseWriter, r *http.Request) {
	homeownerID, workRequestID, ok := attachmentPathValues(w, r)
	if !ok {
		return
	}
	estimates, err := s.store.ListGuestEstimates(r.Context(), homeownerID, workRequestID)
	if err != nil {
		writeInviteStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"estimates": estimates})
}

func (s *Server) handleApproveGuestEstimate(w http.ResponseWriter, r *http.Request) {
	s.handleGuestEstimateDecision(w, r, domain.GuestEstimateStatusApproved)
}

func (s *Server) handleRejectGuestEstimate(w http.ResponseWriter, r *http.Request) {
	s.handleGuestEstimateDecision(w, r, domain.GuestEstimateStatusRejected)
}

func (s *Server) handleGuestEstimateDecision(w http.ResponseWriter, r *http.Request, decision domain.GuestEstimateStatus) {
	homeownerID, workRequestID, ok := attachmentPathValues(w, r)
	if !ok {
		return
	}
	estimateID, ok := requirePathValue(w, r, "estimateID")
	if !ok {
		return
	}
	var req decideGuestEstimateRequest
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_decision", "send a valid decision note")
			return
		}
	}
	result, err := s.store.DecideGuestEstimate(r.Context(), store.DecideGuestEstimateInput{
		HomeownerUserID: homeownerID,
		WorkRequestID:   workRequestID,
		GuestEstimateID: estimateID,
		Decision:        decision,
		DecisionNote:    req.Note,
		Now:             time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_decision", "check the decision details and try again")
		case errors.Is(err, store.ErrWorkRequestNotFound), errors.Is(err, store.ErrEstimateNotFound):
			writeError(w, http.StatusNotFound, "estimate_not_found", "estimate not found for this repair request")
		case errors.Is(err, store.ErrEstimateUnavailable), errors.Is(err, store.ErrWorkRequestUnavailable):
			writeError(w, http.StatusConflict, "estimate_unavailable", "this estimate has already been decided or the repair has already been awarded")
		default:
			writeInternalError(w, r, "estimate_decision_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleClaimGuestProject(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	_, tokenHash, ok := inviteTokenPath(w, r)
	if !ok {
		return
	}
	claim, err := s.store.ClaimGuestProject(r.Context(), store.ClaimGuestProjectInput{
		ContractorUserID: contractorID,
		TokenHash:        tokenHash,
		Now:              time.Now().UTC(),
	})
	if err != nil {
		switch {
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
		return
	}
	writeJSON(w, http.StatusOK, claim)
}

func inviteTokenPath(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	token, ok := requirePathValue(w, r, "token")
	if !ok {
		return "", "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 {
		writeError(w, http.StatusNotFound, "invite_not_found", "this share link is not available")
		return "", "", false
	}
	digest := sha256.Sum256(raw)
	return token, hex.EncodeToString(digest[:]), true
}

func newInviteToken() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	digest := sha256.Sum256(raw)
	return base64.RawURLEncoding.EncodeToString(raw), hex.EncodeToString(digest[:]), nil
}

func writeInviteStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrWorkRequestNotFound):
		writeError(w, http.StatusNotFound, "work_request_not_found", "repair request not found")
	case errors.Is(err, store.ErrInviteNotFound):
		writeError(w, http.StatusNotFound, "invite_not_found", "this share link is not available")
	case errors.Is(err, store.ErrInviteExpired):
		writeError(w, http.StatusGone, "invite_expired", "this share link has expired")
	case errors.Is(err, store.ErrInviteRevoked):
		writeError(w, http.StatusGone, "invite_revoked", "this share link has been revoked")
	case errors.Is(err, store.ErrInviteRateLimited):
		w.Header().Set("Retry-After", "3600")
		writeError(w, http.StatusTooManyRequests, "invitation_rate_limited", "too many email invitations were created recently; try again later")
	case errors.Is(err, store.ErrAttachmentNotFound):
		writeError(w, http.StatusNotFound, "attachment_not_found", "attachment not found")
	case errors.Is(err, store.ErrEstimateUnavailable):
		writeError(w, http.StatusConflict, "estimate_already_submitted", "an estimate has already been submitted through this private link")
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_invite_request", "check the submitted information and try again")
	default:
		writeError(w, http.StatusInternalServerError, "invite_failed", "unable to complete the shared task request")
	}
}
