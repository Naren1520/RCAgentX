import type { Checkout, PaymentProof } from "./api";

const SCRIPT = "https://checkout.razorpay.com/v1/checkout.js";

type RazorpayOptions = {
  key: string;
  subscription_id: string;
  name: string;
  description: string;
  prefill: { email?: string };
  theme: { color: string };
  handler: (response: PaymentProof) => void;
  modal: { ondismiss: () => void };
};

declare global {
  interface Window {
    Razorpay?: new (options: RazorpayOptions) => { open: () => void };
  }
}

let loading: Promise<void> | undefined;

function loadScript(): Promise<void> {
  if (window.Razorpay) return Promise.resolve();
  loading ??= new Promise<void>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = SCRIPT;
    script.async = true;
    script.onload = () => resolve();
    script.onerror = () => {
      loading = undefined; // let the next attempt try again
      script.remove();
      reject(new Error("blocked"));
    };
    document.head.appendChild(script);
  });
  return loading;
}

function isProof(value: unknown): value is PaymentProof {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.razorpay_payment_id === "string" &&
    typeof v.razorpay_subscription_id === "string" &&
    typeof v.razorpay_signature === "string"
  );
}

/**
 * Opens Razorpay's payment window. Card and bank details are typed into
 * Razorpay's own frame and never reach this site. Resolves to the proof of
 * payment, or undefined if the person closed the window without paying.
 * Rejects if the window could not be loaded.
 */
export async function pay(checkout: Checkout, email: string | undefined): Promise<PaymentProof | undefined> {
  await loadScript();
  const Razorpay = window.Razorpay;
  if (!Razorpay) throw new Error("blocked");
  return new Promise((resolve) => {
    new Razorpay({
      key: checkout.key_id,
      subscription_id: checkout.subscription_id,
      name: "RCAgentX",
      description: `${checkout.plan_name} plan, charged every month`,
      prefill: { email },
      theme: { color: "#14261d" },
      handler: (response) => resolve(isProof(response) ? response : undefined),
      modal: { ondismiss: () => resolve(undefined) },
    }).open();
  });
}
