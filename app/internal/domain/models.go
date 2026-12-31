package domain

import "time"

type Role string

const (
	RoleHomeowner       Role = "homeowner"
	RoleContractor      Role = "contractor"
	RoleContractorAdmin Role = "contractor_admin"
	RoleCrewMember      Role = "crew_member"
	RolePlatformAdmin   Role = "platform_admin"
)

type User struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Role        Role      `json:"role"`
	CreatedAt   time.Time `json:"created_at"`
}

type Organization struct {
	ID                      string     `json:"id"`
	Name                    string     `json:"name"`
	Kind                    string     `json:"kind"`
	PaymentProvider         string     `json:"payment_provider,omitempty"`
	PaymentAccountID        string     `json:"-"`
	PaymentDetailsSubmitted bool       `json:"payment_details_submitted"`
	PaymentChargesEnabled   bool       `json:"payment_charges_enabled"`
	PaymentPayoutsEnabled   bool       `json:"payment_payouts_enabled"`
	PaymentReady            bool       `json:"payment_ready"`
	PaymentAccountUpdatedAt *time.Time `json:"payment_account_updated_at,omitempty"`
	CreatedAt               time.Time  `json:"created_at"`
}

type Property struct {
	ID              string    `json:"id"`
	HomeownerUserID string    `json:"homeowner_user_id"`
	Label           string    `json:"label"`
	AddressLine1    string    `json:"address_line_1"`
	AddressLine2    string    `json:"address_line_2,omitempty"`
	City            string    `json:"city"`
	Region          string    `json:"region"`
	PostalCode      string    `json:"postal_code"`
	CountryCode     string    `json:"country_code"`
	CreatedAt       time.Time `json:"created_at"`
}

type WorkRequestStatus string

const (
	WorkRequestStatusNew       WorkRequestStatus = "new"
	WorkRequestStatusReviewing WorkRequestStatus = "reviewing"
	WorkRequestStatusQuoted    WorkRequestStatus = "quoted"
	WorkRequestStatusApproved  WorkRequestStatus = "approved"
	WorkRequestStatusDeclined  WorkRequestStatus = "declined"
	WorkRequestStatusConverted WorkRequestStatus = "converted"
)

type WorkRequestVisibility string

const (
	WorkRequestVisibilityPrivate              WorkRequestVisibility = "private"
	WorkRequestVisibilityInviteOnly           WorkRequestVisibility = "invite_only"
	WorkRequestVisibilityQualifiedMarketplace WorkRequestVisibility = "qualified_marketplace"
	WorkRequestVisibilityAwarded              WorkRequestVisibility = "awarded"
	WorkRequestVisibilityClosed               WorkRequestVisibility = "closed"
)

type WorkRequest struct {
	ID                 string                `json:"id"`
	PropertyID         string                `json:"property_id"`
	RequestedByUserID  string                `json:"requested_by_user_id"`
	Title              string                `json:"title"`
	Category           string                `json:"category"`
	Area               string                `json:"area"`
	Urgency            string                `json:"urgency"`
	Description        string                `json:"description"`
	PreferredTiming    string                `json:"preferred_timing,omitempty"`
	Status             WorkRequestStatus     `json:"status"`
	Visibility         WorkRequestVisibility `json:"visibility"`
	Attachments        []Attachment          `json:"attachments"`
	GuestEstimateCount int                   `json:"guest_estimate_count"`
	InterestCount      int                   `json:"interest_count"`
	CreatedAt          time.Time             `json:"created_at"`
}

