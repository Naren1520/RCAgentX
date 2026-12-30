import type { Metadata } from "next";

import { Contact } from "@/features/contact/Contact";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = {
  title: "Contact",
  description: "How to reach RCAgentX for help, account questions and security reports.",
};

export default function Page() {
  return (
    <PageTransition>
      <Contact />
    </PageTransition>
  );
}
