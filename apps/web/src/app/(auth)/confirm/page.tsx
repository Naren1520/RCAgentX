import type { Metadata } from "next";
import { Suspense } from "react";
import { ConfirmLink } from "@/features/auth/ConfirmLink";

export const metadata: Metadata = { title: "Confirm", robots: { index: false } };

export default function Page() {
  return (
    <Suspense>
      <ConfirmLink />
    </Suspense>
  );
}
