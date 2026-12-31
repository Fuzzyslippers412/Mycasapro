package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/config"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/filestore"
	paymentprovider "github.com/Fuzzyslippers412/Mycasapro/app/internal/payment"
	"github.com/Fuzzyslippers412/Mycasapro/app/internal/store"
)

type Server struct {
	cfg      config.Config
	mux      *http.ServeMux
	store    store.Store
	files    filestore.Store
	payments paymentprovider.Provider

	loginLimiter    *ipRateLimiter
	registerLimiter *ipRateLimiter
	inviteLimiter   *ipRateLimiter
}

type requestIDContextKey struct{}

const (
	loginRateLimitAttempts    = 12
	loginRateLimitWindow      = 5 * time.Minute
	registerRateLimitAttempts = 6
	registerRateLimitWindow   = 15 * time.Minute
	inviteRateLimitAttempts   = 60
	inviteRateLimitWindow     = 10 * time.Minute
	maxRateLimitEntries       = 8192
)

type ipRateLimiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	entries   map[string]rateLimitEntry
	nextSweep time.Time
}

type rateLimitEntry struct {
	windowStart time.Time
	count       int
}

func newIPRateLimiter(limit int, window time.Duration) *ipRateLimiter {
	return &ipRateLimiter{
		limit:     limit,
		window:    window,
		entries:   make(map[string]rateLimitEntry),
		nextSweep: time.Now().UTC().Add(window),
	}
}

func (l *ipRateLimiter) Allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.After(l.nextSweep) {
		for entryKey, entry := range l.entries {
			if now.Sub(entry.windowStart) >= l.window {
				delete(l.entries, entryKey)
			}
		}
		l.nextSweep = now.Add(l.window)
	}

	entry, exists := l.entries[key]
	if !exists && len(l.entries) >= maxRateLimitEntries {
		oldestKey := ""
		var oldestStart time.Time
		for entryKey, candidate := range l.entries {
			if oldestKey == "" || candidate.windowStart.Before(oldestStart) {
				oldestKey = entryKey
				oldestStart = candidate.windowStart
			}
		}
		delete(l.entries, oldestKey)
	}
	if !exists || now.Sub(entry.windowStart) >= l.window {
		l.entries[key] = rateLimitEntry{windowStart: now, count: 1}
		return true, 0
	}

	if entry.count < l.limit {
		entry.count++
		l.entries[key] = entry
		return true, 0
	}

	retryAfter := l.window - now.Sub(entry.windowStart)
	if retryAfter < time.Second {
		retryAfter = time.Second
	}
	return false, retryAfter
}

func NewServer(cfg config.Config) *http.Server {
	return NewServerWithStore(cfg, store.NewMemoryStore())
}

func NewServerWithStore(cfg config.Config, repo store.Store) *http.Server {
	return NewServerWithFileStore(cfg, repo, filestore.NewMemoryStore())
}

func NewServerWithFileStore(cfg config.Config, repo store.Store, files filestore.Store) *http.Server {
	var payments paymentprovider.Provider
	if cfg.StripeEnabled() {
		payments = paymentprovider.NewStripeProvider(cfg.StripeSecretKey, cfg.StripeWebhookSecret)
	}
	return NewServerWithPaymentProvider(cfg, repo, files, payments)
}

func NewServerWithPaymentProvider(cfg config.Config, repo store.Store, files filestore.Store, payments paymentprovider.Provider) *http.Server {
	api := &Server{
		cfg:      cfg,
		mux:      http.NewServeMux(),
		store:    repo,
		files:    files,
		payments: payments,

		loginLimiter:    newIPRateLimiter(loginRateLimitAttempts, loginRateLimitWindow),
		registerLimiter: newIPRateLimiter(registerRateLimitAttempts, registerRateLimitWindow),
		inviteLimiter:   newIPRateLimiter(inviteRateLimitAttempts, inviteRateLimitWindow),
	}
	api.routes()

	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.withMiddleware(api.mux),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /", s.handleRoot)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/meta", s.handleMeta)
	s.mux.HandleFunc("POST /api/v1/webhooks/stripe", s.handleStripeWebhook)
	s.mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	s.mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	s.mux.HandleFunc("GET /api/v1/auth/me", s.handleCurrentUser)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/dashboard", s.handleHomeownerDashboard)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/properties", s.handleListProperties)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/properties", s.handleCreateProperty)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/work-requests", s.handleListWorkRequests)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests", s.handleCreateWorkRequest)
	s.mux.HandleFunc("PATCH /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/visibility", s.handleUpdateWorkRequestVisibility)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/interests", s.handleListOpportunityInterests)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/awards", s.handleAwardOpportunityInterest)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/attachments", s.handleListWorkRequestAttachments)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/attachments", s.handleUploadWorkRequestAttachment)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/attachments/{attachmentID}", s.handleDownloadWorkRequestAttachment)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/invites", s.handleListWorkRequestInvites)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/invites", s.handleCreateWorkRequestInvite)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/invites/{inviteID}/revoke", s.handleRevokeWorkRequestInvite)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/guest-estimates", s.handleListGuestEstimates)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/guest-estimates/{estimateID}/approve", s.handleApproveGuestEstimate)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/guest-estimates/{estimateID}/reject", s.handleRejectGuestEstimate)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/projects", s.handleListHomeownerProjects)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/projects/{projectID}", s.handleGetHomeownerProject)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/messages", s.handleCreateHomeownerMessage)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/estimates/{estimateID}/approve", s.handleApproveEstimate)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/estimates/{estimateID}/reject", s.handleRejectEstimate)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/change-orders/{changeOrderID}/approve", s.handleApproveChangeOrder)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/change-orders/{changeOrderID}/reject", s.handleRejectChangeOrder)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/appointments/{appointmentID}/approve", s.handleApproveAppointment)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/appointments/{appointmentID}/decline", s.handleDeclineAppointment)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/appointments/{appointmentID}/cancel", s.handleCancelHomeownerAppointment)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/completion-claims/{claimID}/accept", s.handleAcceptCompletionClaim)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/completion-claims/{claimID}/reject", s.handleRejectCompletionClaim)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/projects/{projectID}/completion-claims/{claimID}/attachments/{attachmentID}", s.handleDownloadHomeownerCompletionClaimAttachment)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/invoices/{invoiceID}/payments", s.handleRecordInvoicePayment)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/invoices/{invoiceID}/checkout", s.handleCreateInvoiceCheckout)
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/integrations/tenkiang", s.handleGetTenkiangConnection)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/integrations/tenkiang", s.handleCreateTenkiangConnection)
	s.mux.HandleFunc("DELETE /api/v1/homeowners/{homeownerID}/integrations/tenkiang", s.handleRevokeTenkiangConnection)
	s.mux.HandleFunc("GET /api/v1/integrations/tenkiang/snapshot", s.handleTenkiangSnapshot)
	// Galidima is the current product name. Keep the Tenkiang routes as durable
	// aliases so existing private tokens and clients continue to work.
	s.mux.HandleFunc("GET /api/v1/homeowners/{homeownerID}/integrations/galidima", s.handleGetTenkiangConnection)
	s.mux.HandleFunc("POST /api/v1/homeowners/{homeownerID}/integrations/galidima", s.handleCreateTenkiangConnection)
	s.mux.HandleFunc("DELETE /api/v1/homeowners/{homeownerID}/integrations/galidima", s.handleRevokeTenkiangConnection)
	s.mux.HandleFunc("GET /api/v1/integrations/galidima/snapshot", s.handleTenkiangSnapshot)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/dashboard", s.handleContractorDashboard)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/work-requests/{workRequestID}/attachments/{attachmentID}", s.handleDownloadContractorWorkRequestAttachment)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/organizations", s.handleListOrganizations)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/organizations", s.handleCreateOrganization)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/organizations/{organizationID}/payment-account", s.handleGetOrganizationPaymentAccount)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/organizations/{organizationID}/payment-account/onboarding", s.handleCreateOrganizationPaymentOnboarding)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/projects", s.handleListContractorProjects)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/projects/{projectID}", s.handleGetContractorProject)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/messages", s.handleCreateContractorMessage)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/estimates", s.handleCreateEstimate)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/change-orders", s.handleCreateChangeOrder)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/appointments", s.handleCreateAppointment)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/appointments/{appointmentID}/cancel", s.handleCancelContractorAppointment)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/start", s.handleStartProjectWork)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/work-updates", s.handleCreateProjectWorkUpdate)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/completion-claims", s.handleCreateCompletionClaim)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/warranties", s.handleCreateProjectWarranty)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/completion-claims/{claimID}/attachments", s.handleUploadCompletionClaimAttachment)
	s.mux.HandleFunc("GET /api/v1/contractors/{contractorID}/projects/{projectID}/completion-claims/{claimID}/attachments/{attachmentID}", s.handleDownloadContractorCompletionClaimAttachment)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/projects/{projectID}/invoices", s.handleCreateInvoice)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/organizations/{organizationID}/opportunities/{workRequestID}/interest", s.handleCreateOpportunityInterest)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/invites/{token}/claim", s.handleRequestGuestProjectClaim)
	s.mux.HandleFunc("POST /api/v1/contractors/{contractorID}/claims/confirm", s.handleConfirmGuestProjectClaim)
	s.mux.HandleFunc("GET /api/v1/invites/{token}", s.handleGetInviteTask)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/estimates", s.handleCreateGuestEstimate)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/appointments", s.handleCreateGuestAppointment)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/appointments/{appointmentID}/cancel", s.handleCancelGuestAppointment)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/messages", s.handleCreateGuestProjectMessage)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/project/start", s.handleStartGuestProjectWork)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/project/work-updates", s.handleCreateGuestProjectWorkUpdate)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/project/change-orders", s.handleCreateGuestChangeOrder)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/project/warranties", s.handleCreateGuestProjectWarranty)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/completion-claims", s.handleCreateGuestCompletionClaim)
	s.mux.HandleFunc("POST /api/v1/invites/{token}/completion-claims/{claimID}/attachments", s.handleUploadGuestCompletionClaimAttachment)
	s.mux.HandleFunc("GET /api/v1/invites/{token}/completion-claims/{claimID}/attachments/{attachmentID}", s.handleDownloadGuestCompletionClaimAttachment)
	s.mux.HandleFunc("GET /api/v1/invites/{token}/attachments/{attachmentID}", s.handleDownloadInviteAttachment)
	s.registerHomePassportRoutes()
}

