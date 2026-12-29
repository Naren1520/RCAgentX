/** An exact amount for an invoice, always with its decimals: 49900 paise is "₹499.00". */
export function amount(minor: number, currency: string, locale = "en-IN"): string {
  try {
    const format = new Intl.NumberFormat(locale, { style: "currency", currency });
    const digits = format.resolvedOptions().maximumFractionDigits ?? 2;
    return format.format(minor / 10 ** digits);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`;
  }
}

/** A tax rate without needless zeros: 18, 9, 0.25. */
export function rate(percent: number): string {
  return `${Number(percent.toFixed(2))}%`;
}

const day = new Intl.DateTimeFormat("en-IN", { day: "numeric", month: "long", year: "numeric", timeZone: "Asia/Kolkata" });

/** Invoice dates are shown in Indian time, which is what the tax date is. */
export function invoiceDate(iso: string): string {
  return day.format(new Date(iso));
}
