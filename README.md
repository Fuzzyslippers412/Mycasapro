# MyCasaPro

MyCasaPro gives homeowners and contractors one clear record for repair work—from the first issue through estimates, scheduling, invoices, and payment history.

## What works today

### Homeowners

- secure account registration and sign-in
- private property records
- repair requests with photos and PDFs
- private repair requests, shared only through invitations the homeowner sends
- review and award controls; only the chosen company receives the exact address and files
- expiring, revocable links for contractors who are not registered
- phone-ready text invitations that open the homeowner's messaging app with the private job link prepared
- email delivery for private contractor invitations, with retry and delivery status
- guest estimate review with line-item pricing, approval, and one-step project creation
- shared project timelines, messages, homeowner-confirmed visit proposals, explicit work-start records, progress and blocker updates, homeowner-approved change orders, evidence-backed completion sign-off, durable warranty records, invoices, and payments

### Contractors

- contractor accounts and organizations
- contractor interest followed by homeowner-controlled project awards
- estimate, scheduling, work-start, progress, blocker recovery, change-order, completion handoff, warranty, message, and invoice workflows
- Stripe Connect code, off by default and not ready for live use: onboarding, exact-balance hosted checkout, and signed-webhook settlement with replay protection
- no-account estimate submission through a private homeowner invitation
- decision status through the same private link, without requiring an account
- no-account project messages, visit proposals, cancellation, and rescheduling after the homeowner awards the job
- no-account completion handoff with private photo and PDF evidence through the same private link
- no-account warranty recording after homeowner acceptance through the selected contractor link
- no-account progress reporting and blocker recovery through the selected contractor link
- no-account change-order proposals through the selected contractor link, with homeowner approval required before final completion
- optional contractor account claim after approval, confirmed through the email on the estimate, preserving the accepted project and estimate
- automatically refreshed dashboards and project records so decisions and messages appear without reloading the page

## Technology

- Next.js 16 and React 19
- Go HTTP API
- PostgreSQL 16
- HTTP-only sessions and role-scoped authorization
- private, API-authorized attachment storage

## Run locally

### Personal installation

MyCasaPro can run as a private appliance on a macOS, Linux, or Windows computer. It binds only to `127.0.0.1`, stores its database and uploads in durable Docker volumes, and exposes one local web address.

macOS or Linux:

```bash
curl -fsSL https://www.mycasapro.com/install.sh | sh
```

Windows PowerShell:

```powershell
irm https://www.mycasapro.com/install.ps1 | iex
```

Docker Desktop or Docker Engine with Compose is required. After setup, run `mycasapro` to start or open the app. Use `mycasapro help` for status, logs, upgrades, backup, restore, and uninstall commands.

### Source development

Requirements: Go 1.25+, Node.js 22+, npm, and Docker for PostgreSQL.

```bash
git clone https://github.com/Fuzzyslippers412/Mycasapro.git
cd Mycasapro
make setup
make run-db
```

In a second terminal:

```bash
make run-app
```

In a third terminal:

```bash
make run-web
```

Open `http://localhost:3000`.

For a temporary development run without PostgreSQL:

```bash
make run-app-memory
make run-web
```

The memory backend is blocked when `APP_ENV=production`.

### Public contractor links without a server (Cloudflare tunnel)

If you want a contractor to open a private invite link from their phone, you can run a public tunnel from your local machine.

Requirements:

- internet connection
- `cloudflared` installed

macOS install:

```bash
brew install cloudflare/cloudflare/cloudflared
```

Start a public tunnel and local stack:

```bash
make tunnel-up
```

Stop it:

```bash
make tunnel-down
```

`make tunnel-up` rewrites runtime URLs so invitation links use the public tunnel hostname instead of `127.0.0.1`.

## Deploy publicly

The production package runs the web app, API, PostgreSQL, private uploads, SMTP delivery, and automatic HTTPS on one Linux server:

```bash
cd infra/production
cp .env.example .env
# Configure the domain, database password, and SMTP provider in .env.
./deploy.sh
```

See `infra/production/README.md` for DNS, sizing, backups, upgrades, and operational limits.

## Verify

```bash
make verify
```

Run the complete PostgreSQL appliance workflow against the current source tree:

```bash
MYCASAPRO_SMOKE_BUILD=1 sh infra/smoke-test.sh
```

## Repository

- `app/` — Go API, domain logic, persistence, private file storage, and SQL migrations
- `cli/` — cross-platform local appliance lifecycle, diagnostics, and backups
- `web/` — homeowner, contractor, and no-account estimate interfaces
- `infra/` — PostgreSQL and complete local Docker appliance definitions
- `infra/production/` — hardened single-server deployment, HTTPS proxy, and backup tooling
- `docs/` — active product, design, build, and deployment decisions

## Invitation security

