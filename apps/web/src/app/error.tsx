"use client";

import * as Sentry from "@sentry/nextjs";
import { useEffect } from "react";
import { Button } from "@/shared/ui/controls";

export default function ErrorPage({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  useEffect(() => {
    Sentry.captureException(error);
    console.error(error);
  }, [error]);

  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-5 px-5">
      <h1 className="text-3xl">This page hit a problem</h1>
      <p className="text-moss">Nothing on your laptop was affected. Try loading the page again.</p>
      {error.digest && <p className="font-mono text-sm text-moss">Reference: {error.digest}</p>}
      <Button onClick={reset} className="self-start">
        Reload this page
      </Button>
    </main>
  );
}
