"use client";

import { Bone, Skeleton } from "@/shared/ui/skeleton";
import Link from "next/link";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { messageOf } from "@/shared/api";
import { appendUnique } from "@/shared/pagination";
import { Button, Notice } from "@/shared/ui/controls";
import { listInvoices, type Invoice } from "./api";
import { amount, invoiceDate } from "./format";

function Section({ children }: { children: ReactNode }) {
  return (
    <section className="mt-12">
      <h2 className="text-2xl">Invoices</h2>
      {children}
    </section>
  );
}

/** The person's invoices, newest first, a page at a time. */
export function InvoiceList({ refreshKey }: { refreshKey: unknown }) {
  const [invoices, setInvoices] = useState<Invoice[]>();
  const [nextCursor, setNextCursor] = useState<string | null>(null);
  const [problem, setProblem] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreProblem, setMoreProblem] = useState<string>();
  // Counts reloads of the first page, so a later page that was asked for
  // before a reload is not added to the list that replaced it.
  const reloads = useRef(0);

  useEffect(() => {
    let current = true;
    reloads.current += 1;
    listInvoices()
      .then((page) => {
        if (!current) return;
        setInvoices(page.items);
        setNextCursor(page.nextCursor);
        setProblem(undefined);
        setMoreProblem(undefined);
        setLoadingMore(false);
      })
      .catch((error) => current && setProblem(messageOf(error)));
    return () => {
      current = false;
    };
  }, [refreshKey, attempt]);

  async function loadMore() {
    if (!nextCursor || loadingMore) return;
    const startedIn = reloads.current;
    const stillCurrent = () => reloads.current === startedIn;
    setLoadingMore(true);
    setMoreProblem(undefined);
    try {
      const page = await listInvoices(nextCursor);
      if (!stillCurrent()) return;
      setInvoices((shown) => appendUnique(shown ?? [], page.items, (invoice) => invoice.id));
      setNextCursor(page.nextCursor);
    } catch (error) {
      // The invoices already listed stay; only the next page is missing.
      if (stillCurrent()) setMoreProblem(messageOf(error));
    } finally {
      if (stillCurrent()) setLoadingMore(false);
    }
  }

  if (problem) {
    return (
      <Section>
        <div className="mt-3">
          <Notice tone="error">{problem}</Notice>
        </div>
        <Button
          variant="quiet"
          className="mt-3"
          onClick={() => {
            setProblem(undefined);
            setAttempt((n) => n + 1);
          }}
        >
          Try again
        </Button>
      </Section>
    );
  }
  if (!invoices) {
    return (
      <Section>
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
      </Section>
    );
  }
  if (invoices.length === 0 && !nextCursor) {
    return (
      <Section>
        <div className="mt-3 border border-dashed border-moss px-5 py-6">
          <p className="font-semibold">No invoices yet</p>
          <p className="mt-1 text-sm text-moss">One is issued each time you pay for a plan, and it will be listed here.</p>
        </div>
      </Section>
    );
  }

  return (
    <Section>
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
      {moreProblem && (
        <div className="mt-3">
          <Notice tone="error">Older invoices could not be loaded. {moreProblem}</Notice>
        </div>
      )}
      {nextCursor && (
        <Button variant="quiet" className="mt-4" busy={loadingMore} onClick={() => void loadMore()}>
          {loadingMore ? "Loading…" : moreProblem ? "Try again" : "Load more"}
        </Button>
      )}
    </Section>
  );
}
