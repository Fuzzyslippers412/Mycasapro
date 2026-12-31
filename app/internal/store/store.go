package store

import (
	"context"
	"errors"
	"time"

	"github.com/Fuzzyslippers412/Mycasapro/app/internal/domain"
)

const guestProjectAccessLifetime = 90 * 24 * time.Hour

var (
	ErrUserNotFound                = errors.New("user not found")
	ErrUserExists                  = errors.New("user already exists")
	ErrSessionNotFound             = errors.New("session not found")
	ErrPropertyNotFound            = errors.New("property not found")
	ErrInvalidInput                = errors.New("invalid input")
	ErrOrganizationNotFound        = errors.New("organization not found")
	ErrWorkRequestNotFound         = errors.New("work request not found")
	ErrWorkRequestUnavailable      = errors.New("work request unavailable")
	ErrProjectNotFound             = errors.New("project not found")
	ErrProjectUnavailable          = errors.New("project unavailable")
	ErrEstimateNotFound            = errors.New("estimate not found")
	ErrEstimateUnavailable         = errors.New("estimate unavailable")
	ErrChangeOrderNotFound         = errors.New("change order not found")
	ErrChangeOrderUnavailable      = errors.New("change order unavailable")
	ErrWarrantyUnavailable         = errors.New("warranty unavailable")
	ErrAppointmentNotFound         = errors.New("appointment not found")
	ErrAppointmentUnavailable      = errors.New("appointment unavailable")
	ErrCompletionClaimNotFound     = errors.New("completion claim not found")
	ErrCompletionClaimUnavailable  = errors.New("completion claim unavailable")
	ErrInvoiceNotFound             = errors.New("invoice not found")
	ErrInvoiceUnavailable          = errors.New("invoice unavailable")
	ErrInvoiceScopeUnavailable     = errors.New("invoice scope unavailable")
	ErrPaymentAccountUnavailable   = errors.New("payment account unavailable")
	ErrPaymentAccountConflict      = errors.New("payment account conflict")
	ErrPaymentCheckoutUnavailable  = errors.New("payment checkout unavailable")
	ErrPaymentCheckoutInProgress   = errors.New("payment checkout in progress")
	ErrAttachmentNotFound          = errors.New("attachment not found")
	ErrAttachmentLimit             = errors.New("attachment limit reached")
	ErrInviteNotFound              = errors.New("invite not found")
	ErrInviteExpired               = errors.New("invite expired")
	ErrInviteRevoked               = errors.New("invite revoked")
	ErrInviteRateLimited           = errors.New("invite rate limited")
	ErrClaimConfirmationInvalid    = errors.New("claim confirmation invalid")
	ErrOpportunityInterestNotFound = errors.New("opportunity interest not found")
	ErrOpportunityInterestExists   = errors.New("opportunity interest already exists")
	ErrForbidden                   = errors.New("forbidden")
	ErrIntegrationTokenNotFound    = errors.New("integration token not found")
)

type CreateUserInput struct {
	Email        string
	DisplayName  string
	Role         domain.Role
	PasswordHash string
}

type UserCredentials struct {
	User         domain.User
	PasswordHash string
}

type CreateSessionInput struct {
	UserID    string
	TokenHash string
	ExpiresAt time.Time
}

type CreateIntegrationTokenInput struct {
	UserID    string
	Kind      string
	Label     string
	TokenHash string
}

type CreatePropertyInput struct {
	HomeownerUserID string
	Label           string
	AddressLine1    string
	AddressLine2    string
	City            string
	Region          string
	PostalCode      string
	CountryCode     string
}

type CreateWorkRequestInput struct {
	HomeownerUserID string
	PropertyID      string
	Title           string
	Category        string
	Area            string
	Urgency         string
	Description     string
	PreferredTiming string
	Visibility      domain.WorkRequestVisibility
}

type UpdateWorkRequestVisibilityInput struct {
	HomeownerUserID string
	WorkRequestID   string
	Visibility      domain.WorkRequestVisibility
}

type CreateWorkRequestAttachmentInput struct {
	HomeownerUserID string
	WorkRequestID   string
	StorageKey      string
	FileName        string
	ContentType     string
	SizeBytes       int64
	SHA256          string
}