type WorkRequestInvite struct {
	ID              string              `json:"id"`
	WorkRequestID   string              `json:"work_request_id"`
	HomeownerUserID string              `json:"homeowner_user_id"`
	RecipientName   string              `json:"recipient_name,omitempty"`
	RecipientEmail  string              `json:"recipient_email,omitempty"`
	DeliveryStatus  EmailDeliveryStatus `json:"delivery_status"`
	ExpiresAt       time.Time           `json:"expires_at"`
	RevokedAt       *time.Time          `json:"revoked_at,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
}

type EmailDeliveryStatus string

const (
	EmailDeliveryLinkCreated EmailDeliveryStatus = "link_created"
	EmailDeliveryQueued      EmailDeliveryStatus = "queued"
	EmailDeliveryProcessing  EmailDeliveryStatus = "processing"
	EmailDeliverySent        EmailDeliveryStatus = "sent"
	EmailDeliveryFailed      EmailDeliveryStatus = "failed"
	EmailDeliveryCanceled    EmailDeliveryStatus = "canceled"
)

type EmailNotification struct {
	ID             string              `json:"id"`
	Kind           string              `json:"kind"`
	AggregateID    string              `json:"aggregate_id"`
	RecipientEmail string              `json:"recipient_email"`
	Subject        string              `json:"subject"`
	TextBody       string              `json:"-"`
	HTMLBody       string              `json:"-"`
	DeliveryStatus EmailDeliveryStatus `json:"status"`
	Attempts       int                 `json:"attempts"`
	NextAttemptAt  time.Time           `json:"next_attempt_at"`
	LockedUntil    *time.Time          `json:"locked_until,omitempty"`
	LastError      string              `json:"last_error,omitempty"`
	CreatedAt      time.Time           `json:"created_at"`
	SentAt         *time.Time          `json:"sent_at,omitempty"`
}

// InviteProperty carries the label and street address only after award.
type InviteProperty struct {
	Label        string `json:"label,omitempty"`
	AddressLine1 string `json:"address_line_1,omitempty"`
	AddressLine2 string `json:"address_line_2,omitempty"`
	City         string `json:"city"`
	Region       string `json:"region"`
	PostalCode   string `json:"postal_code,omitempty"`
	CountryCode  string `json:"country_code"`
}

type InviteTask struct {
	Invite           WorkRequestInvite        `json:"invite"`
	WorkRequest      WorkRequest              `json:"work_request"`
	Property         InviteProperty           `json:"property"`
	Response         *GuestEstimate           `json:"response,omitempty"`
	Project          *Project                 `json:"project,omitempty"`
	Appointments     []Appointment            `json:"appointments,omitempty"`
	Messages         []ProjectMessage         `json:"messages,omitempty"`
	CompletionClaims []ProjectCompletionClaim `json:"completion_claims,omitempty"`
	WorkUpdates      []ProjectWorkUpdate      `json:"work_updates,omitempty"`
	ChangeOrders     []ChangeOrder            `json:"change_orders,omitempty"`
	Warranties       []ProjectWarranty        `json:"warranties,omitempty"`
}

type GuestEstimateLineItem struct {
	ID              string `json:"id"`
	GuestEstimateID string `json:"guest_estimate_id"`
	Label           string `json:"label"`
	AmountCents     int64  `json:"amount_cents"`
	Position        int    `json:"position"`
}

type GuestEstimateStatus string

const (
	GuestEstimateStatusSubmitted GuestEstimateStatus = "submitted"
	GuestEstimateStatusApproved  GuestEstimateStatus = "approved"
	GuestEstimateStatusRejected  GuestEstimateStatus = "rejected"
)

type GuestEstimate struct {
	ID               string                  `json:"id"`
	InviteID         string                  `json:"invite_id,omitempty"`
	WorkRequestID    string                  `json:"work_request_id,omitempty"`
	ContractorName   string                  `json:"contractor_name"`
	BusinessName     string                  `json:"business_name,omitempty"`
	Email            string                  `json:"email"`
	Summary          string                  `json:"summary"`
	Notes            string                  `json:"notes,omitempty"`
	AvailableTiming  string                  `json:"available_timing,omitempty"`
	TotalAmountCents int64                   `json:"total_amount_cents"`
	Status           GuestEstimateStatus     `json:"status"`
	DecisionNote     string                  `json:"decision_note,omitempty"`
	AwardedProjectID string                  `json:"awarded_project_id,omitempty"`
	LineItems        []GuestEstimateLineItem `json:"line_items"`
	CreatedAt        time.Time               `json:"created_at"`
	DecidedAt        *time.Time              `json:"decided_at,omitempty"`
}

type GuestEstimateDecision struct {
	Estimate GuestEstimate `json:"estimate"`
	Project  *Project      `json:"project,omitempty"`
}

type GuestProjectClaim struct {
	Organization Organization `json:"organization"`
	Project      Project      `json:"project"`
}

type Attachment struct {
	ID                string    `json:"id"`
	WorkRequestID     string    `json:"work_request_id,omitempty"`
	ProjectID         string    `json:"project_id,omitempty"`
	CompletionClaimID string    `json:"completion_claim_id,omitempty"`
	UploadedByUserID  string    `json:"uploaded_by_user_id,omitempty"`
	FileName          string    `json:"file_name"`
	ContentType       string    `json:"content_type"`
	SizeBytes         int64     `json:"size_bytes"`
	SHA256            string    `json:"sha256"`
	StorageKey        string    `json:"-"`
	CreatedAt         time.Time `json:"created_at"`
}

type ProjectStatus string

const (
	ProjectStatusDraft            ProjectStatus = "draft"
	ProjectStatusApproved         ProjectStatus = "approved"
	ProjectStatusScheduled        ProjectStatus = "scheduled"
	ProjectStatusInProgress       ProjectStatus = "in_progress"
	ProjectStatusCompletionReview ProjectStatus = "completion_review"
	ProjectStatusBlocked          ProjectStatus = "blocked"
	ProjectStatusCompleted        ProjectStatus = "completed"
	ProjectStatusClosed           ProjectStatus = "closed"
	ProjectStatusCancelled        ProjectStatus = "cancelled"
)

type Project struct {
	ID              string        `json:"id"`
	PropertyID      string        `json:"property_id"`
	WorkRequestID   string        `json:"work_request_id"`
	ContractorOrgID string        `json:"contractor_org_id"`
	Title           string        `json:"title"`
	Status          ProjectStatus `json:"status"`
	CreatedAt       time.Time     `json:"created_at"`
	StartedAt       *time.Time    `json:"started_at,omitempty"`
}

type ProjectWorkUpdateKind string

const (
	ProjectWorkUpdateProgress ProjectWorkUpdateKind = "progress"
	ProjectWorkUpdateBlocked  ProjectWorkUpdateKind = "blocked"
	ProjectWorkUpdateResumed  ProjectWorkUpdateKind = "resumed"
)

type ProjectWorkUpdate struct {
	ID              string                `json:"id"`
	ProjectID       string                `json:"project_id"`
	ContractorOrgID string                `json:"contractor_org_id"`
	Kind            ProjectWorkUpdateKind `json:"kind"`
	Summary         string                `json:"summary"`
	CreatedAt       time.Time             `json:"created_at"`
}

type DashboardSummary struct {
	PropertyCount           int            `json:"property_count"`
	OpenRepairCount         int            `json:"open_repair_count"`
	PendingApprovalCount    int            `json:"pending_approval_count"`
	ScheduledVisitCount     int            `json:"scheduled_visit_count"`
	ActiveProjectCount      int            `json:"active_project_count"`
	CompletedProjectCount   int            `json:"completed_project_count"`
	OutstandingInvoiceCount int            `json:"outstanding_invoice_count"`
	OutstandingAmountCents  int64          `json:"outstanding_amount_cents"`
	RequestsByStatus        map[string]int `json:"requests_by_status"`
}

type DashboardUpcomingVisit struct {
	AppointmentID string    `json:"appointment_id"`
	ProjectID     string    `json:"project_id"`
	PropertyID    string    `json:"property_id"`
	ProjectTitle  string    `json:"project_title"`
	Title         string    `json:"title"`
	StartsAt      time.Time `json:"starts_at"`
	EndsAt        time.Time `json:"ends_at"`
}

type DashboardOpenInvoice struct {
	InvoiceID              string    `json:"invoice_id"`
	ProjectID              string    `json:"project_id"`
	PropertyID             string    `json:"property_id"`
	ProjectTitle           string    `json:"project_title"`
	Summary                string    `json:"summary"`
	OutstandingAmountCents int64     `json:"outstanding_amount_cents"`
	DueAt                  time.Time `json:"due_at"`
}

type DashboardPendingApproval struct {
	Kind          string `json:"kind"`
	PropertyID    string `json:"property_id"`
	ProjectID     string `json:"project_id,omitempty"`
	WorkRequestID string `json:"work_request_id,omitempty"`
	Title         string `json:"title"`
}

type HomeownerDashboard struct {
	HomeownerUserID  string                     `json:"homeowner_user_id"`
	Summary          DashboardSummary           `json:"summary"`
	Properties       []Property                 `json:"properties"`
	WorkRequests     []WorkRequest              `json:"work_requests"`
	ActiveProjects   []ProjectWorkspaceItem     `json:"active_projects"`
	ProjectHistory   []ProjectWorkspaceItem     `json:"project_history"`
	UpcomingVisits   []DashboardUpcomingVisit   `json:"upcoming_visits"`
	OpenInvoices     []DashboardOpenInvoice     `json:"open_invoices"`
	PendingApprovals []DashboardPendingApproval `json:"pending_approvals"`
}

// OpportunityProperty is all a contractor may know about a home before award.
type OpportunityProperty struct {
	City        string `json:"city"`
	Region      string `json:"region"`
	CountryCode string `json:"country_code"`
}

type OpportunityInterestStatus string

const (
	OpportunityInterestStatusInterested OpportunityInterestStatus = "interested"
	OpportunityInterestStatusAwarded    OpportunityInterestStatus = "awarded"
	OpportunityInterestStatusLost       OpportunityInterestStatus = "lost"
	OpportunityInterestStatusWithdrawn  OpportunityInterestStatus = "withdrawn"
)

type OpportunityInterest struct {
	ID               string                    `json:"id"`
	WorkRequestID    string                    `json:"work_request_id"`
	ContractorOrgID  string                    `json:"contractor_org_id"`
	OrganizationName string                    `json:"organization_name"`
	Message          string                    `json:"message,omitempty"`
	Status           OpportunityInterestStatus `json:"status"`
	CreatedAt        time.Time                 `json:"created_at"`
	UpdatedAt        time.Time                 `json:"updated_at"`
}

type ContractorInboxItem struct {
	WorkRequest WorkRequest           `json:"work_request"`
	Property    OpportunityProperty   `json:"property"`
	Interests   []OpportunityInterest `json:"interests"`
}

type ProjectWorkspaceItem struct {
	Project         Project      `json:"project"`
	Property        Property     `json:"property"`
	WorkRequest     *WorkRequest `json:"work_request,omitempty"`
	ContractorName  string       `json:"contractor_name,omitempty"`
	ContractorEmail string       `json:"contractor_email,omitempty"`
}

type EstimateStatus string

const (
	EstimateStatusDraft    EstimateStatus = "draft"
	EstimateStatusSent     EstimateStatus = "sent"
	EstimateStatusApproved EstimateStatus = "approved"
	EstimateStatusRejected EstimateStatus = "rejected"
	// EstimateStatusSuperseded marks a quote replaced by a later approval. It is not billable.
	EstimateStatusSuperseded EstimateStatus = "superseded"
)

type EstimateLineItem struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	AmountCents int64  `json:"amount_cents"`
	Position    int    `json:"position"`
}

type Estimate struct {
	ID                 string             `json:"id"`
	ProjectID          string             `json:"project_id"`
	ContractorOrgID    string             `json:"contractor_org_id"`
	Summary            string             `json:"summary"`
	Notes              string             `json:"notes,omitempty"`
	DepositAmountCents int64              `json:"deposit_amount_cents"`
	TotalAmountCents   int64              `json:"total_amount_cents"`
	Status             EstimateStatus     `json:"status"`
	LineItems          []EstimateLineItem `json:"line_items"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
	SentAt             *time.Time         `json:"sent_at,omitempty"`
	DecidedAt          *time.Time         `json:"decided_at,omitempty"`
}

