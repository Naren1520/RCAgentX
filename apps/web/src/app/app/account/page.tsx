import type { Metadata } from "next";
import { PlanAndUsage } from "@/features/account/PlanAndUsage";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Plan and usage" };

export default function Page() {
  return (
    <PageTransition>
      <PlanAndUsage />
    </PageTransition>
  );
}
