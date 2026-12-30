import type { Metadata } from "next";
import { Suspense } from "react";
import { ConfirmLink } from "@/features/auth/ConfirmLink";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Confirm", robots: { index: false } };

export default function Page() {
  return (
    <PageTransition>
      <Suspense>
        <ConfirmLink />
      </Suspense>
    </PageTransition>
  );
}