type ChangeOrderStatus string

const (
	ChangeOrderStatusProposed ChangeOrderStatus = "proposed"
	ChangeOrderStatusApproved ChangeOrderStatus = "approved"
	ChangeOrderStatusRejected ChangeOrderStatus = "rejected"
)

type ChangeOrderLineItem struct {
	ID            string `json:"id"`
	ChangeOrderID string `json:"change_order_id"`
	Label         string `json:"label"`
	AmountCents   int64  `json:"amount_cents"`
	Position      int    `json:"position"`
}

type ChangeOrder struct {
	ID              string                `json:"id"`
	ProjectID       string                `json:"project_id"`
	ContractorOrgID string                `json:"contractor_org_id"`
	Summary         string                `json:"summary"`
	Reason          string                `json:"reason"`
	TotalDeltaCents int64                 `json:"total_delta_cents"`
	Status          ChangeOrderStatus     `json:"status"`
	DecisionNote    string                `json:"decision_note,omitempty"`
	LineItems       []ChangeOrderLineItem `json:"line_items"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
	DecidedAt       *time.Time            `json:"decided_at,omitempty"`
}

type AppointmentStatus string

const (
	AppointmentStatusProposed  AppointmentStatus = "proposed"
	AppointmentStatusScheduled AppointmentStatus = "scheduled"
	AppointmentStatusDeclined  AppointmentStatus = "declined"
	AppointmentStatusCompleted AppointmentStatus = "completed"
	AppointmentStatusCancelled AppointmentStatus = "cancelled"
)

type Appointment struct {
	ID               string            `json:"id"`
	ProjectID        string            `json:"project_id"`
	ContractorOrgID  string            `json:"contractor_org_id"`
	Title            string            `json:"title"`
	Notes            string            `json:"notes,omitempty"`
	StartsAt         time.Time         `json:"starts_at"`
	EndsAt           time.Time         `json:"ends_at"`
	Status           AppointmentStatus `json:"status"`
	DecisionNote     string            `json:"decision_note,omitempty"`
	CancellationNote string            `json:"cancellation_note,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
	DecidedAt        *time.Time        `json:"decided_at,omitempty"`
	CancelledAt      *time.Time        `json:"cancelled_at,omitempty"`
}

