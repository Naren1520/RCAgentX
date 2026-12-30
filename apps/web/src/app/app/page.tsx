import type { Metadata } from "next";
import { Workspace } from "@/features/sessions/Workspace";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Your laptops" };

export default function Page() {
  return (
    <PageTransition>
      <Workspace />
    </PageTransition>
  );
}