func (s *Server) handleRoot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":              s.cfg.AppName,
		"product":           "home-maintenance",
		"status":            "ok",
		"web_url":           s.cfg.WebURL,
		"store_backend":     s.cfg.StoreBackend,
		"email_delivery":    s.cfg.EmailDeliveryEnabled(),
		"payments_provider": s.cfg.PaymentsProvider,
		"provider_payments": s.cfg.StripeEnabled(),
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	healthCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(healthCtx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok": false, "service": "mycasapro-app", "env": s.cfg.Env, "store_backend": s.cfg.StoreBackend,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                true,
		"service":           "mycasapro-app",
		"env":               s.cfg.Env,
		"database":          strings.TrimSpace(s.cfg.DatabaseURL) != "",
		"store_backend":     s.cfg.StoreBackend,
		"email_delivery":    s.cfg.EmailDeliveryEnabled(),
		"payments_provider": s.cfg.PaymentsProvider,
		"provider_payments": s.cfg.StripeEnabled(),
		"time":              time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleMeta(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":              s.cfg.AppName,
		"product":           "home-maintenance",
		"store_backend":     s.cfg.StoreBackend,
		"email_delivery":    s.cfg.EmailDeliveryEnabled(),
		"payments_provider": s.cfg.PaymentsProvider,
		"provider_payments": s.cfg.StripeEnabled(),
		"open_requests":     s.cfg.OpenRequestsEnabled,
		"family_ai_enabled": s.cfg.EnableFamilyAI,
		"roles": []string{
			"homeowner",
			"contractor",
			"contractor_admin",
			"crew_member",
			"platform_admin",
		},
		"modules": []string{
			"properties",
			"work_requests",
			"projects",
			"estimates",
			"appointments",
			"invoices",
			"payments",
			"messages",
			"home_passport",
		},
	})
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.applySecurityHeaders(w)
		requestID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if requestID == "" {
			requestID = newRequestID()
		}
		w.Header().Set("X-Request-Id", requestID)
		r = r.WithContext(context.WithValue(r.Context(), requestIDContextKey{}, requestID))

		originAllowed := s.applyCORS(w, r)
		if r.Method == http.MethodOptions {
			if !originAllowed {
				writeError(w, http.StatusForbidden, "origin_not_allowed", "request origin is not allowed")
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.TrimSpace(r.Header.Get("Origin")) != "" && !originAllowed {
			writeError(w, http.StatusForbidden, "origin_not_allowed", "request origin is not allowed")
			return
		}

		if retryAfterSeconds, limited := s.rateLimitRequest(r); limited {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
			writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests; wait before retrying")
			return
		}

		r = s.withRequestPrincipal(r)
		if !s.authorizeScopedPath(w, r) {
			return
		}

		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("request_id=%s method=%s path=%s duration=%s", requestID, r.Method, requestLogPath(r.URL.Path), time.Since(start))
	})
}

func newRequestID() string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(bytes)
}

func requestIDFromContext(ctx context.Context) string {
	requestID, _ := ctx.Value(requestIDContextKey{}).(string)
	return requestID
}

func requestLogPath(path string) string {
	if strings.Contains(path, "/invites/") {
		return "/api/v1/invites/[redacted]"
	}
	return path
}