type InvoiceStatus string

const (
	InvoiceStatusSent          InvoiceStatus = "sent"
	InvoiceStatusPartiallyPaid InvoiceStatus = "partially_paid"
	InvoiceStatusPaid          InvoiceStatus = "paid"
)

type Payment struct {
	ID                string    `json:"id"`
	InvoiceID         string    `json:"invoice_id"`
	PayerUserID       string    `json:"payer_user_id"`
	AmountCents       int64     `json:"amount_cents"`
	Source            string    `json:"source"`
	Method            string    `json:"method"`
	Reference         string    `json:"reference,omitempty"`
	ProviderPaymentID string    `json:"provider_payment_id,omitempty"`
	Note              string    `json:"note,omitempty"`
	PaidAt            time.Time `json:"paid_at"`
	CreatedAt         time.Time `json:"created_at"`
}

type PaymentAttemptStatus string

const (
	PaymentAttemptPending   PaymentAttemptStatus = "pending"
	PaymentAttemptSucceeded PaymentAttemptStatus = "succeeded"
	PaymentAttemptFailed    PaymentAttemptStatus = "failed"
	PaymentAttemptCanceled  PaymentAttemptStatus = "canceled"
)

type PaymentAttempt struct {
	ID                string               `json:"id"`
	InvoiceID         string               `json:"invoice_id"`
	ProjectID         string               `json:"project_id"`
	HomeownerUserID   string               `json:"homeowner_user_id"`
	ContractorOrgID   string               `json:"contractor_org_id"`
	Provider          string               `json:"provider"`
	ProviderSessionID string               `json:"-"`
	ProviderPaymentID string               `json:"-"`
	AmountCents       int64                `json:"amount_cents"`
	Currency          string               `json:"currency"`
	Status            PaymentAttemptStatus `json:"status"`
	CheckoutURL       string               `json:"checkout_url,omitempty"`
	CheckoutExpiresAt *time.Time           `json:"checkout_expires_at,omitempty"`
	CreatedAt         time.Time            `json:"created_at"`
	UpdatedAt         time.Time            `json:"updated_at"`
}

