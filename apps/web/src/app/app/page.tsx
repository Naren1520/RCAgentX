import type { Metadata } from "next";
import { Workspace } from "@/features/sessions/Workspace";

export const metadata: Metadata = { title: "Your laptops" };

export default function Page() {
  return <Workspace />;
}