Contractor share links use 256-bit random tokens. Only SHA-256 token hashes are stored. Before award, public task views omit the street address, home name, homeowner identifiers, and original file names; location data is removed from photos, and HEIC and PDF files are held back; attachment access remains token-scoped, and request logs redact tokens. Estimate invitations expire after seven days unless revoked earlier. Approving a guest estimate creates the project and approved scope atomically, extends only the selected contractor's project link for 90 days, and revokes competing links. The selected contractor can later add that project to an account. MyCasaPro emails a one-time link to the address on the estimate, the same account must open it within 24 hours, and the private project link then stops working. An installation without email cannot offer this, so the contractor keeps using the private link. Email invitations are committed to a database outbox with the link, then delivered asynchronously with bounded retries so a temporary mail-provider outage cannot lose the invitation.

Open requests to contractor accounts are switched off in the API until trade, service area, and credentials can be checked. Contractors cannot assign work to themselves. The homeowner award is the only operation that creates a project, releases the exact address and request attachments to the selected organization, and closes competing interests.

Contractors propose visit windows from the shared project. A proposal does not become a scheduled visit until the homeowner confirms it. Either side can cancel a confirmed visit with a recorded reason, after which the contractor can propose a replacement time. The selected guest contractor can also exchange shared project messages through the private link without creating an account. Decisions, messages, and cancellations remain with the project, and only confirmed future visits count as scheduled work on the homeowner dashboard.

After scope approval, the contractor explicitly starts the job from either the signed-in workspace or the selected private link. That transition records the first start time, moves the project to `in_progress`, and appears in the shared timeline. Completion cannot be submitted before work has been started.

While work is active, signed-in and no-account contractors can post progress, report a blocker, and resume after documenting the resolution. Blocking moves the project to `blocked` and prevents a completion handoff until it is explicitly resumed. Every update is durable and visible in the homeowner and contractor timeline.

If hidden conditions add work after scope approval, the selected contractor must submit a structured change order with a reason and positive line items. The homeowner approves or rejects it from the project record, only one proposal may be pending at a time, and final completion is blocked until the decision is recorded. The original approved estimate is never overwritten; approved changes remain separate, auditable additions to the project value.

Invoices cannot be entered as unexplained totals. The contractor allocates every billed dollar to the approved estimate or an approved change order, and cumulative invoices cannot exceed either the selected source or the project's total approved scope. The shared ledger shows those allocations beside each invoice. Existing pre-allocation invoices are retained as legacy billing records during upgrades and still count against the overall approved value.

When provider checkout is disabled, the homeowner can record an external payment as a receipt entry. The entry requires a payment method and can retain a bank, check, card, cash, or other receipt reference. The interface states that this action records money moved elsewhere; it does not claim that MyCasaPro transferred funds or provider-verified the payment.

Keep Stripe disabled for live use until late payments, refunds, and disputes are handled. For testing, an installation may set `APP_PAYMENTS_PROVIDER=stripe` with a Stripe secret key and webhook signing secret. Contractors can create or resume Stripe-hosted Connect onboarding from their dashboard. MyCasaPro stores only the connected-account identifier and capability state; bank and identity details remain with Stripe, secret keys never enter the browser, retries reuse stable idempotency keys, and an organization cannot be silently relinked to a different provider account.

After a contractor is payment-ready, a homeowner can open Stripe-hosted checkout for exactly the invoice's current outstanding balance. Checkout sends funds to the selected contractor's connected account. The browser return URL is informational only: an invoice becomes paid only after `/api/v1/webhooks/stripe` verifies Stripe's signature, matches immutable attempt metadata, confirms the exact amount and currency, and records the provider payment identifier in one database transaction. Duplicate events and duplicate payment identifiers cannot create a second receipt. Manual receipt entry is blocked while an online checkout is active so two payment paths cannot race against one balance. Configure Stripe to send `payment_intent.succeeded` to `https://YOUR-MYCASAPRO-HOST/api/v1/webhooks/stripe`; the endpoint must be publicly reachable for live settlement.

Contractors can submit finished work for homeowner review. A selected guest contractor can send the handoff and attach up to five private photos or PDFs through the same private invitation without creating an account. Signed-in contractors use the same evidence rules. The homeowner may inspect the record, accept the handoff, or return it with a specific follow-up note. Evidence is immutable after a decision. Only acceptance marks the project completed; rejected and resubmitted handoffs remain visible in the durable project history.

After acceptance, the awarded contractor can record promised labor, material, or manufacturer coverage from either the signed-in workspace or the selected private link. Each warranty keeps its coverage terms, start date, optional expiration, issuing contractor organization, and creation time with the completed project. Warranty records appear in the shared workspace and timeline so a later service request can be checked against the promise that was actually made.

Authentication routes are protected with per-client rate limits (`/auth/login` and `/auth/register`). Public invitation mutations are separately limited per client and private token, while read-only status checks remain available. Limits recognize Cloudflare's connecting-client header, retain a bounded in-memory key set, and return `Retry-After` when blocked. Responses and server logs include request IDs for faster production troubleshooting.

## Production status

The local appliance provides a complete private workflow without a hosted dependency. The repository also includes a real single-server public deployment baseline. A broader public launch still requires external monitoring, rehearsed off-server backups, managed/object storage for horizontal scaling, email-domain authentication, abuse controls, and live payment-provider acceptance testing. See `docs/github-and-production-deployment.md` and `docs/mycasapro-premium-home-and-pro-plan.md`.