type InvoiceScopeSourceType string

const (
	InvoiceScopeEstimate    InvoiceScopeSourceType = "estimate"
	InvoiceScopeChangeOrder InvoiceScopeSourceType = "change_order"
	InvoiceScopeLegacy      InvoiceScopeSourceType = "legacy"
)

type InvoiceAllocation struct {
	ID          string                 `json:"id"`
	InvoiceID   string                 `json:"invoice_id"`
	SourceType  InvoiceScopeSourceType `json:"source_type"`
	SourceID    string                 `json:"source_id"`
	SourceLabel string                 `json:"source_label"`
	AmountCents int64                  `json:"amount_cents"`
}

type Invoice struct {
	ID                     string              `json:"id"`
	ProjectID              string              `json:"project_id"`
	ContractorOrgID        string              `json:"contractor_org_id"`
	Summary                string              `json:"summary"`
	Notes                  string              `json:"notes,omitempty"`
	AmountCents            int64               `json:"amount_cents"`
	AmountPaidCents        int64               `json:"amount_paid_cents"`
	OutstandingAmountCents int64               `json:"outstanding_amount_cents"`
	Status                 InvoiceStatus       `json:"status"`
	DueAt                  time.Time           `json:"due_at"`
	Allocations            []InvoiceAllocation `json:"allocations"`
	Payments               []Payment           `json:"payments"`
	CreatedAt              time.Time           `json:"created_at"`
	UpdatedAt              time.Time           `json:"updated_at"`
	IssuedAt               time.Time           `json:"issued_at"`
	PaidAt                 *time.Time          `json:"paid_at,omitempty"`
}

