import type { Metadata } from "next";
import { PairForm } from "@/features/pairing/PairForm";
import { Wordmark } from "@/shared/ui/controls";

export const metadata: Metadata = { title: "Pair a laptop" };

export default function Page() {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-line px-5 py-4">
        <Wordmark href="/app" />
      </header>
      <main className="mx-auto w-full max-w-md flex-1 px-5 py-12 sm:py-20">
        <h1 className="text-3xl">Pair a laptop</h1>
        <p className="mt-3 mb-8 text-moss">
          On the laptop, run <span className="font-mono text-[0.9rem] text-ink">rcagentx pair</span> and type the code it
          shows here.
        </p>
        <PairForm />
      </main>
    </div>
  );
}
