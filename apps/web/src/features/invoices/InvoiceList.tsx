"use client";

import { Bone, Skeleton } from "@/shared/ui/skeleton";
import Link from "next/link";
import { useEffect, useState } from "react";
import { messageOf } from "@/shared/api";
import { Notice } from "@/shared/ui/controls";
import { listInvoices, type Invoice } from "./api";
import { amount, invoiceDate } from "./format";

/** The person's invoices, newest first. */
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
  if (!invoices) {
    return (
      <section className="mt-12">
        <h2 className="text-2xl">Invoices</h2>
        <Skeleton what="your invoices" className="mt-3 border-t border-line">
          {[0, 1].map((i) => (
            <div key={i} className="flex items-center justify-between gap-4 border-b border-line py-3">
              <div className="flex-1">
                <Bone className="h-4 w-32" />
                <Bone className="mt-2 h-3 w-1/2" />
              </div>
              <Bone className="h-4 w-16" />
            </div>
          ))}
        </Skeleton>
      </section>
    );
  }
  if (invoices.length === 0) {
    return (
      <section className="mt-12">
        <h2 className="text-2xl">Invoices</h2>
        <div className="mt-3 border border-dashed border-moss px-5 py-6">
          <p className="font-semibold">No invoices yet</p>
          <p className="mt-1 text-sm text-moss">One is issued each time you pay for a plan, and it will be listed here.</p>
        </div>
      </section>
    );
  }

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