type CreateWorkRequestInviteInput struct {
	HomeownerUserID string
	WorkRequestID   string
	TokenHash       string
	RecipientName   string
	RecipientEmail  string
	EmailSubject    string
	EmailTextBody   string
	EmailHTMLBody   string
	ExpiresAt       time.Time
}

type GuestEstimateLineItemInput struct {
	Label       string
	AmountCents int64
}

type CreateGuestEstimateInput struct {
	TokenHash       string
	ContractorName  string
	BusinessName    string
	Email           string
	Summary         string
	Notes           string
	AvailableTiming string
	LineItems       []GuestEstimateLineItemInput
	Now             time.Time
}

type CreateGuestAppointmentInput struct {
	TokenHash string
	Title     string
	Notes     string
	StartsAt  time.Time
	EndsAt    time.Time
	Now       time.Time
}

type CancelGuestAppointmentInput struct {
	TokenHash     string
	AppointmentID string
	Note          string
	Now           time.Time
}

type CreateGuestCompletionClaimInput struct {
	TokenHash string
	Summary   string
	Now       time.Time
}

type StartGuestProjectWorkInput struct {
	TokenHash string
	Now       time.Time
}

type CreateGuestProjectWorkUpdateInput struct {
	TokenHash string
	Kind      domain.ProjectWorkUpdateKind
	Summary   string
	Now       time.Time
}

type CreateGuestProjectMessageInput struct {
	TokenHash string
	Body      string
	Now       time.Time
}

type DecideGuestEstimateInput struct {
	HomeownerUserID string
	WorkRequestID   string
	GuestEstimateID string
	Decision        domain.GuestEstimateStatus
	DecisionNote    string
	Now             time.Time
}

type CreateOrganizationInput struct {
	ContractorUserID string
	Name             string
}

type UpdateOrganizationPaymentAccountInput struct {
	ContractorUserID  string
	OrganizationID    string
	Provider          string
	ProviderAccountID string
	DetailsSubmitted  bool
	ChargesEnabled    bool
	PayoutsEnabled    bool
	Now               time.Time
}

type CreateOpportunityInterestInput struct {
	ContractorUserID string
	OrganizationID   string
	WorkRequestID    string
	Message          string
}

type AwardOpportunityInterestInput struct {
	HomeownerUserID string
	WorkRequestID   string
	InterestID      string
	Title           string
}

type EstimateLineItemInput struct {
	Label       string
	AmountCents int64
}

type CreateEstimateInput struct {
	ContractorUserID   string
	ProjectID          string
	Summary            string
	Notes              string
	DepositAmountCents int64
	LineItems          []EstimateLineItemInput
}

type ChangeOrderLineItemInput struct {
	Label       string
	AmountCents int64
}

type CreateChangeOrderInput struct {
	ContractorUserID string
	ProjectID        string
	Summary          string
	Reason           string
	LineItems        []ChangeOrderLineItemInput
	Now              time.Time
}

type CreateGuestChangeOrderInput struct {
	TokenHash string
	Summary   string
	Reason    string
	LineItems []ChangeOrderLineItemInput
	Now       time.Time
}

type DecideChangeOrderInput struct {
	HomeownerUserID string
	ProjectID       string
	ChangeOrderID   string
	Decision        domain.ChangeOrderStatus
	DecisionNote    string
	Now             time.Time
}

type CreateProjectWarrantyInput struct {
	ContractorUserID string
	ProjectID        string
	Title            string
	Terms            string
	StartsAt         time.Time
	ExpiresAt        *time.Time
	Now              time.Time
}

type CreateGuestProjectWarrantyInput struct {
	TokenHash string
	Title     string
	Terms     string
	StartsAt  time.Time
	ExpiresAt *time.Time
	Now       time.Time
}

type CreateAppointmentInput struct {
	ContractorUserID string
	ProjectID        string
	Title            string
	Notes            string
	StartsAt         time.Time
	EndsAt           time.Time
}

