import { PageShell } from "@/features/site/PageShell";

export default function LegalLayout({ children }: LayoutProps<"/">) {
  return <PageShell tone="paper">{children}</PageShell>;
}