func (s *Server) rateLimitRequest(r *http.Request) (int, bool) {
	if r.Method != http.MethodPost {
		return 0, false
	}

	var limiter *ipRateLimiter
	switch r.URL.Path {
	case "/api/v1/auth/login":
		limiter = s.loginLimiter
	case "/api/v1/auth/register":
		limiter = s.registerLimiter
	default:
		if !strings.HasPrefix(r.URL.Path, "/api/v1/invites/") {
			return 0, false
		}
		limiter = s.inviteLimiter
	}

	client := requestClientID(r)
	if limiter == s.inviteLimiter {
		client += ":" + inviteRateLimitKey(r.URL.Path)
	}
	allowed, retryAfter := limiter.Allow(client, time.Now().UTC())
	if allowed {
		return 0, false
	}

	seconds := int(math.Ceil(retryAfter.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	return seconds, true
}

func inviteRateLimitKey(path string) string {
	remainder := strings.TrimPrefix(path, "/api/v1/invites/")
	token, _, _ := strings.Cut(remainder, "/")
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func requestClientID(r *http.Request) string {
	if cloudflareIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cloudflareIP != "" {
		return cloudflareIP
	}

	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		if len(parts) > 0 {
			candidate := strings.TrimSpace(parts[0])
			if candidate != "" {
				return candidate
			}
		}
	}

	if realIP := strings.TrimSpace(r.Header.Get("X-Real-Ip")); realIP != "" {
		return realIP
	}

	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}

	fallback := strings.TrimSpace(r.RemoteAddr)
	if fallback == "" {
		return "unknown"
	}
	return fallback
}

func (s *Server) applySecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
	w.Header().Set("Cache-Control", "no-store")
}

