import { api } from "@/shared/api";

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

export async function listInvoices(): Promise<Invoice[]> {
  const { invoices } = await api<{ invoices: Invoice[] }>("/v1/billing/invoices");
  return invoices;
}

export function getInvoice(id: string): Promise<Invoice> {
  return api<Invoice>(`/v1/billing/invoices/${encodeURIComponent(id)}`);
}

export function getBillingProfile(): Promise<BillingProfile> {
  return api<BillingProfile>("/v1/billing/profile");
}

export function saveBillingProfile(profile: BillingProfile): Promise<BillingProfile> {
  return api<BillingProfile>("/v1/billing/profile", { method: "PUT", body: profile });
}
