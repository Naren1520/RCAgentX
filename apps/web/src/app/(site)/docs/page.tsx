import type { Metadata } from "next";

import { Docs } from "@/features/docs/Docs";

export const metadata: Metadata = {
  title: "Documentation",
  description: "How RCAgentX works: laptops, permission modes, agents, approvals, voice calls, plans and invoices.",
};

export default function Page() {
  return <Docs />;
}