type DecideAppointmentInput struct {
	HomeownerUserID string
	ProjectID       string
	AppointmentID   string
	Decision        domain.AppointmentStatus
	DecisionNote    string
	Now             time.Time
}

type CancelAppointmentInput struct {
	ActorUserID   string
	ActorRole     domain.Role
	ProjectID     string
	AppointmentID string
	Note          string
	Now           time.Time
}

type CreateInvoiceInput struct {
	ContractorUserID string
	ProjectID        string
	Summary          string
	Notes            string
	AmountCents      int64
	DueAt            time.Time
	Allocations      []InvoiceAllocationInput
}

type InvoiceAllocationInput struct {
	SourceType  domain.InvoiceScopeSourceType
	SourceID    string
	AmountCents int64
}

type RecordInvoicePaymentInput struct {
	HomeownerUserID string
	ProjectID       string
	InvoiceID       string
	AmountCents     int64
	Method          string
	Reference       string
	Note            string
}

type PrepareInvoiceCheckoutInput struct {
	HomeownerUserID string
	ProjectID       string
	InvoiceID       string
	Provider        string
	Currency        string
	Now             time.Time
}

type InvoiceCheckoutPreparation struct {
	Attempt      domain.PaymentAttempt
	Invoice      domain.Invoice
	Organization domain.Organization
}

type AttachInvoiceCheckoutSessionInput struct {
	AttemptID         string
	ProviderSessionID string
	CheckoutURL       string
	ExpiresAt         time.Time
	Now               time.Time
}

type ApplyProviderPaymentInput struct {
	Provider          string
	ProviderEventID   string
	EventType         string
	PayloadSHA256     string
	AttemptID         string
	InvoiceID         string
	ProjectID         string
	HomeownerUserID   string
	ProviderPaymentID string
	AmountCents       int64
	Currency          string
	OccurredAt        time.Time
	Now               time.Time
}

type ApplyProviderPaymentResult struct {
	Duplicate bool
	Rejected  bool
	Invoice   *domain.Invoice
}

type CreateProjectMessageInput struct {
	AuthorUserID string
	AuthorRole   domain.Role
	ProjectID    string
	Visibility   domain.MessageVisibility
	Body         string
}

type CreateCompletionClaimInput struct {
	ContractorUserID string
	ProjectID        string
	Summary          string
	Now              time.Time
}

type StartProjectWorkInput struct {
	ContractorUserID string
	ProjectID        string
	Now              time.Time
}

type CreateProjectWorkUpdateInput struct {
	ContractorUserID string
	ProjectID        string
	Kind             domain.ProjectWorkUpdateKind
	Summary          string
	Now              time.Time
}

type CreateCompletionClaimAttachmentInput struct {
	ContractorUserID string
	ProjectID        string
	ClaimID          string
	StorageKey       string
	FileName         string
	ContentType      string
	SizeBytes        int64
	SHA256           string
}

type CreateGuestCompletionClaimAttachmentInput struct {
	TokenHash   string
	ClaimID     string
	StorageKey  string
	FileName    string
	ContentType string
	SizeBytes   int64
	SHA256      string
	Now         time.Time
}

type DecideCompletionClaimInput struct {
	HomeownerUserID string
	ProjectID       string
	ClaimID         string
	Decision        domain.CompletionClaimStatus
	DecisionNote    string
	Now             time.Time
}

