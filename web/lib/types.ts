export type User = {
  id: string;
  email: string;
  display_name: string;
  role: "homeowner" | "contractor" | "contractor_admin" | "crew_member" | "platform_admin";
  created_at: string;
};

export type Property = {
  id: string;
  homeowner_user_id: string;
  label: string;
  address_line_1: string;
  address_line_2?: string;
  city: string;
  region: string;
  postal_code: string;
  country_code: string;
  created_at: string;
};

export type WorkRequest = {
  id: string;
  property_id: string;
  requested_by_user_id: string;
  title: string;
  category: string;
  area: string;
  urgency: string;
  description: string;
  preferred_timing?: string;
  status: string;
  visibility: "private" | "invite_only" | "qualified_marketplace" | "awarded" | "closed";
  attachments: Attachment[];
  guest_estimate_count: number;
  interest_count: number;
  created_at: string;
};

export type OpportunityInterest = {
  id: string;
  work_request_id: string;
  contractor_org_id: string;
  organization_name: string;
  message?: string;
  status: "interested" | "awarded" | "lost" | "withdrawn";
  created_at: string;
  updated_at: string;
};

export type Attachment = {
  id: string;
  work_request_id?: string;
  project_id?: string;
  completion_claim_id?: string;
  uploaded_by_user_id?: string;
  file_name: string;
  content_type: string;
  size_bytes: number;
  sha256: string;
  created_at: string;
  content_path?: string;
};

export type WorkRequestInvite = {
  id: string;
  work_request_id: string;
  homeowner_user_id: string;
  recipient_name?: string;
  recipient_email?: string;
  delivery_status: "link_created" | "queued" | "processing" | "sent" | "failed" | "canceled";
  expires_at: string;
  revoked_at?: string;
  created_at: string;
};

export type GuestEstimateLineItem = {
  id: string;
  guest_estimate_id: string;
  label: string;
  amount_cents: number;
  position: number;
};

export type GuestEstimate = {
  id: string;
  invite_id: string;
  work_request_id: string;
  contractor_name: string;
  business_name?: string;
  email: string;
  summary: string;
  notes?: string;
  available_timing?: string;
  total_amount_cents: number;
  status: "submitted" | "approved" | "rejected";
  decision_note?: string;
  awarded_project_id?: string;
  line_items: GuestEstimateLineItem[];
  created_at: string;
  decided_at?: string;
};

export type PublicInviteTask = {
  invite: Pick<WorkRequestInvite, "expires_at" | "created_at"> & Partial<Pick<WorkRequestInvite, "id">>;
  property: Pick<Property, "city" | "region" | "country_code"> &
    Partial<Pick<Property, "label" | "address_line_1" | "address_line_2" | "postal_code">>;
  work_request: Pick<
    WorkRequest,
    "title" | "category" | "area" | "urgency" | "description" | "preferred_timing" | "status" | "created_at"
  > &
    Partial<Pick<WorkRequest, "id">> & { attachments: Attachment[]; withheld_file_count?: number };
  response?: GuestEstimate;
  project?: Project;
  appointments?: Appointment[];
  messages?: Array<Pick<ProjectMessage, "id" | "author_role" | "author_label" | "body" | "created_at">>;
  work_updates?: Array<Pick<ProjectWorkUpdate, "id" | "kind" | "summary" | "created_at">>;
  change_orders?: Array<
    Pick<ChangeOrder, "id" | "summary" | "reason" | "total_delta_cents" | "status" | "decision_note" | "created_at" | "updated_at" | "decided_at"> & {
      line_items: Array<Pick<ChangeOrderLineItem, "id" | "label" | "amount_cents" | "position">>;
    }
  >;
  warranties?: Array<Pick<ProjectWarranty, "id" | "title" | "terms" | "starts_at" | "expires_at" | "created_at">>;
  completion_claims?: Array<
    Pick<ProjectCompletionClaim, "id" | "summary" | "status" | "decision_note" | "created_at" | "updated_at" | "decided_at"> & {
      evidence_count: number;
      attachments: Array<Pick<Attachment, "id" | "file_name" | "content_type" | "size_bytes" | "sha256" | "created_at"> & { content_path: string }>;
    }
  >;
};

