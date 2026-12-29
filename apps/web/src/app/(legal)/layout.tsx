import { SiteFooter } from "@/shared/ui/SiteFooter";
import { Wordmark } from "@/shared/ui/controls";

export default function LegalLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="flex min-h-dvh flex-col bg-paper">
      <header className="border-b border-line bg-stone px-5 py-4">
        <Wordmark />
      </header>
      <main className="flex-1">{children}</main>
      <SiteFooter />
    </div>
  );
}
