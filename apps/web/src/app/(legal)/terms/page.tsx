import type { Metadata } from "next";
import { Terms } from "@/features/legal/Terms";

export const metadata: Metadata = {
  title: "Terms of use",
  description: "The agreement for using RCAgentX.",
};

export default function Page() {
  return <Terms />;
}