export type DashboardUpcomingVisit = {
  appointment_id: string;
  project_id: string;
  property_id: string;
  project_title: string;
  title: string;
  starts_at: string;
  ends_at: string;
};

export type DashboardOpenInvoice = {
  invoice_id: string;
  project_id: string;
  property_id: string;
  project_title: string;
  summary: string;
  outstanding_amount_cents: number;
  due_at: string;
};

export type DashboardPendingApproval = {
  kind: string;
  property_id: string;
  project_id?: string;
  work_request_id?: string;
  title: string;
};

export type HomeownerDashboard = {
  homeowner_user_id: string;
  summary: {
    property_count: number;
    open_repair_count: number;
    pending_approval_count: number;
    scheduled_visit_count: number;
    active_project_count: number;
    completed_project_count: number;
    outstanding_invoice_count: number;
    outstanding_amount_cents?: number;
    requests_by_status: Record<string, number>;
  };
  properties: Property[];
  work_requests: WorkRequest[];
  active_projects: ProjectWorkspaceItem[];
  project_history: ProjectWorkspaceItem[];
  upcoming_visits?: DashboardUpcomingVisit[];
  open_invoices?: DashboardOpenInvoice[];
  pending_approvals?: DashboardPendingApproval[];
};

export type Organization = {
  id: string;
  name: string;
  kind: string;
  payment_provider?: string;
  payment_details_submitted: boolean;
  payment_charges_enabled: boolean;
  payment_payouts_enabled: boolean;
  payment_ready: boolean;
  payment_account_updated_at?: string;
  created_at: string;
};

export type Project = {
  id: string;
  property_id: string;
  work_request_id: string;
  contractor_org_id: string;
  title: string;
  status: string;
  created_at: string;
  started_at?: string;
};

export type ProjectWorkspaceItem = {
  project: Project;
  property: Property;
  work_request?: WorkRequest;
  contractor_name?: string;
  contractor_email?: string;
};

export type ProjectWorkUpdate = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  kind: "progress" | "blocked" | "resumed";
  summary: string;
  created_at: string;
};

export type EstimateLineItem = {
  id: string;
  label: string;
  amount_cents: number;
  position: number;
};

export type Estimate = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  summary: string;
  notes?: string;
  deposit_amount_cents: number;
  total_amount_cents: number;
  status: string;
  line_items: EstimateLineItem[];
  created_at: string;
  updated_at: string;
  sent_at?: string;
  decided_at?: string;
};

export type ChangeOrderLineItem = {
  id: string;
  change_order_id: string;
  label: string;
  amount_cents: number;
  position: number;
};

export type ChangeOrder = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  summary: string;
  reason: string;
  total_delta_cents: number;
  status: "proposed" | "approved" | "rejected";
  decision_note?: string;
  line_items: ChangeOrderLineItem[];
  created_at: string;
  updated_at: string;
  decided_at?: string;
};

export type Appointment = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  title: string;
  notes?: string;
  starts_at: string;
  ends_at: string;
  status: string;
  decision_note?: string;
  cancellation_note?: string;
  created_at: string;
  updated_at: string;
  decided_at?: string;
  cancelled_at?: string;
};

export type Payment = {
  id: string;
  invoice_id: string;
  payer_user_id: string;
  amount_cents: number;
  source: "manual" | "stripe";
  method: "cash" | "check" | "bank_transfer" | "card" | "other";
  reference?: string;
  provider_payment_id?: string;
  note?: string;
  paid_at: string;
  created_at: string;
};

