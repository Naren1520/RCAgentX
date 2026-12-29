import { Wordmark } from "@/shared/ui/controls";

export default function AuthLayout({ children }: LayoutProps<"/">) {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-line px-5 py-4">
        <Wordmark />
      </header>
      <main className="mx-auto w-full max-w-md flex-1 px-5 py-12 sm:py-20">{children}</main>
    </div>
  );
}
