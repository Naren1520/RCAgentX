import { api } from "@/shared/api";
import { cursorOf, pageQuery, type Page } from "@/shared/pagination";

export type Party = { name: string; email?: string; address: string; state_code: string; gstin: string };

/** An issued invoice. Amounts are in the currency's smallest unit. */
export type Invoice = {
  id: string;
  number: string;
  kind: "tax_invoice" | "receipt";
  description: string;
  period_start: string | null;
  period_end: string | null;
  currency: string;
  total_minor: number;
  taxable_minor: number;
  cgst_minor: number;
  sgst_minor: number;
  igst_minor: number;
  gst_rate_percent: number;
  sac: string;
  seller: Party;
  buyer: Party;
  payment_id: string;
  paid_at: string;
  issued_at: string;
};

/** What a person wants printed on their invoices. Every field may be empty. */
export type BillingProfile = { name: string; address: string; state_code: string; gstin: string };

const PAGE_SIZE = 20;

/** One page of the person's invoices, newest first. Leave `cursor` out for the first page. */
export async function listInvoices(cursor?: string): Promise<Page<Invoice>> {
  const reply = await api<{ invoices?: Invoice[]; next_cursor?: string | null }>(
    `/v1/billing/invoices${pageQuery(PAGE_SIZE, cursor)}`,
  );
  return { items: reply.invoices ?? [], nextCursor: cursorOf(reply.next_cursor) };
}

export function getInvoice(id: string): Promise<Invoice> {
  return api<Invoice>(`/v1/billing/invoices/${encodeURIComponent(id)}`);
}

export function getBillingProfile(): Promise<BillingProfile> {
  return api<BillingProfile>("/v1/billing/profile");
}

/** Saves the invoice details. `idempotencyKey` makes a repeat of the same request harmless. */
export function saveBillingProfile(profile: BillingProfile, idempotencyKey?: string): Promise<BillingProfile> {
  return api<BillingProfile>("/v1/billing/profile", { method: "PUT", body: profile, idempotencyKey });
}
