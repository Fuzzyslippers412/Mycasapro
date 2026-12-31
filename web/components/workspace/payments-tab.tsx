"use client";

import { FormEvent } from "react";
import { EmptyState } from "@/components/empty-state";
import { Panel } from "@/components/panel";
import type { ProjectDetail } from "@/lib/types";
import {
  ApprovedInvoiceSource,
  formatMoney,
  formatTimestamp,
  WorkspaceRole,
} from "./helpers";

type PaymentsTabProps = {
  role: WorkspaceRole;
  project: ProjectDetail;
  outstandingBalance: number;
  remainingApprovedScope: number;
  invoiceSources: ApprovedInvoiceSource[];
  savingInvoice: boolean;
  payingInvoiceID: string | null;
  payingOnlineInvoiceID: string | null;
  onCreateInvoice: (event: FormEvent<HTMLFormElement>) => void;
  onRecordInvoicePayment: (event: FormEvent<HTMLFormElement>, invoiceID: string) => void;
  onOnlineInvoicePayment: (invoiceID: string) => void;
};

export function PaymentsTab({
  role,
  project,
  outstandingBalance,
  remainingApprovedScope,
  invoiceSources,
  savingInvoice,
  payingInvoiceID,
  payingOnlineInvoiceID,
  onCreateInvoice,
  onRecordInvoicePayment,
  onOnlineInvoicePayment,
}: PaymentsTabProps) {
  return (
    <div className="workspace-tabpanel">
      <section className="feature-grid two-up">
        <Panel title="Invoices and payments" description="A readable money trail for every bill, deposit, and payment.">
          {project.invoices.length === 0 ? (
            <EmptyState
              title="No invoices yet"
              body={
                role === "contractor"
                  ? "Create the first invoice once scope is approved or a deposit is needed."
                  : "Invoices will show up here with due dates, balances, and payment history."
              }
            />
          ) : (
            <div className="card-list">
              {project.invoices.map((invoice) => (
                <article className="mini-card" key={invoice.id}>
                  <div className="mini-card-topline">
                    <h3>{invoice.summary}</h3>
                    <span className={`status-pill status-${invoice.status}`}>{invoice.status.replaceAll("_", " ")}</span>
                  </div>
                  <div className="invoice-amount-row">
                    <div>
                      <p className="ledger-label">Invoice total</p>
                      <p className="ledger-value">{formatMoney(invoice.amount_cents)}</p>
                    </div>
                    <div>
                      <p className="ledger-label">Outstanding</p>
                      <p className="ledger-value">{formatMoney(invoice.outstanding_amount_cents)}</p>
                    </div>
                  </div>
                  <p>Due {formatTimestamp(invoice.due_at)}</p>
                  {invoice.notes ? <p>{invoice.notes}</p> : null}
                  {(invoice.allocations || []).length > 0 ? (
                    <div className="payment-list">
                      {invoice.allocations.map((allocation) => (
                        <article className="payment-item" key={allocation.id}>
                          <div className="payment-item-topline">
                            <strong>{allocation.source_label}</strong>
                            <span>{formatMoney(allocation.amount_cents)}</span>
                          </div>
                          <p className="metric-caption">
                            {allocation.source_type === "legacy"
                              ? "Recorded before scope allocation tracking"
                              : `Approved ${allocation.source_type === "estimate" ? "estimate" : "change order"}`}
                          </p>
                        </article>
                      ))}
                    </div>
                  ) : null}
                  {invoice.payments.length > 0 ? (
                    <div className="payment-list">
                      {invoice.payments.map((payment) => (
                        <article className="payment-item" key={payment.id}>
                          <div className="payment-item-topline">
                            <strong>{formatMoney(payment.amount_cents)}</strong>
                            <span>{formatTimestamp(payment.paid_at)}</span>
                          </div>
                          <p className="metric-caption">
                            {payment.source === "stripe"
                              ? "Paid online, confirmed by Stripe"
                              : `Recorded by homeowner, ${payment.method.replaceAll("_", " ")}`}
                            {payment.reference ? `, Ref ${payment.reference}` : ""}
                          </p>
                          {payment.note ? <p>{payment.note}</p> : null}
                        </article>
                      ))}
                    </div>
                  ) : (
                    <p className="metric-caption">No payments recorded yet.</p>
                  )}

                  {role === "homeowner" && invoice.outstanding_amount_cents > 0 ? (
                    <div className="invoice-payment-actions">
                      {project.online_payment_ready ? (
                        <div className="online-payment-action">
                          <button
                            className="button button-primary"
                            type="button"
                            disabled={payingOnlineInvoiceID === invoice.id}
                            onClick={() => onOnlineInvoicePayment(invoice.id)}
                          >
                            {payingOnlineInvoiceID === invoice.id
                              ? "Opening secure checkout..."
                              : `Pay ${formatMoney(invoice.outstanding_amount_cents)} securely online`}
                          </button>
                          <p className="metric-caption">Checkout collects the exact open balance. The invoice changes only after the signed provider confirmation arrives.</p>
                        </div>
                      ) : null}
                      <details className="external-payment-entry">
                        <summary>Record a payment made elsewhere</summary>
                        <form className="stack-form compact-form" onSubmit={(event) => onRecordInvoicePayment(event, invoice.id)}>
                          <div className="compact-grid">
                            <label className="field">
                              <span>Amount paid</span>
                              <input
                                name="amount"
                                inputMode="decimal"
                                defaultValue={(invoice.outstanding_amount_cents / 100).toFixed(2)}
                                required
                              />
                            </label>
                            <label className="field">
                              <span>Payment method</span>
                              <select name="method" defaultValue="bank_transfer" required>
                                <option value="bank_transfer">Bank transfer</option>
                                <option value="card">Card paid outside MyCasaPro</option>
                                <option value="check">Check</option>
                                <option value="cash">Cash</option>
                                <option value="other">Other</option>
                              </select>
                            </label>
                          </div>
                          <label className="field">
                            <span>Payment reference <em>Optional</em></span>
                            <input name="reference" maxLength={200} placeholder="Receipt, check, or transfer reference" />
                          </label>
                          <label className="field">
                            <span>Payment note <em>Optional</em></span>
                            <input name="note" maxLength={2000} placeholder="Optional note for this payment" />
                          </label>
                          <button className="button button-secondary" type="submit" disabled={payingInvoiceID === invoice.id}>
                            {payingInvoiceID === invoice.id ? "Recording payment..." : "Record external payment"}
                          </button>
                          <p className="metric-caption">This records money paid outside MyCasaPro. It does not move funds.</p>
                        </form>
                      </details>
                    </div>
                  ) : null}
                </article>
              ))}
            </div>
          )}
        </Panel>

        {role === "contractor" ? (
          <Panel title="Create invoice" description="Every billed dollar must map to scope the homeowner already approved.">
            {remainingApprovedScope > 0 ? (
              <form className="stack-form" onSubmit={onCreateInvoice}>
                <label className="field">
                  <span>Invoice summary</span>
                  <input name="summary" placeholder="Invoice summary" required />
                </label>
                <label className="field">
                  <span>Due date</span>
                  <input name="due_at" type="datetime-local" required />
                </label>
                <div className="card-list">
                  {invoiceSources
                    .filter((source) => source.remainingCents > 0)
                    .map((source) => (
                      <label className="mini-card" key={`${source.type}:${source.id}`}>
                        <strong>{source.label}</strong>
                        <span className="metric-caption">
                          {formatMoney(source.remainingCents)} remains from this approved {source.type === "estimate" ? "estimate" : "change order"}
                        </span>
                        <input name={`allocation:${source.type}:${source.id}`} inputMode="decimal" placeholder="Amount to bill ($)" />
                      </label>
                    ))}
                </div>
                <label className="field">
                  <span>Invoice notes <em>Optional</em></span>
                  <textarea name="notes" rows={4} placeholder="Payment instructions or scope notes" />
                </label>
                <button className="button button-primary" type="submit" disabled={savingInvoice}>
                  {savingInvoice ? "Sending invoice..." : "Send scope-linked invoice"}
                </button>
              </form>
            ) : (
              <EmptyState title="Approved scope fully invoiced" body="A new invoice requires newly approved scope or a homeowner-approved change order." />
            )}
          </Panel>
        ) : (
          <Panel title="Payment clarity" description="Homeowners always see what is due, what is paid, and what changed.">
            {project.invoices.some((invoice) => invoice.outstanding_amount_cents > 0) ? (
              <div className="card-list">
                <article className="mini-card">
                  <h3>Open balance on the project</h3>
                  <p>{formatMoney(outstandingBalance)} is still open across your current invoices.</p>
                  <p>Recording a payment does not move money. The contractor sees it as recorded by you.</p>
                </article>
              </div>
            ) : (
              <EmptyState
                title="No money due right now"
                body="When the contractor sends a bill, this panel turns into a simple payment record instead of a back-and-forth text thread."
              />
            )}
          </Panel>
        )}
      </section>
    </div>
  );
}
