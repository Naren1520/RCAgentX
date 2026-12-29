import type { Metadata } from "next";
import { Privacy } from "@/features/legal/Privacy";

export const metadata: Metadata = {
  title: "Privacy policy",
  description: "What RCAgentX stores, what stays on your laptop, and what you can ask us to do with your data.",
};

export default function Page() {
  return <Privacy />;
}
