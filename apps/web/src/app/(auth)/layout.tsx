import { Machine } from "@/features/landing/Showcase";
import { Wordmark } from "@/shared/ui/controls";
import { SiteFooter } from "@/shared/ui/SiteFooter";

export default function AuthLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-line px-5 py-4 sm:px-8">
        <Wordmark />
      </header>
      <main className="flex flex-1 items-center justify-center overflow-clip px-3 py-10 sm:py-14">
        <div className="w-full max-w-2xl">
          <Machine>
            <div className="bg-paper px-5 py-8 sm:px-10">{children}</div>
          </Machine>
        </div>
      </main>
      <SiteFooter />
    </div>
  );
}
