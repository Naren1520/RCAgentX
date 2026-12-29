"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { messageOf } from "@/shared/api";
import { Notice } from "@/shared/ui/controls";
import { listInvoices, type Invoice } from "./api";
import { amount, invoiceDate } from "./format";

/** The person's invoices, newest first. Shows nothing until there is at least one. */
export function InvoiceList({ refreshKey }: { refreshKey: unknown }) {
  const [invoices, setInvoices] = useState<Invoice[]>();
  const [problem, setProblem] = useState<string>();

  useEffect(() => {
    let current = true;
    listInvoices()
      .then((list) => {
        if (!current) return;
        setInvoices(list);
        setProblem(undefined);
      })
      .catch((error) => current && setProblem(messageOf(error)));
    return () => {
      current = false;
    };
  }, [refreshKey]);

  if (problem) {
    return (
      <section className="mt-12">
        <h2 className="text-2xl">Invoices</h2>
        <div className="mt-3">
          <Notice tone="error">{problem}</Notice>
        </div>
      </section>
    );
  }
  if (!invoices || invoices.length === 0) return null;

  return (
    <section className="mt-12">
      <h2 className="text-2xl">Invoices</h2>
      <ul className="mt-3 border-t border-line">
        {invoices.map((invoice) => (
          <li key={invoice.id} className="flex items-baseline justify-between gap-4 border-b border-line py-3">
            <div>
              <Link href={`/app/account/invoices/${invoice.id}`} className="font-semibold underline underline-offset-4">
                {invoice.number}
              </Link>
              <p className="text-sm text-moss">
                {invoiceDate(invoice.issued_at)}, {invoice.description}
              </p>
            </div>
            <p className="shrink-0">{amount(invoice.total_minor, invoice.currency)}</p>
          </li>
        ))}
      </ul>
    </section>
  );
}
