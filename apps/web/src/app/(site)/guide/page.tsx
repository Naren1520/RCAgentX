import type { Metadata } from "next";

import { Guide } from "@/features/guide/Guide";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = {
  title: "Getting started guide",
  description: "From creating an account to sending your first task from your phone, step by step.",
};

export default function Page() {
  return (
    <PageTransition>
      <Guide />
    </PageTransition>
  );
}
