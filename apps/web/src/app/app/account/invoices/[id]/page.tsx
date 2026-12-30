import type { Metadata } from "next";
import { Suspense } from "react";
import { InvoiceView } from "@/features/invoices/InvoiceView";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Invoice" };

export default function Page() {
  // The invoice is found from the address, which is only known in the browser.
  return (
    <PageTransition>
      <Suspense fallback={null}>
        <InvoiceView />
      </Suspense>
    </PageTransition>
  );
}
