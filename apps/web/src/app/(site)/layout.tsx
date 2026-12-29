import { PageShell } from "@/features/site/PageShell";

export default function SiteLayout({ children }: LayoutProps<"/">) {
  return <PageShell>{children}</PageShell>;
}
