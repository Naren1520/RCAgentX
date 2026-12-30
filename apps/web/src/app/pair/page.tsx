import { CardSkeleton } from "@/shared/ui/skeleton";
import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { PairForm } from "@/features/pairing/PairForm";
import { Wordmark } from "@/shared/ui/controls";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Connect a laptop" };

export default function Page() {
  return (
    <PageTransition>
      <div className="flex min-h-dvh flex-col">
        <header className="border-b border-line px-5 py-4">
          <Wordmark />
        </header>
        <main className="mx-auto w-full max-w-md flex-1 px-5 py-12 sm:py-20">
          <h1 className="text-3xl">Connect a laptop</h1>
          <p className="mt-3 mb-8 text-moss">
            Install the RCAgentX app on the laptop and choose Sign in. It opens this page for you, or shows a code to type
            here. <Link href="/download" className="font-semibold text-ink underline underline-offset-4">Get the app</Link>
          </p>
          <Suspense fallback={<CardSkeleton what="the pairing form" lines={2} />}>
            <PairForm />
          </Suspense>
        </main>
      </div>
    </PageTransition>
  );
}
