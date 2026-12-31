package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

const tenkiangIntegrationKind = "tenkiang_readonly"

func (s *Server) requireFamilyAIEnabled(w http.ResponseWriter) bool {
	if !s.cfg.EnableFamilyAI {
		writeError(w, http.StatusNotFound, "family_ai_disabled", "the Galidima integration is not enabled on this installation")
		return false
	}
	return true
}

func (s *Server) handleGetTenkiangConnection(w http.ResponseWriter, r *http.Request) {
	if !s.requireFamilyAIEnabled(w) {
		return
	}
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	token, err := s.store.GetActiveIntegrationToken(r.Context(), homeownerID, tenkiangIntegrationKind)
	if errors.Is(err, store.ErrIntegrationTokenNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"connected": false, "read_only": true})
		return
	}
	if err != nil {
		writeInternalError(w, r, "integration_status_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connected": true, "read_only": true, "connection": token})
}

func (s *Server) handleCreateTenkiangConnection(w http.ResponseWriter, r *http.Request) {
	if !s.requireFamilyAIEnabled(w) {
		return
	}
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	raw, tokenHash, err := newTenkiangToken()
	if err != nil {
		writeInternalError(w, r, "integration_token_failed", err)
		return
	}
	token, err := s.store.CreateIntegrationToken(r.Context(), store.CreateIntegrationTokenInput{
		UserID: homeownerID, Kind: tenkiangIntegrationKind, Label: "Galidima private family AI", TokenHash: tokenHash,
	})
	if err != nil {
		writeInternalError(w, r, "integration_create_failed", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"connected": true, "read_only": true, "token": raw, "connection": token,
		"notice": "Copy this token now. MyCasaPro stores only its hash and cannot show it again.",
	})
}

func (s *Server) handleRevokeTenkiangConnection(w http.ResponseWriter, r *http.Request) {
	if !s.requireFamilyAIEnabled(w) {
		return
	}
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	if err := s.store.RevokeIntegrationTokens(r.Context(), homeownerID, tenkiangIntegrationKind, time.Now().UTC()); err != nil {
		writeInternalError(w, r, "integration_revoke_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connected": false, "read_only": true})
}

func (s *Server) handleTenkiangSnapshot(w http.ResponseWriter, r *http.Request) {
	if !s.requireFamilyAIEnabled(w) {
		return
	}
	raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if !strings.HasPrefix(raw, "mcp_tenkiang_") {
		writeError(w, http.StatusUnauthorized, "integration_auth_required", "a Galidima read-only token is required")
		return
	}
	user, err := s.store.GetUserByIntegrationTokenHash(r.Context(), hashTenkiangToken(raw), tenkiangIntegrationKind, time.Now().UTC())
	if err != nil || user.Role != domain.RoleHomeowner {
		writeError(w, http.StatusUnauthorized, "integration_auth_invalid", "the Galidima token is invalid or revoked")
		return
	}
	dashboard, err := s.store.GetHomeownerDashboard(r.Context(), user.ID)
	if err != nil {
		writeInternalError(w, r, "integration_snapshot_failed", err)
		return
	}
	projects, err := s.store.ListProjectsForHomeowner(r.Context(), user.ID)
	if err != nil {
		writeInternalError(w, r, "integration_snapshot_failed", err)
		return
	}
	details := make([]domain.ProjectDetail, 0, len(projects))
	for _, item := range projects {
		detail, detailErr := s.store.GetProjectDetailForHomeowner(r.Context(), user.ID, item.Project.ID)
		if detailErr != nil {
			writeInternalError(w, r, "integration_snapshot_failed", detailErr)
			return
		}
		details = append(details, detail)
	}
	serviceProviders, err := s.store.ListServiceProvidersForHomeowner(r.Context(), user.ID)
	if err != nil {
		writeInternalError(w, r, "integration_snapshot_failed", err)
		return
	}
	guestEstimates := make([]domain.GuestEstimate, 0)
	for _, workRequest := range dashboard.WorkRequests {
		estimates, estimateErr := s.store.ListGuestEstimates(r.Context(), user.ID, workRequest.ID)
		if estimateErr != nil {
			writeInternalError(w, r, "integration_snapshot_failed", estimateErr)
			return
		}
		guestEstimates = append(guestEstimates, estimates...)
	}
	vendors := make([]map[string]any, 0, len(serviceProviders)+len(guestEstimates))
	for _, provider := range serviceProviders {
		vendors = append(vendors, map[string]any{
			"id": provider.ID, "name": provider.Name, "kind": provider.Kind, "source": "project_organization",
		})
	}
	for _, estimate := range guestEstimates {
		vendors = append(vendors, map[string]any{
			"id": estimate.ID, "name": estimate.ContractorName, "business_name": estimate.BusinessName,
			"email": estimate.Email, "source": "guest_estimate", "work_request_id": estimate.WorkRequestID,
			"last_estimate_cents": estimate.TotalAmountCents, "available_timing": estimate.AvailableTiming,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"schema_version":  "mycasapro.galidima.v2",
		"source":          "mycasapro",
		"consumer":        "galidima",
		"read_only":       true,
		"generated_at":    time.Now().UTC(),
		"homeowner":       map[string]any{"id": user.ID, "display_name": user.DisplayName},
		"dashboard":       dashboard,
		"projects":        details,
		"vendors":         vendors,
		"guest_estimates": guestEstimates,
	})
}

func newTenkiangToken() (string, string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}
	raw := "mcp_tenkiang_" + base64.RawURLEncoding.EncodeToString(bytes)
	return raw, hashTenkiangToken(raw), nil
}

func hashTenkiangToken(raw string) string {
	digest := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(digest[:])
}
