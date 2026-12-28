# App

Go monolith for the home maintenance product.

## Current scope

- production-oriented HTTP server
- health and product metadata endpoints
- credentialed CORS and security middleware
- registration, login, logout, HTTP-only sessions, and role-scoped authorization
- homeowner APIs for:
  - property creation and listing
  - work request creation and listing
  - request visibility, contractor-interest review, and homeowner-controlled awards
  - private repair photo and PDF upload/download
  - expiring, revocable guest estimate invitations
  - guest estimate collection, homeowner decisions, and atomic project creation
  - dashboard summary aggregation
- contractor APIs for:
  - organization creation and listing
  - dashboard summary aggregation
  - redacted opportunities and organization-scoped interest (switched off; see below)
- awarded-contractor attachment access with server-side authorization
- shared project workflows for estimates, homeowner-confirmed appointment proposals, explicit change orders, evidence-backed completion sign-off, durable warranties, invoices, payments, and messages
- PostgreSQL migrations for:
  - users
  - sessions
  - organizations
  - organization memberships
  - properties
  - work requests
  - attachments
  - projects
  - activity events

## Run

```bash
cd app
go run ./cmd/server
```

## Environment

- `APP_ADDR`
- `APP_ENV`
- `APP_PUBLIC_URL`
- `APP_WEB_URL`
- `APP_DATABASE_URL`
- `APP_STORE_BACKEND`
- `APP_AUTO_MIGRATE`
- `APP_MIGRATIONS_DIR`
- `APP_UPLOAD_DIR`
- `APP_ALLOWED_ORIGINS`
- `APP_PAYMENTS_PROVIDER` (`disabled` or `stripe`)
- `APP_STRIPE_SECRET_KEY`
- `APP_STRIPE_PUBLISHABLE_KEY` (optional for hosted checkout)
- `APP_STRIPE_WEBHOOK_SECRET`
- `APP_STRIPE_CURRENCY`

PostgreSQL is the standard persistent store. The in-memory store must be selected explicitly and is rejected in production. `APP_UPLOAD_DIR` must point to durable private storage in production; uploaded files are never served as public static assets.

## Postgres dev flow

```bash
cd /path/to/Mycasapro
make run-db
make run-app
```

The example environment file is `app/.env.example`.

## Endpoints

- `GET /healthz`
- `POST /api/v1/webhooks/stripe`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/invoices/{invoiceID}/checkout`
- `GET /api/v1/meta`
- `GET /api/v1/homeowners/{homeownerID}/dashboard`
- `GET /api/v1/homeowners/{homeownerID}/properties`
- `POST /api/v1/homeowners/{homeownerID}/properties`
- `GET /api/v1/homeowners/{homeownerID}/work-requests`
- `POST /api/v1/homeowners/{homeownerID}/work-requests`
- `PATCH /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/visibility`
- `GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/interests`
- `POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/awards`
- `GET|POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/attachments`
- `GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/attachments/{attachmentID}`
- `GET|POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/invites`
- `POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/invites/{inviteID}/revoke`
- `GET /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/guest-estimates`
- `POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/guest-estimates/{estimateID}/approve`
- `POST /api/v1/homeowners/{homeownerID}/work-requests/{workRequestID}/guest-estimates/{estimateID}/reject`
- `GET /api/v1/invites/{token}`
- `POST /api/v1/invites/{token}/estimates`
- `POST /api/v1/invites/{token}/appointments`
- `POST /api/v1/invites/{token}/appointments/{appointmentID}/cancel`
- `POST /api/v1/invites/{token}/messages`
- `POST /api/v1/invites/{token}/project/start`
- `POST /api/v1/invites/{token}/project/work-updates`
- `POST /api/v1/invites/{token}/project/change-orders`
- `POST /api/v1/invites/{token}/project/warranties`
- `POST /api/v1/invites/{token}/completion-claims`
- `POST /api/v1/invites/{token}/completion-claims/{claimID}/attachments`
- `GET /api/v1/invites/{token}/completion-claims/{claimID}/attachments/{attachmentID}`
- `GET /api/v1/invites/{token}/attachments/{attachmentID}`
- `GET /api/v1/contractors/{contractorID}/dashboard`
- `GET /api/v1/contractors/{contractorID}/work-requests/{workRequestID}/attachments/{attachmentID}`
- `GET /api/v1/contractors/{contractorID}/organizations`
- `POST /api/v1/contractors/{contractorID}/organizations`
- `GET /api/v1/contractors/{contractorID}/organizations/{organizationID}/payment-account`
- `POST /api/v1/contractors/{contractorID}/organizations/{organizationID}/payment-account/onboarding`
- `POST /api/v1/contractors/{contractorID}/organizations/{organizationID}/opportunities/{workRequestID}/interest`
- `POST /api/v1/contractors/{contractorID}/invites/{token}/claim` (emails a confirmation link)
- `POST /api/v1/contractors/{contractorID}/claims/confirm`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/appointments`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/appointments/{appointmentID}/approve`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/appointments/{appointmentID}/decline`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/appointments/{appointmentID}/cancel`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/appointments/{appointmentID}/cancel`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/start`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/work-updates`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/change-orders`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/change-orders/{changeOrderID}/approve`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/change-orders/{changeOrderID}/reject`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/completion-claims`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/warranties`
- `POST /api/v1/contractors/{contractorID}/projects/{projectID}/completion-claims/{claimID}/attachments`
- `GET /api/v1/contractors/{contractorID}/projects/{projectID}/completion-claims/{claimID}/attachments/{attachmentID}`
- `GET /api/v1/homeowners/{homeownerID}/projects/{projectID}/completion-claims/{claimID}/attachments/{attachmentID}`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/completion-claims/{claimID}/accept`
- `POST /api/v1/homeowners/{homeownerID}/projects/{projectID}/completion-claims/{claimID}/reject`