func (s *Server) applyCORS(w http.ResponseWriter, r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	for _, allowed := range s.cfg.AllowedOrigins {
		if origin == allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type createPropertyRequest struct {
	Label        string `json:"label"`
	AddressLine1 string `json:"address_line_1"`
	AddressLine2 string `json:"address_line_2"`
	City         string `json:"city"`
	Region       string `json:"region"`
	PostalCode   string `json:"postal_code"`
	CountryCode  string `json:"country_code"`
}

type createWorkRequestRequest struct {
	PropertyID      string `json:"property_id"`
	Title           string `json:"title"`
	Category        string `json:"category"`
	Area            string `json:"area"`
	Urgency         string `json:"urgency"`
	Description     string `json:"description"`
	PreferredTiming string `json:"preferred_timing"`
	Visibility      string `json:"visibility"`
}

type updateWorkRequestVisibilityRequest struct {
	Visibility string `json:"visibility"`
}

type createOrganizationRequest struct {
	Name string `json:"name"`
}

type createPaymentOnboardingRequest struct {
	Country string `json:"country"`
}

type createOpportunityInterestRequest struct {
	Message string `json:"message"`
}

type awardOpportunityInterestRequest struct {
	InterestID string `json:"interest_id"`
	Title      string `json:"title"`
}

type estimateLineItemRequest struct {
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
}

type createEstimateRequest struct {
	Summary            string                    `json:"summary"`
	Notes              string                    `json:"notes"`
	DepositAmountCents int64                     `json:"deposit_amount_cents"`
	LineItems          []estimateLineItemRequest `json:"line_items"`
}

type createChangeOrderRequest struct {
	Summary   string                    `json:"summary"`
	Reason    string                    `json:"reason"`
	LineItems []estimateLineItemRequest `json:"line_items"`
}

type decideChangeOrderRequest struct {
	Note string `json:"note"`
}

type createProjectWarrantyRequest struct {
	Title     string     `json:"title"`
	Terms     string     `json:"terms"`
	StartsAt  time.Time  `json:"starts_at"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type createAppointmentRequest struct {
	Title    string    `json:"title"`
	Notes    string    `json:"notes"`
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

type decideAppointmentRequest struct {
	Note string `json:"note"`
}

type createInvoiceRequest struct {
	Summary     string    `json:"summary"`
	Notes       string    `json:"notes"`
	AmountCents int64     `json:"amount_cents"`
	DueAt       time.Time `json:"due_at"`
	Allocations []struct {
		SourceType  domain.InvoiceScopeSourceType `json:"source_type"`
		SourceID    string                        `json:"source_id"`
		AmountCents int64                         `json:"amount_cents"`
	} `json:"allocations"`
}

type recordInvoicePaymentRequest struct {
	AmountCents int64  `json:"amount_cents"`
	Method      string `json:"method"`
	Reference   string `json:"reference"`
	Note        string `json:"note"`
}

type createMessageRequest struct {
	Body       string `json:"body"`
	Visibility string `json:"visibility"`
}

type createCompletionClaimRequest struct {
	Summary string `json:"summary"`
}

type createProjectWorkUpdateRequest struct {
	Kind    domain.ProjectWorkUpdateKind `json:"kind"`
	Summary string                       `json:"summary"`
}

type decideCompletionClaimRequest struct {
	Note string `json:"note"`
}

func (s *Server) handleHomeownerDashboard(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}

	dashboard, err := s.store.GetHomeownerDashboard(r.Context(), homeownerID)
	if err != nil {
		writeInternalError(w, r, "dashboard_unavailable", err)
		return
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func (s *Server) handleListProperties(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}

	properties, err := s.store.ListProperties(r.Context(), homeownerID)
	if err != nil {
		writeInternalError(w, r, "properties_unavailable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"homeowner_user_id": homeownerID,
		"properties":        properties,
	})
}

func (s *Server) handleCreateProperty(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}

	var req createPropertyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	property, err := s.store.CreateProperty(r.Context(), store.CreatePropertyInput{
		HomeownerUserID: homeownerID,
		Label:           req.Label,
		AddressLine1:    req.AddressLine1,
		AddressLine2:    req.AddressLine2,
		City:            req.City,
		Region:          req.Region,
		PostalCode:      req.PostalCode,
		CountryCode:     req.CountryCode,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_property", "label, address, city, region, and postal code are required")
		default:
			writeInternalError(w, r, "property_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, property)
}

func (s *Server) handleListWorkRequests(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}

	workRequests, err := s.store.ListWorkRequests(r.Context(), homeownerID)
	if err != nil {
		writeInternalError(w, r, "work_requests_unavailable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"homeowner_user_id": homeownerID,
		"work_requests":     workRequests,
	})
}

func (s *Server) handleCreateWorkRequest(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}

	var req createWorkRequestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	workRequest, err := s.store.CreateWorkRequest(r.Context(), store.CreateWorkRequestInput{
		HomeownerUserID: homeownerID,
		PropertyID:      req.PropertyID,
		Title:           req.Title,
		Category:        req.Category,
		Area:            req.Area,
		Urgency:         req.Urgency,
		Description:     req.Description,
		PreferredTiming: req.PreferredTiming,
		Visibility:      domain.WorkRequestVisibility(strings.TrimSpace(req.Visibility)),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_work_request", "property, title, category, area, urgency, and description are required")
		case errors.Is(err, store.ErrPropertyNotFound):
			writeError(w, http.StatusNotFound, "property_not_found", "the selected property does not belong to this homeowner")
		default:
			writeInternalError(w, r, "work_request_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, workRequest)
}

func (s *Server) handleUpdateWorkRequestVisibility(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	workRequestID, ok := requirePathValue(w, r, "workRequestID")
	if !ok {
		return
	}
	var req updateWorkRequestVisibilityRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if !s.cfg.OpenRequestsEnabled && strings.TrimSpace(req.Visibility) == string(domain.WorkRequestVisibilityQualifiedMarketplace) {
		writeOpenRequestsDisabled(w)
		return
	}
	workRequest, err := s.store.UpdateWorkRequestVisibility(r.Context(), store.UpdateWorkRequestVisibilityInput{
		HomeownerUserID: homeownerID,
		WorkRequestID:   workRequestID,
		Visibility:      domain.WorkRequestVisibility(strings.TrimSpace(req.Visibility)),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_visibility", "visibility must be private or invite_only")
		case errors.Is(err, store.ErrWorkRequestNotFound):
			writeError(w, http.StatusNotFound, "work_request_not_found", "work request not found")
		case errors.Is(err, store.ErrWorkRequestUnavailable):
			writeError(w, http.StatusConflict, "work_request_unavailable", "awarded or closed requests cannot be republished")
		default:
			writeInternalError(w, r, "visibility_update_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, workRequest)
}

func (s *Server) handleListOpportunityInterests(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	workRequestID, ok := requirePathValue(w, r, "workRequestID")
	if !ok {
		return
	}
	interests, err := s.store.ListOpportunityInterests(r.Context(), homeownerID, workRequestID)
	if err != nil {
		if errors.Is(err, store.ErrWorkRequestNotFound) {
			writeError(w, http.StatusNotFound, "work_request_not_found", "work request not found")
		} else {
			writeInternalError(w, r, "opportunity_interests_unavailable", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"work_request_id": workRequestID, "interests": interests})
}

func (s *Server) handleAwardOpportunityInterest(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	workRequestID, ok := requirePathValue(w, r, "workRequestID")
	if !ok {
		return
	}
	var req awardOpportunityInterestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	project, err := s.store.AwardOpportunityInterest(r.Context(), store.AwardOpportunityInterestInput{
		HomeownerUserID: homeownerID,
		WorkRequestID:   workRequestID,
		InterestID:      req.InterestID,
		Title:           req.Title,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_award", "interest is required")
		case errors.Is(err, store.ErrWorkRequestNotFound), errors.Is(err, store.ErrOpportunityInterestNotFound):
			writeError(w, http.StatusNotFound, "interest_not_found", "interest not found for this work request")
		case errors.Is(err, store.ErrWorkRequestUnavailable):
			writeError(w, http.StatusConflict, "work_request_unavailable", "work request has already been awarded or closed")
		default:
			writeInternalError(w, r, "opportunity_award_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, project)
}

func (s *Server) handleListHomeownerProjects(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}

	projects, err := s.store.ListProjectsForHomeowner(r.Context(), homeownerID)
	if err != nil {
		writeInternalError(w, r, "projects_unavailable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"homeowner_user_id": homeownerID,
		"projects":          projects,
	})
}

func (s *Server) handleGetHomeownerProject(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	project, err := s.store.GetProjectDetailForHomeowner(r.Context(), homeownerID, projectID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "project_unavailable", err)
		}
		return
	}
	if s.cfg.StripeEnabled() {
		project.OnlinePaymentReady, err = s.store.OrganizationPaymentReady(r.Context(), project.Item.Project.ContractorOrgID)
		if err != nil {
			writeInternalError(w, r, "project_unavailable", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) handleContractorDashboard(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}

	dashboard, err := s.store.GetContractorDashboard(r.Context(), contractorID)
	if err != nil {
		writeInternalError(w, r, "dashboard_unavailable", err)
		return
	}
	if !s.cfg.OpenRequestsEnabled {
		dashboard.AvailableRequests = []domain.ContractorInboxItem{}
		dashboard.Summary.AvailableRequestCount = 0
	}
	writeJSON(w, http.StatusOK, dashboard)
}

func writeOpenRequestsDisabled(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, "open_requests_disabled", "requests are shared by private invitation only")
}

func (s *Server) handleCreateOpportunityInterest(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.OpenRequestsEnabled {
		writeOpenRequestsDisabled(w)
		return
	}
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	organizationID, ok := requirePathValue(w, r, "organizationID")
	if !ok {
		return
	}
	workRequestID, ok := requirePathValue(w, r, "workRequestID")
	if !ok {
		return
	}
	var req createOpportunityInterestRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	interest, err := s.store.CreateOpportunityInterest(r.Context(), store.CreateOpportunityInterestInput{
		ContractorUserID: contractorID,
		OrganizationID:   organizationID,
		WorkRequestID:    workRequestID,
		Message:          req.Message,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_interest", "contractor, organization, and work request are required")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor does not belong to this organization")
		case errors.Is(err, store.ErrWorkRequestNotFound):
			writeError(w, http.StatusNotFound, "work_request_not_found", "work request not found")
		case errors.Is(err, store.ErrWorkRequestUnavailable):
			writeError(w, http.StatusConflict, "work_request_unavailable", "work request is not accepting interest")
		default:
			writeInternalError(w, r, "opportunity_interest_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, interest)
}

func (s *Server) handleListOrganizations(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}

	organizations, err := s.store.ListOrganizations(r.Context(), contractorID)
	if err != nil {
		writeInternalError(w, r, "organizations_unavailable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contractor_user_id": contractorID,
		"organizations":      organizations,
	})
}

func (s *Server) handleCreateOrganization(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}

	var req createOrganizationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	organization, err := s.store.CreateOrganization(r.Context(), store.CreateOrganizationInput{
		ContractorUserID: contractorID,
		Name:             req.Name,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_organization", "organization name is required")
		default:
			writeInternalError(w, r, "organization_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, organization)
}

func (s *Server) handleGetOrganizationPaymentAccount(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	organizationID, ok := requirePathValue(w, r, "organizationID")
	if !ok {
		return
	}
	if s.payments == nil {
		writeError(w, http.StatusServiceUnavailable, "payments_not_configured", "online payments are not configured for this installation")
		return
	}
	organization, err := s.store.GetOrganizationForContractor(r.Context(), contractorID, organizationID)
	if err != nil {
		s.writeOrganizationPaymentError(w, r, err)
		return
	}
	if organization.PaymentAccountID != "" {
		organization, err = s.refreshOrganizationPaymentAccount(r.Context(), contractorID, organization)
		if err != nil {
			writeInternalError(w, r, "payment_account_refresh_failed", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, organization)
}

func (s *Server) handleCreateOrganizationPaymentOnboarding(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	organizationID, ok := requirePathValue(w, r, "organizationID")
	if !ok {
		return
	}
	if s.payments == nil {
		writeError(w, http.StatusServiceUnavailable, "payments_not_configured", "online payments are not configured for this installation")
		return
	}
	var req createPaymentOnboardingRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	country := strings.ToUpper(strings.TrimSpace(req.Country))
	if country == "" {
		country = "US"
	}
	if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		writeError(w, http.StatusBadRequest, "invalid_country", "country must be a two-letter ISO country code")
		return
	}

	organization, err := s.store.GetOrganizationForContractor(r.Context(), contractorID, organizationID)
	if err != nil {
		s.writeOrganizationPaymentError(w, r, err)
		return
	}
	if organization.PaymentAccountID == "" {
		account, createErr := s.payments.CreateConnectedAccount(r.Context(), paymentprovider.CreateConnectedAccountInput{
			OrganizationID:   organization.ID,
			OrganizationName: organization.Name,
			Country:          country,
			IdempotencyKey:   "mycasapro-connect-" + organization.ID + "-v1",
		})
		if createErr != nil {
			writeInternalError(w, r, "payment_account_create_failed", createErr)
			return
		}
		organization, err = s.saveOrganizationPaymentAccount(r.Context(), contractorID, organization.ID, account)
	} else {
		organization, err = s.refreshOrganizationPaymentAccount(r.Context(), contractorID, organization)
	}
	if err != nil {
		writeInternalError(w, r, "payment_account_save_failed", err)
		return
	}

	baseURL := strings.TrimRight(s.cfg.WebURL, "/") + "/contractor"
	query := "organization_id=" + url.QueryEscape(organization.ID)
	link, err := s.payments.CreateOnboardingLink(r.Context(), paymentprovider.CreateOnboardingLinkInput{
		AccountID:  organization.PaymentAccountID,
		RefreshURL: baseURL + "?payment_setup=refresh&" + query,
		ReturnURL:  baseURL + "?payment_setup=return&" + query,
	})
	if err != nil {
		writeInternalError(w, r, "payment_onboarding_link_failed", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"organization":   organization,
		"onboarding_url": link.URL,
		"expires_at":     link.ExpiresAt,
	})
}

func (s *Server) refreshOrganizationPaymentAccount(ctx context.Context, contractorID string, organization domain.Organization) (domain.Organization, error) {
	account, err := s.payments.GetConnectedAccount(ctx, organization.PaymentAccountID)
	if err != nil {
		return domain.Organization{}, err
	}
	return s.saveOrganizationPaymentAccount(ctx, contractorID, organization.ID, account)
}

func (s *Server) saveOrganizationPaymentAccount(ctx context.Context, contractorID string, organizationID string, account paymentprovider.ConnectedAccount) (domain.Organization, error) {
	return s.store.UpdateOrganizationPaymentAccount(ctx, store.UpdateOrganizationPaymentAccountInput{
		ContractorUserID:  contractorID,
		OrganizationID:    organizationID,
		Provider:          "stripe",
		ProviderAccountID: account.ID,
		DetailsSubmitted:  account.DetailsSubmitted,
		ChargesEnabled:    account.ChargesEnabled,
		PayoutsEnabled:    account.PayoutsEnabled,
		Now:               time.Now().UTC(),
	})
}

func (s *Server) writeOrganizationPaymentError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "contractor does not belong to this organization")
	case errors.Is(err, store.ErrOrganizationNotFound):
		writeError(w, http.StatusNotFound, "organization_not_found", "organization not found")
	case errors.Is(err, store.ErrPaymentAccountConflict):
		writeError(w, http.StatusConflict, "payment_account_conflict", "this organization is already linked to another payment account")
	default:
		writeInternalError(w, r, "payment_account_unavailable", err)
	}
}

func (s *Server) handleListContractorProjects(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}

	projects, err := s.store.ListProjectsForContractor(r.Context(), contractorID)
	if err != nil {
		writeInternalError(w, r, "projects_unavailable", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"contractor_user_id": contractorID,
		"projects":           projects,
	})
}

func (s *Server) handleGetContractorProject(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	project, err := s.store.GetProjectDetailForContractor(r.Context(), contractorID, projectID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "project_unavailable", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) handleCreateHomeownerMessage(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	var req createMessageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	message, err := s.store.CreateProjectMessage(r.Context(), store.CreateProjectMessageInput{
		AuthorUserID: homeownerID,
		AuthorRole:   domain.RoleHomeowner,
		ProjectID:    projectID,
		Visibility:   domain.MessageVisibilityShared,
		Body:         req.Body,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_message", "message body is required")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "message_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, message)
}

func (s *Server) handleCreateContractorMessage(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	var req createMessageRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	visibility := domain.MessageVisibilityShared
	if strings.TrimSpace(req.Visibility) != "" {
		visibility = domain.MessageVisibility(strings.TrimSpace(req.Visibility))
	}

	message, err := s.store.CreateProjectMessage(r.Context(), store.CreateProjectMessageInput{
		AuthorUserID: contractorID,
		AuthorRole:   domain.RoleContractor,
		ProjectID:    projectID,
		Visibility:   visibility,
		Body:         req.Body,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_message", "message body and valid visibility are required")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot post to this project")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "message_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, message)
}

func (s *Server) handleCreateEstimate(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	var req createEstimateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	lineItems := make([]store.EstimateLineItemInput, 0, len(req.LineItems))
	for _, item := range req.LineItems {
		lineItems = append(lineItems, store.EstimateLineItemInput{
			Label:       item.Label,
			AmountCents: item.AmountCents,
		})
	}

	estimate, err := s.store.CreateEstimate(r.Context(), store.CreateEstimateInput{
		ContractorUserID:   contractorID,
		ProjectID:          projectID,
		Summary:            req.Summary,
		Notes:              req.Notes,
		DepositAmountCents: req.DepositAmountCents,
		LineItems:          lineItems,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_estimate", "summary and at least one positive line item are required")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot estimate this project")
		case errors.Is(err, store.ErrProjectUnavailable):
			writeError(w, http.StatusConflict, "project_unavailable", "work has started; propose a change order for added work")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "estimate_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, estimate)
}

func (s *Server) handleCreateChangeOrder(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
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
	changeOrder, err := s.store.CreateChangeOrder(r.Context(), store.CreateChangeOrderInput{
		ContractorUserID: contractorID, ProjectID: projectID, Summary: req.Summary,
		Reason: req.Reason, LineItems: lineItems, Now: time.Now().UTC(),
	})
	if err != nil {
		writeChangeOrderCreateError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, changeOrder)
}

func (s *Server) handleApproveChangeOrder(w http.ResponseWriter, r *http.Request) {
	s.handleChangeOrderDecision(w, r, domain.ChangeOrderStatusApproved)
}

func (s *Server) handleRejectChangeOrder(w http.ResponseWriter, r *http.Request) {
	s.handleChangeOrderDecision(w, r, domain.ChangeOrderStatusRejected)
}

func (s *Server) handleChangeOrderDecision(w http.ResponseWriter, r *http.Request, decision domain.ChangeOrderStatus) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	changeOrderID, ok := requirePathValue(w, r, "changeOrderID")
	if !ok {
		return
	}
	var req decideChangeOrderRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_change_order_decision", "send a valid decision note")
		return
	}
	changeOrder, err := s.store.DecideChangeOrder(r.Context(), store.DecideChangeOrderInput{
		HomeownerUserID: homeownerID, ProjectID: projectID, ChangeOrderID: changeOrderID,
		Decision: decision, DecisionNote: req.Note, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_change_order_decision", "a reason is required when declining added work")
		case errors.Is(err, store.ErrProjectNotFound), errors.Is(err, store.ErrChangeOrderNotFound):
			writeError(w, http.StatusNotFound, "change_order_not_found", "change order not found")
		case errors.Is(err, store.ErrChangeOrderUnavailable):
			writeError(w, http.StatusConflict, "change_order_unavailable", "this change order has already been decided")
		default:
			writeInternalError(w, r, "change_order_decision_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, changeOrder)
}

func writeChangeOrderCreateError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_change_order", "summary, reason, and at least one positive added-work line item are required")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "contractor cannot change this project")
	case errors.Is(err, store.ErrProjectNotFound):
		writeError(w, http.StatusNotFound, "project_not_found", "project not found")
	case errors.Is(err, store.ErrChangeOrderUnavailable), errors.Is(err, store.ErrProjectUnavailable):
		writeError(w, http.StatusConflict, "change_order_unavailable", "resolve the current change order or move the project into active work before proposing another")
	default:
		writeInternalError(w, r, "change_order_create_failed", err)
	}
}

func (s *Server) handleCreateAppointment(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	var req createAppointmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	appointment, err := s.store.CreateAppointment(r.Context(), store.CreateAppointmentInput{
		ContractorUserID: contractorID,
		ProjectID:        projectID,
		Title:            req.Title,
		Notes:            req.Notes,
		StartsAt:         req.StartsAt,
		EndsAt:           req.EndsAt,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_appointment", "title, start time, and end time are required")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot schedule this project")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "appointment_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, appointment)
}

func (s *Server) handleApproveAppointment(w http.ResponseWriter, r *http.Request) {
	s.handleAppointmentDecision(w, r, domain.AppointmentStatusScheduled)
}

func (s *Server) handleDeclineAppointment(w http.ResponseWriter, r *http.Request) {
	s.handleAppointmentDecision(w, r, domain.AppointmentStatusDeclined)
}

func (s *Server) handleAppointmentDecision(w http.ResponseWriter, r *http.Request, decision domain.AppointmentStatus) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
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
	appointment, err := s.store.DecideAppointment(r.Context(), store.DecideAppointmentInput{
		HomeownerUserID: homeownerID,
		ProjectID:       projectID,
		AppointmentID:   appointmentID,
		Decision:        decision,
		DecisionNote:    req.Note,
		Now:             time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_appointment_decision", "appointment decision is invalid")
		case errors.Is(err, store.ErrProjectNotFound), errors.Is(err, store.ErrAppointmentNotFound):
			writeError(w, http.StatusNotFound, "appointment_not_found", "appointment not found")
		case errors.Is(err, store.ErrAppointmentUnavailable):
			writeError(w, http.StatusConflict, "appointment_unavailable", "this appointment proposal has already been decided")
		default:
			writeInternalError(w, r, "appointment_decision_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, appointment)
}

func (s *Server) handleCancelHomeownerAppointment(w http.ResponseWriter, r *http.Request) {
	s.handleCancelAppointment(w, r, "homeownerID", domain.RoleHomeowner)
}

func (s *Server) handleCancelContractorAppointment(w http.ResponseWriter, r *http.Request) {
	s.handleCancelAppointment(w, r, "contractorID", domain.RoleContractor)
}

func (s *Server) handleCancelAppointment(w http.ResponseWriter, r *http.Request, actorPathKey string, actorRole domain.Role) {
	actorID, ok := requirePathValue(w, r, actorPathKey)
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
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
	appointment, err := s.store.CancelAppointment(r.Context(), store.CancelAppointmentInput{
		ActorUserID: actorID, ActorRole: actorRole, ProjectID: projectID, AppointmentID: appointmentID,
		Note: req.Note, Now: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_appointment_cancellation", "appointment cancellation is invalid")
		case errors.Is(err, store.ErrProjectNotFound), errors.Is(err, store.ErrAppointmentNotFound):
			writeError(w, http.StatusNotFound, "appointment_not_found", "appointment not found")
		case errors.Is(err, store.ErrAppointmentUnavailable):
			writeError(w, http.StatusConflict, "appointment_unavailable", "this appointment can no longer be cancelled")
		default:
			writeInternalError(w, r, "appointment_cancellation_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, appointment)
}

func (s *Server) handleCreateCompletionClaim(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	var req createCompletionClaimRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	claim, err := s.store.CreateCompletionClaim(r.Context(), store.CreateCompletionClaimInput{
		ContractorUserID: contractorID,
		ProjectID:        projectID,
		Summary:          req.Summary,
		Now:              time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_completion_claim", "completion summary is required")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot submit completion for this project")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		case errors.Is(err, store.ErrCompletionClaimUnavailable):
			writeError(w, http.StatusConflict, "completion_claim_unavailable", "this project is not ready for another completion review")
		default:
			writeInternalError(w, r, "completion_claim_create_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, claim)
}

func (s *Server) handleCreateProjectWarranty(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	var req createProjectWarrantyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_warranty", "send valid warranty terms and dates")
		return
	}
	warranty, err := s.store.CreateProjectWarranty(r.Context(), store.CreateProjectWarrantyInput{
		ContractorUserID: contractorID, ProjectID: projectID, Title: req.Title, Terms: req.Terms,
		StartsAt: req.StartsAt, ExpiresAt: req.ExpiresAt, Now: time.Now().UTC(),
	})
	if err != nil {
		writeProjectWarrantyError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, warranty)
}

func writeProjectWarrantyError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_warranty", "title and terms are required, and the expiration must be after the coverage start")
	case errors.Is(err, store.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "contractor cannot issue a warranty for this project")
	case errors.Is(err, store.ErrProjectNotFound):
		writeError(w, http.StatusNotFound, "project_not_found", "project not found")
	case errors.Is(err, store.ErrWarrantyUnavailable):
		writeError(w, http.StatusConflict, "warranty_unavailable", "warranty records can be issued after the homeowner accepts the completed work")
	default:
		writeInternalError(w, r, "warranty_create_failed", err)
	}
}

func (s *Server) handleStartProjectWork(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	project, err := s.store.StartProjectWork(r.Context(), store.StartProjectWorkInput{
		ContractorUserID: contractorID,
		ProjectID:        projectID,
		Now:              time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_project_start", "contractor and project are required")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot start this project")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		case errors.Is(err, store.ErrProjectUnavailable):
			writeError(w, http.StatusConflict, "project_unavailable", "this project cannot be started from its current status")
		default:
			writeInternalError(w, r, "project_start_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, project)
}

func (s *Server) handleCreateProjectWorkUpdate(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	var req createProjectWorkUpdateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_work_update", "send a valid update type and summary")
		return
	}
	update, err := s.store.CreateProjectWorkUpdate(r.Context(), store.CreateProjectWorkUpdateInput{
		ContractorUserID: contractorID,
		ProjectID:        projectID,
		Kind:             req.Kind,
		Summary:          req.Summary,
		Now:              time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_work_update", "choose progress, blocked, or resumed and add a summary")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot update this project")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		case errors.Is(err, store.ErrProjectUnavailable):
			writeError(w, http.StatusConflict, "project_unavailable", "this work update is not allowed from the current project status")
		default:
			writeInternalError(w, r, "project_work_update_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusCreated, update)
}

func (s *Server) handleAcceptCompletionClaim(w http.ResponseWriter, r *http.Request) {
	s.handleCompletionClaimDecision(w, r, domain.CompletionClaimStatusAccepted)
}

func (s *Server) handleRejectCompletionClaim(w http.ResponseWriter, r *http.Request) {
	s.handleCompletionClaimDecision(w, r, domain.CompletionClaimStatusRejected)
}

func (s *Server) handleCompletionClaimDecision(w http.ResponseWriter, r *http.Request, decision domain.CompletionClaimStatus) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	claimID, ok := requirePathValue(w, r, "claimID")
	if !ok {
		return
	}
	var req decideCompletionClaimRequest
	if err := decodeOptionalJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	claim, err := s.store.DecideCompletionClaim(r.Context(), store.DecideCompletionClaimInput{
		HomeownerUserID: homeownerID,
		ProjectID:       projectID,
		ClaimID:         claimID,
		Decision:        decision,
		DecisionNote:    req.Note,
		Now:             time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_completion_decision", "completion decision is invalid")
		case errors.Is(err, store.ErrProjectNotFound), errors.Is(err, store.ErrCompletionClaimNotFound):
			writeError(w, http.StatusNotFound, "completion_claim_not_found", "completion claim not found")
		case errors.Is(err, store.ErrCompletionClaimUnavailable):
			writeError(w, http.StatusConflict, "completion_claim_unavailable", "this completion claim has already been decided")
		default:
			writeInternalError(w, r, "completion_claim_decision_failed", err)
		}
		return
	}
	writeJSON(w, http.StatusOK, claim)
}

func (s *Server) handleCreateInvoice(w http.ResponseWriter, r *http.Request) {
	contractorID, ok := requirePathValue(w, r, "contractorID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}

	var req createInvoiceRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	allocations := make([]store.InvoiceAllocationInput, 0, len(req.Allocations))
	for _, allocation := range req.Allocations {
		allocations = append(allocations, store.InvoiceAllocationInput{
			SourceType: allocation.SourceType, SourceID: allocation.SourceID, AmountCents: allocation.AmountCents,
		})
	}
	invoice, err := s.store.CreateInvoice(r.Context(), store.CreateInvoiceInput{
		ContractorUserID: contractorID,
		ProjectID:        projectID,
		Summary:          req.Summary,
		Notes:            req.Notes,
		AmountCents:      req.AmountCents,
		DueAt:            req.DueAt,
		Allocations:      allocations,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_invoice", "summary, due date, and scope allocations matching the invoice total are required")
		case errors.Is(err, store.ErrInvoiceScopeUnavailable):
			writeError(w, http.StatusConflict, "invoice_scope_unavailable", "invoice allocations must stay within the remaining approved estimate and change-order scope")
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "contractor cannot invoice this project")
		case errors.Is(err, store.ErrProjectNotFound):
			writeError(w, http.StatusNotFound, "project_not_found", "project not found")
		default:
			writeInternalError(w, r, "invoice_create_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusCreated, invoice)
}

func (s *Server) handleRecordInvoicePayment(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	invoiceID, ok := requirePathValue(w, r, "invoiceID")
	if !ok {
		return
	}

	var req recordInvoicePaymentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	invoice, err := s.store.RecordInvoicePayment(r.Context(), store.RecordInvoicePaymentInput{
		HomeownerUserID: homeownerID,
		ProjectID:       projectID,
		InvoiceID:       invoiceID,
		AmountCents:     req.AmountCents,
		Method:          req.Method,
		Reference:       req.Reference,
		Note:            req.Note,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_payment", "payment amount and method are required, and the amount cannot exceed the balance")
		case errors.Is(err, store.ErrProjectNotFound), errors.Is(err, store.ErrInvoiceNotFound):
			writeError(w, http.StatusNotFound, "invoice_not_found", "invoice not found")
		case errors.Is(err, store.ErrInvoiceUnavailable):
			writeError(w, http.StatusConflict, "invoice_unavailable", "invoice is already fully paid")
		case errors.Is(err, store.ErrPaymentCheckoutInProgress):
			writeError(w, http.StatusConflict, "payment_checkout_in_progress", "finish or cancel the active online checkout before recording an external payment")
		default:
			writeInternalError(w, r, "invoice_payment_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, invoice)
}

func (s *Server) handleCreateInvoiceCheckout(w http.ResponseWriter, r *http.Request) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	invoiceID, ok := requirePathValue(w, r, "invoiceID")
	if !ok {
		return
	}
	if s.payments == nil || !s.cfg.StripeEnabled() {
		writeError(w, http.StatusServiceUnavailable, "payments_not_configured", "online payments are not configured for this installation")
		return
	}
	now := time.Now().UTC()
	preparation, err := s.store.PrepareInvoiceCheckout(r.Context(), store.PrepareInvoiceCheckoutInput{
		HomeownerUserID: homeownerID,
		ProjectID:       projectID,
		InvoiceID:       invoiceID,
		Provider:        "stripe",
		Currency:        s.cfg.StripeCurrency,
		Now:             now,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrForbidden):
			writeError(w, http.StatusForbidden, "forbidden", "this invoice does not belong to the homeowner")
		case errors.Is(err, store.ErrInvoiceNotFound):
			writeError(w, http.StatusNotFound, "invoice_not_found", "invoice not found")
		case errors.Is(err, store.ErrInvoiceUnavailable):
			writeError(w, http.StatusConflict, "invoice_unavailable", "this invoice has no outstanding balance")
		case errors.Is(err, store.ErrPaymentAccountUnavailable):
			writeError(w, http.StatusConflict, "contractor_payments_unavailable", "the contractor has not finished online payment setup")
		case errors.Is(err, store.ErrPaymentCheckoutUnavailable):
			writeError(w, http.StatusConflict, "checkout_unavailable", "the invoice changed while payment was being prepared; refresh and try again")
		default:
			writeInternalError(w, r, "payment_checkout_failed", err)
		}
		return
	}
	if preparation.Attempt.CheckoutURL != "" && preparation.Attempt.CheckoutExpiresAt != nil && preparation.Attempt.CheckoutExpiresAt.After(now.Add(time.Minute)) {
		writeJSON(w, http.StatusOK, preparation.Attempt)
		return
	}
	projectURL := strings.TrimRight(s.cfg.WebURL, "/") + "/homeowner/projects/" + url.PathEscape(projectID)
	session, err := s.payments.CreateCheckoutSession(r.Context(), paymentprovider.CreateCheckoutSessionInput{
		AttemptID:            preparation.Attempt.ID,
		InvoiceID:            preparation.Invoice.ID,
		ProjectID:            projectID,
		HomeownerUserID:      homeownerID,
		DestinationAccountID: preparation.Organization.PaymentAccountID,
		Description:          preparation.Invoice.Summary,
		AmountCents:          preparation.Attempt.AmountCents,
		Currency:             preparation.Attempt.Currency,
		SuccessURL:           projectURL + "?payment=return",
		CancelURL:            projectURL + "?payment=cancelled",
		IdempotencyKey:       "mycasapro-checkout-" + preparation.Attempt.ID + "-v1",
	})
	if err != nil {
		writeInternalError(w, r, "payment_checkout_provider_failed", err)
		return
	}
	attempt, err := s.store.AttachInvoiceCheckoutSession(r.Context(), store.AttachInvoiceCheckoutSessionInput{
		AttemptID:         preparation.Attempt.ID,
		ProviderSessionID: session.ID,
		CheckoutURL:       session.URL,
		ExpiresAt:         session.ExpiresAt,
		Now:               time.Now().UTC(),
	})
	if err != nil {
		writeInternalError(w, r, "payment_checkout_save_failed", err)
		return
	}
	writeJSON(w, http.StatusCreated, attempt)
}

func (s *Server) handleApproveEstimate(w http.ResponseWriter, r *http.Request) {
	s.handleEstimateDecision(w, r, true)
}

func (s *Server) handleRejectEstimate(w http.ResponseWriter, r *http.Request) {
	s.handleEstimateDecision(w, r, false)
}

func (s *Server) handleEstimateDecision(w http.ResponseWriter, r *http.Request, approve bool) {
	homeownerID, ok := requirePathValue(w, r, "homeownerID")
	if !ok {
		return
	}
	projectID, ok := requirePathValue(w, r, "projectID")
	if !ok {
		return
	}
	estimateID, ok := requirePathValue(w, r, "estimateID")
	if !ok {
		return
	}

	var (
		estimate domain.Estimate
		err      error
	)
	if approve {
		estimate, err = s.store.ApproveEstimate(r.Context(), homeownerID, projectID, estimateID)
	} else {
		estimate, err = s.store.RejectEstimate(r.Context(), homeownerID, projectID, estimateID)
	}
	if err != nil {
		switch {
		case errors.Is(err, store.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "invalid_estimate_decision", "homeowner, project, and estimate identifiers are required")
		case errors.Is(err, store.ErrProjectNotFound), errors.Is(err, store.ErrEstimateNotFound):
			writeError(w, http.StatusNotFound, "estimate_not_found", "estimate not found")
		case errors.Is(err, store.ErrEstimateUnavailable):
			writeError(w, http.StatusConflict, "estimate_unavailable", "this estimate is no longer open for a decision")
		default:
			writeInternalError(w, r, "estimate_decision_failed", err)
		}
		return
	}

	writeJSON(w, http.StatusOK, estimate)
}

func requirePathValue(w http.ResponseWriter, r *http.Request, key string) (string, bool) {
	value := strings.TrimSpace(r.PathValue(key))
	if value == "" {
		writeError(w, http.StatusBadRequest, "missing_path_value", key+" is required")
		return "", false
	}
	return value, true
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		switch {
		case errors.Is(err, io.EOF):
			return errors.New("request body is required")
		case errors.As(err, &syntaxErr):
			return errors.New("request body must be valid JSON")
		case errors.As(err, &typeErr):
			if field := strings.TrimSpace(typeErr.Field); field != "" {
				return fmt.Errorf("invalid value for %s", field)
			}
			return errors.New("request body contains an invalid value")
		case strings.HasPrefix(err.Error(), "json: unknown field"):
			field := strings.TrimPrefix(err.Error(), "json: unknown field")
			field = strings.Trim(strings.TrimSpace(field), "\"")
			if field == "" {
				return errors.New("request body contains an unknown field")
			}
			return fmt.Errorf("unknown field %s", field)
		default:
			return errors.New("request body must be valid JSON")
		}
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func decodeOptionalJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return errors.New("request body must be valid JSON")
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

func writeInternalError(w http.ResponseWriter, r *http.Request, code string, cause error) {
	requestID := requestIDFromContext(r.Context())
	log.Printf("request_id=%s internal_error=%s details=%v", requestID, code, cause)
	writeError(w, http.StatusInternalServerError, code, internalErrorMessage(code))
}

func internalErrorMessage(code string) string {
	switch code {
	case "dashboard_unavailable":
		return "the dashboard is temporarily unavailable"
	case "properties_unavailable":
		return "we could not load properties right now"
	case "property_create_failed":
		return "we could not save this property right now"
	case "work_requests_unavailable":
		return "we could not load repair requests right now"
	case "work_request_create_failed":
		return "we could not create this repair request right now"
	case "projects_unavailable":
		return "we could not load projects right now"
	case "project_unavailable":
		return "we could not load this project right now"
	case "organization_create_failed":
		return "we could not create this organization right now"
	case "organizations_unavailable":
		return "we could not load organizations right now"
	case "message_create_failed":
		return "we could not post this message right now"
	case "estimate_create_failed":
		return "we could not send this estimate right now"
	case "appointment_create_failed":
		return "we could not propose this appointment right now"
	case "appointment_decision_failed":
		return "we could not update this appointment right now"
	case "appointment_cancellation_failed":
		return "we could not cancel this appointment right now"
	case "invoice_create_failed":
		return "we could not create this invoice right now"
	case "invoice_payment_failed":
		return "we could not record this payment right now"
	case "estimate_decision_failed":
		return "we could not update this estimate right now"
	case "project_create_failed":
		return "we could not create this project right now"
	case "project_claim_failed":
		return "we could not add this project to the contractor workspace right now"
	default:
		return "we could not complete that request right now"
	}
}

func writeError(w http.ResponseWriter, status int, code string, message string) {
	writeJSON(w, status, map[string]string{
		"error":   code,
		"message": message,
	})
}
