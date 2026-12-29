/** A price held in the currency's smallest unit, such as 49900 paise, as "₹499". */
export function price(minor: number, currency: string, locale?: string): string {
  if (minor === 0) return "Free";
  try {
    const format = new Intl.NumberFormat(locale, { style: "currency", currency });
    const digits = format.resolvedOptions().maximumFractionDigits ?? 2;
    const amount = minor / 10 ** digits;
    // Whole amounts read better without ".00".
    return Number.isInteger(amount)
      ? new Intl.NumberFormat(locale, { style: "currency", currency, maximumFractionDigits: 0 }).format(amount)
      : format.format(amount);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`; // a currency code this browser does not know
  }
}

/** Seconds of calling as whole minutes, rounded up: any part of a minute used counts as used. */
export function minutesUsed(seconds: number): number {
  return Math.ceil(Math.max(0, seconds) / 60);
}

/** How full a meter is, from 0 to 100. A limit of zero is always full. */
export function percent(used: number, limit: number): number {
  if (limit <= 0) return 100;
  return Math.min(100, Math.max(0, Math.round((used / limit) * 100)));
}