Attachment uploads accept up to five files per repair request. Supported formats are JPEG, PNG, WebP, HEIC, and PDF, with a 10 MB limit per file. File bytes are stored under opaque keys with private permissions; access always passes through an authenticated API route. Camera and location metadata is removed from JPEG, PNG, and WebP files on upload, and again when an older file is sent to a guest. HEIC and PDF files are withheld from guests until award.

Invitation tokens contain 256 bits of randomness. Only their SHA-256 hashes are stored. Public invitation responses omit the street address and homeowner identifiers, attachment access remains token-scoped, and request logs redact tokens. Initial estimate links expire after seven days unless revoked earlier. Approval extends only the selected contractor's project link to 90 days and revokes every competing link. Public invitation writes are rate-limited by the client and hashed token; one abused link cannot consume another link's allowance, and status reads remain available.

Approving a guest estimate is transactional: it creates an external contractor record, creates an approved project, copies the accepted line items into the shared project ledger, converts the repair request, rejects competing responses, and revokes competing links. The selected private link remains available so the contractor can see the homeowner's decision without creating an account. To move the project into an account, the contractor confirms through a one-time link sent to the email on the estimate. The private link is revoked when the claim completes.

Approving a project estimate marks the other open or approved estimates `superseded`. New estimates are refused once work starts, and work cannot start without an approved estimate.

Work requests default to `private`. Publishing as `qualified_marketplace`, listing opportunities, and expressing interest are refused with `open_requests_disabled` until credentials can be checked. Only a homeowner award can create a project and grant the selected organization access to the full property and request files.

Creating an appointment produces a proposal, not a confirmed visit. Only the homeowner can approve or decline that proposal. Approval moves eligible projects to `scheduled`. Either party may cancel an active proposal or confirmed visit, with the reason and time preserved separately from the original confirmation. A project returns to `approved` when its last future confirmed visit is cancelled, making the need for a replacement time explicit.

An approved or scheduled project must be explicitly started by its contractor before completion can be submitted. Starting is idempotent, preserves the original `started_at` timestamp, and works for both signed-in contractors and the selected no-account invitation. Draft, review, terminal, and competing guest projects cannot be started.

An active contractor can add `progress` updates, move an `in_progress` project to `blocked` with a reason, and move a blocked project back to `in_progress` with a `resumed` update. Updates are immutable project records, are available through both selected guest links and signed-in workspaces, and appear in the shared timeline. A blocked project cannot submit completed work.

After an estimate is approved, the selected contractor can propose added scope as a change order from the signed-in workspace or private project link. Every proposal requires a reason and positive line items. Only the homeowner may approve or reject it, rejection requires a note, only one proposal may remain pending per project, and a pending change order blocks final completion. Decisions do not silently resume blocked work or overwrite the original estimate.

Invoice creation requires explicit allocations to an approved estimate or approved change order. Allocations must sum to the invoice amount, each source cannot be billed beyond its approved value, and all project invoices together cannot exceed total approved scope. The allocation rows are returned with every invoice so both parties can see exactly which approval authorized the charge. Upgrade migrations preserve older invoices as legacy allocations and include their totals in the project-wide limit.

Manual payment records are explicitly marked with `source=manual`, require a supported method, and may include a receipt, transfer, or check reference. They update the shared invoice balance but are not represented as provider-verified money movement. Provider-confirmed payments use `source=stripe` and an immutable provider payment identifier.

Stripe Connect onboarding is available only when the provider and both server-side secrets are configured. The API creates Express connected accounts with stable idempotency keys, keeps provider account IDs out of JSON responses, refreshes capability state from Stripe, and prevents an organization from being rebound to a different account. The dashboard uses Stripe-hosted onboarding, so MyCasaPro never collects payout bank or identity data.

Hosted checkout is created only for the exact outstanding invoice balance and routes the payment to the invoice contractor's ready connected account. A browser redirect never settles an invoice. `POST /api/v1/webhooks/stripe` verifies the Stripe signature before processing `payment_intent.succeeded`, binds the event to the stored attempt metadata, checks the amount and currency against the locked invoice balance, and atomically records the payment, closes the attempt, and marks the invoice paid. Provider event IDs and payment IDs are unique, so delivery retries and replay attempts cannot duplicate settlement. Manual receipt entry is rejected while a provider attempt is active; an expired hosted session is canceled before a new attempt is created. Configure the live Stripe webhook destination as `https://YOUR-MYCASAPRO-HOST/api/v1/webhooks/stripe` and subscribe to `payment_intent.succeeded`.

Contractors submit finished work as a completion claim. The selected guest contractor can submit through the approved invitation without an account, while a signed-in contractor may also attach up to five private photos or PDFs. The project enters `completion_review` until the homeowner accepts or requests follow-up. Evidence is attached to that specific claim and cannot be changed after the decision. Acceptance completes the project; rejection returns it to `in_progress`. Every submission and decision remains in the shared timeline, and a pending claim cannot be duplicated or decided twice.

Only a completed project can receive a warranty record. The awarded contractor may issue one from the signed-in project workspace or the selected private invitation. Every record preserves the coverage title, terms, start date, optional expiration, contractor organization, and creation time. It is returned with project detail and the private task view and is represented by a `warranty_issued` timeline event.