export type PaymentAttempt = {
  id: string;
  invoice_id: string;
  project_id: string;
  homeowner_user_id: string;
  contractor_org_id: string;
  provider: "stripe";
  amount_cents: number;
  currency: string;
  status: "pending" | "succeeded" | "failed" | "canceled";
  checkout_url?: string;
  checkout_expires_at?: string;
  created_at: string;
  updated_at: string;
};

export type InvoiceAllocation = {
  id: string;
  invoice_id: string;
  source_type: "estimate" | "change_order" | "legacy";
  source_id: string;
  source_label: string;
  amount_cents: number;
};

export type Invoice = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  summary: string;
  notes?: string;
  amount_cents: number;
  amount_paid_cents: number;
  outstanding_amount_cents: number;
  status: string;
  due_at: string;
  allocations: InvoiceAllocation[];
  payments: Payment[];
  created_at: string;
  updated_at: string;
  issued_at: string;
  paid_at?: string;
};

export type ProjectMessage = {
  id: string;
  project_id: string;
  author_user_id?: string;
  author_label?: string;
  author_role: string;
  visibility: string;
  body: string;
  created_at: string;
};

export type ProjectCompletionClaim = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  summary: string;
  status: "submitted" | "accepted" | "rejected";
  decision_note?: string;
  created_at: string;
  updated_at: string;
  decided_at?: string;
  attachments: Attachment[];
};

export type ProjectWarranty = {
  id: string;
  project_id: string;
  contractor_org_id: string;
  title: string;
  terms: string;
  starts_at: string;
  expires_at?: string;
  created_at: string;
};

export type ContractorDashboard = {
  contractor_user_id: string;
  summary: {
    organization_count: number;
    available_request_count: number;
    active_project_count: number;
    completed_project_count: number;
    pending_quote_count: number;
  };
  organizations: Organization[];
  available_requests: Array<{
    work_request: WorkRequest;
    property: Pick<Property, "label" | "city" | "region" | "country_code">;
    interests: OpportunityInterest[];
  }>;
  active_projects: ProjectWorkspaceItem[];
  project_history: ProjectWorkspaceItem[];
};

export type ProjectDetail = {
  viewer_role: string;
  item: ProjectWorkspaceItem;
  estimates: Estimate[];
  appointments: Appointment[];
  invoices: Invoice[];
  messages: ProjectMessage[];
  completion_claims: ProjectCompletionClaim[];
  online_payment_ready: boolean;
  work_updates: ProjectWorkUpdate[];
  change_orders: ChangeOrder[];
  warranties: ProjectWarranty[];
  timeline: Array<{
    id: string;
    event_type: string;
    title: string;
    description: string;
    created_at: string;
  }>;
};

export type HomeSpace = {
  id: string;
  property_id: string;
  name: string;
  floor_or_zone?: string;
  notes?: string;
  created_at: string;
};

export type HomeAsset = {
  id: string;
  property_id: string;
  space_id?: string;
  name: string;
  category: string;
  manufacturer?: string;
  model_number?: string;
  serial_number?: string;
  installed_on?: string;
  warranty_expires_on?: string;
  notes?: string;
  created_at: string;
};

export type HomeDocument = {
  id: string;
  property_id: string;
  asset_id?: string;
  title: string;
  doc_type: "manual" | "warranty" | "receipt" | "permit" | "inspection" | "other" | string;
  file_name: string;
  content_type: string;
  size_bytes: number;
  created_at: string;
  content_path?: string;
};

export type HomeTeamMember = {
  id: string;
  property_id: string;
  contractor_org_id?: string;
  display_name: string;
  trade?: string;
  phone?: string;
  email?: string;
  notes?: string;
  last_project_id?: string;
  created_at: string;
};

export type HomePassport = {
  property: Property;
  spaces: HomeSpace[];
  assets: HomeAsset[];
  documents: HomeDocument[];
  team_members: HomeTeamMember[];
};
