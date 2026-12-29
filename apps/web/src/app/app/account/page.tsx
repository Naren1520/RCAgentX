import type { Metadata } from "next";
import { PlanAndUsage } from "@/features/account/PlanAndUsage";

export const metadata: Metadata = { title: "Plan and usage" };

export default function Page() {
  return <PlanAndUsage />;
}