type MessageVisibility string

const (
	MessageVisibilityShared   MessageVisibility = "shared"
	MessageVisibilityInternal MessageVisibility = "internal"
)

type ProjectMessage struct {
	ID           string            `json:"id"`
	ProjectID    string            `json:"project_id"`
	AuthorUserID string            `json:"author_user_id,omitempty"`
	AuthorLabel  string            `json:"author_label,omitempty"`
	AuthorRole   Role              `json:"author_role"`
	Visibility   MessageVisibility `json:"visibility"`
	Body         string            `json:"body"`
	CreatedAt    time.Time         `json:"created_at"`
}

type CompletionClaimStatus string

const (
	CompletionClaimStatusSubmitted CompletionClaimStatus = "submitted"
	CompletionClaimStatusAccepted  CompletionClaimStatus = "accepted"
	CompletionClaimStatusRejected  CompletionClaimStatus = "rejected"
)

type ProjectCompletionClaim struct {
	ID              string                `json:"id"`
	ProjectID       string                `json:"project_id"`
	ContractorOrgID string                `json:"contractor_org_id"`
	Summary         string                `json:"summary"`
	Status          CompletionClaimStatus `json:"status"`
	DecisionNote    string                `json:"decision_note,omitempty"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
	DecidedAt       *time.Time            `json:"decided_at,omitempty"`
	Attachments     []Attachment          `json:"attachments"`
}

type ProjectWarranty struct {
	ID              string     `json:"id"`
	ProjectID       string     `json:"project_id"`
	ContractorOrgID string     `json:"contractor_org_id"`
	Title           string     `json:"title"`
	Terms           string     `json:"terms"`
	StartsAt        time.Time  `json:"starts_at"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type ContractorDashboardSummary struct {
	OrganizationCount     int `json:"organization_count"`
	AvailableRequestCount int `json:"available_request_count"`
	ActiveProjectCount    int `json:"active_project_count"`
	CompletedProjectCount int `json:"completed_project_count"`
	PendingQuoteCount     int `json:"pending_quote_count"`
}

type ContractorDashboard struct {
	ContractorUserID  string                     `json:"contractor_user_id"`
	Summary           ContractorDashboardSummary `json:"summary"`
	Organizations     []Organization             `json:"organizations"`
	AvailableRequests []ContractorInboxItem      `json:"available_requests"`
	ActiveProjects    []ProjectWorkspaceItem     `json:"active_projects"`
	ProjectHistory    []ProjectWorkspaceItem     `json:"project_history"`
}

type ProjectTimelineEvent struct {
	ID          string    `json:"id"`
	EventType   string    `json:"event_type"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type ProjectDetail struct {
	ViewerRole       string                   `json:"viewer_role"`
	Item             ProjectWorkspaceItem     `json:"item"`
	Estimates        []Estimate               `json:"estimates"`
	Appointments     []Appointment            `json:"appointments"`
	Invoices         []Invoice                `json:"invoices"`
	Messages         []ProjectMessage         `json:"messages"`
	CompletionClaims []ProjectCompletionClaim `json:"completion_claims"`
	WorkUpdates      []ProjectWorkUpdate      `json:"work_updates"`
	ChangeOrders     []ChangeOrder            `json:"change_orders"`
	Warranties       []ProjectWarranty        `json:"warranties"`
	Timeline         []ProjectTimelineEvent   `json:"timeline"`
	// OnlinePaymentReady is true only when this installation and this contractor can both take online payments.
	OnlinePaymentReady bool `json:"online_payment_ready"`
}

type IntegrationToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	Kind       string     `json:"kind"`
	Label      string     `json:"label"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}
