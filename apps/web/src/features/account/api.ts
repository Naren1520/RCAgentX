import { api } from "@/shared/api";

export type Plan = {
  id: string;
  name: string;
  description: string;
  price_minor: number; // per month, in the currency's smallest unit
  currency: string;
  max_devices: number;
  voice_minutes_per_month: number;
  max_call_minutes: number;
};

export type Account = {
  plan: Plan;
  usage: { devices: number; voice_seconds: number; period_end: string };
  voice_enabled: boolean;
  voice_seconds_left: number;
  plan_ends_at: string | null;
  /** Set when the person pays for the plan themselves. */
  paid?: { price_minor: number; currency: string; cancelled: boolean; period_end?: string } | null;
  /** Whether plans can be paid for here. */
  payments_enabled: boolean;
  plans: Plan[];
};

/** What Razorpay's payment window needs. Nothing is charged until the person pays in it. */
export type Checkout = {
  key_id: string;
  subscription_id: string;
  plan_name: string;
  description: string;
  price_minor: number;
  currency: string;
};

export type PaymentProof = { razorpay_payment_id: string; razorpay_subscription_id: string; razorpay_signature: string };

export function startCheckout(planId: string): Promise<Checkout> {
  return api<Checkout>("/v1/billing/checkout", { method: "POST", body: { plan_id: planId } });
}

/** Tells the server the payment window reported success. Resolves to whether the plan is active yet. */
export async function confirmPayment(proof: PaymentProof): Promise<boolean> {
  const { active } = await api<{ active: boolean }>("/v1/billing/confirm", { method: "POST", body: proof });
  return active;
}

export function stopRenewing(): Promise<void> {
  return api<void>("/v1/billing/cancel", { method: "POST" });
}

export function getAccount(): Promise<Account> {
  return api<Account>("/v1/account");
}
