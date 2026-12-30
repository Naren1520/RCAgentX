"use client";

import { Bone, Skeleton } from "@/shared/ui/skeleton";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { messageOf } from "@/shared/api";
import { AppHeader } from "@/features/app-shell/AppHeader";
import { Button, Notice } from "@/shared/ui/controls";
import { getInvoice, type Invoice, type Party } from "./api";
import { amount, invoiceDate, rate } from "./format";
import { stateLabel } from "./states";

function PartyBlock({ title, party }: { title: string; party: Party }) {
  return (
    <div>
      <h2 className="text-sm text-moss">{title}</h2>
      <p className="mt-1 font-semibold">{party.name || party.email}</p>
      {party.name && party.email && <p>{party.email}</p>}
      {party.address && <p className="whitespace-pre-line">{party.address}</p>}
      {party.state_code && <p>{stateLabel(party.state_code)}</p>}
      {party.gstin && <p>GSTIN {party.gstin}</p>}
    </div>
  );
}

function Row({ label, value, strong = false }: { label: string; value: string; strong?: boolean }) {
  return (
    <div className={`flex justify-between gap-6 py-1.5 ${strong ? "border-t border-ink pt-2.5 font-semibold" : ""}`}>
      <dt>{label}</dt>
      <dd className="tabular-nums">{value}</dd>
    </div>
  );
}

/** One invoice, laid out to print on a single page. */
export function InvoiceView() {
  const { id } = useParams<{ id: string }>();
  const [invoice, setInvoice] = useState<Invoice>();
  const [problem, setProblem] = useState<string>();

  useEffect(() => {
    let current = true;
    getInvoice(id)
      .then((found) => current && setInvoice(found))
      .catch((error) => current && setProblem(messageOf(error)));
    return () => {
      current = false;
    };
  }, [id]);

  const taxed = invoice?.kind === "tax_invoice";
  const half = invoice ? rate(invoice.gst_rate_percent / 2) : "";

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader />

      <main className="mx-auto w-full max-w-2xl flex-1 px-4 py-10 print:max-w-none print:p-0">
        <p className="mb-6 text-sm print:hidden">
          <Link href="/app/account" className="font-semibold underline underline-offset-4">
            Back to plan and usage
          </Link>
        </p>
        {problem && <Notice tone="error">{problem}</Notice>}
        {!invoice && !problem && (
          <Skeleton what="the invoice" className="border border-line bg-paper p-6 sm:p-8">
            <div className="flex items-start justify-between gap-4 border-b border-line pb-5">
              <Bone className="h-7 w-32" />
              <div className="w-32">
                <Bone className="h-4 w-full" />
                <Bone className="mt-2 h-4 w-2/3" />
              </div>
            </div>
            {[0, 1, 2, 3].map((i) => (
              <div key={i} className="flex justify-between gap-4 border-b border-line py-3">
                <Bone className={`h-4 ${i % 2 ? "w-1/3" : "w-1/2"}`} />
                <Bone className="h-4 w-16" />
              </div>
            ))}
            <Bone className="mt-5 ml-auto h-6 w-28" />
          </Skeleton>
        )}

        {invoice && (
          <>
            <article className="border border-line bg-paper p-6 text-sm sm:p-8 print:border-0 print:p-0">
              <div className="flex flex-wrap items-start justify-between gap-4 border-b border-ink pb-5">
                <h1 className="text-2xl">{taxed ? "Tax invoice" : "Receipt"}</h1>
                <dl className="text-right">
                  <div>
                    <dt className="inline text-moss">Number </dt>
                    <dd className="inline font-semibold">{invoice.number}</dd>
                  </div>
                  <div>
                    <dt className="inline text-moss">Date </dt>
                    <dd className="inline">{invoiceDate(invoice.issued_at)}</dd>
                  </div>
                </dl>
              </div>

              <div className="mt-5 grid gap-6 sm:grid-cols-2 print:grid-cols-2">
                <PartyBlock title="From" party={invoice.seller} />
                <PartyBlock title="To" party={invoice.buyer} />
              </div>

              <table className="mt-7 w-full border-t border-line text-left">
                <thead>
                  <tr className="border-b border-line text-moss">
                    <th className="py-2 font-normal">For</th>
                    {taxed && invoice.sac && <th className="py-2 font-normal">SAC</th>}
                    <th className="py-2 text-right font-normal">Amount</th>
                  </tr>
                </thead>
                <tbody>
                  <tr className="border-b border-line align-top">
                    <td className="py-3">
                      {invoice.description}
                      {invoice.period_start && invoice.period_end && (
                        <span className="block text-moss">
                          {invoiceDate(invoice.period_start)} to {invoiceDate(invoice.period_end)}
                        </span>
                      )}
                    </td>
                    {taxed && invoice.sac && <td className="py-3">{invoice.sac}</td>}
                    <td className="py-3 text-right tabular-nums">{amount(invoice.taxable_minor, invoice.currency)}</td>
                  </tr>
                </tbody>
              </table>

              <dl className="mt-4 ml-auto w-full max-w-xs">
                {taxed && (
                  <>
                    <Row label="Price before tax" value={amount(invoice.taxable_minor, invoice.currency)} />
                    {invoice.igst_minor > 0 ? (
                      <Row label={`IGST ${rate(invoice.gst_rate_percent)}`} value={amount(invoice.igst_minor, invoice.currency)} />
                    ) : (
                      <>
                        <Row label={`CGST ${half}`} value={amount(invoice.cgst_minor, invoice.currency)} />
                        <Row label={`SGST ${half}`} value={amount(invoice.sgst_minor, invoice.currency)} />
                      </>
                    )}
                  </>
                )}
                <Row label="Total paid" value={amount(invoice.total_minor, invoice.currency)} strong />
              </dl>

              <p className="mt-7 border-t border-line pt-4 text-moss">
                Paid on {invoiceDate(invoice.paid_at)} through Razorpay. Payment reference {invoice.payment_id}.
              </p>
            </article>

            <div className="mt-5 print:hidden">
              <Button onClick={() => window.print()}>Print or save as PDF</Button>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