type Store interface {
	Ping(context.Context) error
	CreateUser(context.Context, CreateUserInput) (domain.User, error)
	GetUserByID(context.Context, string) (domain.User, error)
	GetUserCredentialsByEmail(context.Context, string) (UserCredentials, error)
	CreateSession(context.Context, CreateSessionInput) error
	GetUserBySessionTokenHash(context.Context, string, time.Time) (domain.User, error)
	DeleteSession(context.Context, string) error
	CreateIntegrationToken(context.Context, CreateIntegrationTokenInput) (domain.IntegrationToken, error)
	GetActiveIntegrationToken(context.Context, string, string) (domain.IntegrationToken, error)
	GetUserByIntegrationTokenHash(context.Context, string, string, time.Time) (domain.User, error)
	RevokeIntegrationTokens(context.Context, string, string, time.Time) error
	CreateProperty(context.Context, CreatePropertyInput) (domain.Property, error)
	ListProperties(context.Context, string) ([]domain.Property, error)
	CreateWorkRequest(context.Context, CreateWorkRequestInput) (domain.WorkRequest, error)
	UpdateWorkRequestVisibility(context.Context, UpdateWorkRequestVisibilityInput) (domain.WorkRequest, error)
	ListWorkRequests(context.Context, string) ([]domain.WorkRequest, error)
	CreateWorkRequestAttachment(context.Context, CreateWorkRequestAttachmentInput) (domain.Attachment, error)
	ListWorkRequestAttachments(context.Context, string, string) ([]domain.Attachment, error)
	GetWorkRequestAttachment(context.Context, string, string, string) (domain.Attachment, error)
	GetWorkRequestAttachmentForContractor(context.Context, string, string, string) (domain.Attachment, error)
	CreateWorkRequestInvite(context.Context, CreateWorkRequestInviteInput) (domain.WorkRequestInvite, error)
	ListWorkRequestInvites(context.Context, string, string) ([]domain.WorkRequestInvite, error)
	RevokeWorkRequestInvite(context.Context, string, string, string, time.Time) (domain.WorkRequestInvite, error)
	GetInviteTask(context.Context, string, time.Time) (domain.InviteTask, error)
	GetWorkRequestAttachmentForInvite(context.Context, string, string, time.Time) (domain.Attachment, error)
	ClaimEmailNotifications(context.Context, time.Time, time.Time, int) ([]domain.EmailNotification, error)
	MarkEmailNotificationSent(context.Context, string, time.Time) error
	MarkEmailNotificationFailed(context.Context, string, string, time.Time, bool) error
	CreateGuestEstimate(context.Context, CreateGuestEstimateInput) (domain.GuestEstimate, error)
	CreateGuestAppointment(context.Context, CreateGuestAppointmentInput) (domain.Appointment, error)
	CancelGuestAppointment(context.Context, CancelGuestAppointmentInput) (domain.Appointment, error)
	CreateGuestProjectMessage(context.Context, CreateGuestProjectMessageInput) (domain.ProjectMessage, error)
	StartGuestProjectWork(context.Context, StartGuestProjectWorkInput) (domain.Project, error)
	CreateGuestProjectWorkUpdate(context.Context, CreateGuestProjectWorkUpdateInput) (domain.ProjectWorkUpdate, error)
	CreateGuestChangeOrder(context.Context, CreateGuestChangeOrderInput) (domain.ChangeOrder, error)
	CreateGuestProjectWarranty(context.Context, CreateGuestProjectWarrantyInput) (domain.ProjectWarranty, error)
	CreateGuestCompletionClaim(context.Context, CreateGuestCompletionClaimInput) (domain.ProjectCompletionClaim, error)
	ListGuestEstimates(context.Context, string, string) ([]domain.GuestEstimate, error)
	DecideGuestEstimate(context.Context, DecideGuestEstimateInput) (domain.GuestEstimateDecision, error)
	RequestGuestProjectClaim(context.Context, RequestGuestProjectClaimInput) (string, error)
	ConfirmGuestProjectClaim(context.Context, ConfirmGuestProjectClaimInput) (domain.GuestProjectClaim, error)
	GetHomeownerDashboard(context.Context, string) (domain.HomeownerDashboard, error)
	CreateOrganization(context.Context, CreateOrganizationInput) (domain.Organization, error)
	ListOrganizations(context.Context, string) ([]domain.Organization, error)
	GetOrganizationForContractor(context.Context, string, string) (domain.Organization, error)
	UpdateOrganizationPaymentAccount(context.Context, UpdateOrganizationPaymentAccountInput) (domain.Organization, error)
	ListServiceProvidersForHomeowner(context.Context, string) ([]domain.Organization, error)
	GetContractorDashboard(context.Context, string) (domain.ContractorDashboard, error)
	CreateOpportunityInterest(context.Context, CreateOpportunityInterestInput) (domain.OpportunityInterest, error)
	ListOpportunityInterests(context.Context, string, string) ([]domain.OpportunityInterest, error)
	AwardOpportunityInterest(context.Context, AwardOpportunityInterestInput) (domain.Project, error)
	ListProjectsForHomeowner(context.Context, string) ([]domain.ProjectWorkspaceItem, error)
	ListProjectsForContractor(context.Context, string) ([]domain.ProjectWorkspaceItem, error)
	GetProjectDetailForHomeowner(context.Context, string, string) (domain.ProjectDetail, error)
	OrganizationPaymentReady(context.Context, string) (bool, error)
	GetProjectDetailForContractor(context.Context, string, string) (domain.ProjectDetail, error)
	CreateEstimate(context.Context, CreateEstimateInput) (domain.Estimate, error)
	ApproveEstimate(context.Context, string, string, string) (domain.Estimate, error)
	RejectEstimate(context.Context, string, string, string) (domain.Estimate, error)
	ListEstimatesForProject(context.Context, string) ([]domain.Estimate, error)
	CreateChangeOrder(context.Context, CreateChangeOrderInput) (domain.ChangeOrder, error)
	DecideChangeOrder(context.Context, DecideChangeOrderInput) (domain.ChangeOrder, error)
	ListChangeOrdersForProject(context.Context, string) ([]domain.ChangeOrder, error)
	CreateProjectWarranty(context.Context, CreateProjectWarrantyInput) (domain.ProjectWarranty, error)
	ListProjectWarranties(context.Context, string) ([]domain.ProjectWarranty, error)
	CreateAppointment(context.Context, CreateAppointmentInput) (domain.Appointment, error)
	DecideAppointment(context.Context, DecideAppointmentInput) (domain.Appointment, error)
	CancelAppointment(context.Context, CancelAppointmentInput) (domain.Appointment, error)
	ListAppointmentsForProject(context.Context, string) ([]domain.Appointment, error)
	CreateInvoice(context.Context, CreateInvoiceInput) (domain.Invoice, error)
	RecordInvoicePayment(context.Context, RecordInvoicePaymentInput) (domain.Invoice, error)
	PrepareInvoiceCheckout(context.Context, PrepareInvoiceCheckoutInput) (InvoiceCheckoutPreparation, error)
	AttachInvoiceCheckoutSession(context.Context, AttachInvoiceCheckoutSessionInput) (domain.PaymentAttempt, error)
	ApplyProviderPayment(context.Context, ApplyProviderPaymentInput) (ApplyProviderPaymentResult, error)
	ListInvoicesForProject(context.Context, string) ([]domain.Invoice, error)
	CreateProjectMessage(context.Context, CreateProjectMessageInput) (domain.ProjectMessage, error)
	StartProjectWork(context.Context, StartProjectWorkInput) (domain.Project, error)
	CreateProjectWorkUpdate(context.Context, CreateProjectWorkUpdateInput) (domain.ProjectWorkUpdate, error)
	ListProjectWorkUpdates(context.Context, string) ([]domain.ProjectWorkUpdate, error)
	CreateCompletionClaim(context.Context, CreateCompletionClaimInput) (domain.ProjectCompletionClaim, error)
	DecideCompletionClaim(context.Context, DecideCompletionClaimInput) (domain.ProjectCompletionClaim, error)
	ListCompletionClaimsForProject(context.Context, string) ([]domain.ProjectCompletionClaim, error)
	CreateCompletionClaimAttachment(context.Context, CreateCompletionClaimAttachmentInput) (domain.Attachment, error)
	CreateGuestCompletionClaimAttachment(context.Context, CreateGuestCompletionClaimAttachmentInput) (domain.Attachment, error)
	ListCompletionClaimAttachments(context.Context, string) ([]domain.Attachment, error)
	GetCompletionClaimAttachmentForHomeowner(context.Context, string, string, string, string) (domain.Attachment, error)
	GetCompletionClaimAttachmentForContractor(context.Context, string, string, string, string) (domain.Attachment, error)
	GetCompletionClaimAttachmentForInvite(context.Context, string, string, string, time.Time) (domain.Attachment, error)
	HomePassportStore
}
