import type { Metadata } from "next";

import { About } from "@/features/about/About";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = {
  title: "About",
  description: "What RCAgentX is, why it exists and the rules it is built on.",
};

export default function Page() {
  return (
    <PageTransition>
      <About />
    </PageTransition>
  );
}
