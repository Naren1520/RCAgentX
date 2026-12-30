import type { Metadata } from "next";
import { Terms } from "@/features/legal/Terms";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = {
  title: "Terms of use",
  description: "The agreement for using RCAgentX.",
};

export default function Page() {
  return (
    <PageTransition>
      <Terms />
    </PageTransition>
  );
}
