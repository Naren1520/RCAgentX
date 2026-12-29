"use client";

import * as Sentry from "@sentry/nextjs";
import { useEffect } from "react";

// Last-resort boundary: replaces the root layout, so it cannot rely on the
// app's stylesheet or fonts.
export default function GlobalError({ error, reset }: { error: Error; reset: () => void }) {
  useEffect(() => {
    Sentry.captureException(error);
  }, [error]);

  return (
    <html lang="en">
      <body style={{ fontFamily: "system-ui, sans-serif", background: "#eef0eb", color: "#14261d", padding: "4rem 1.25rem" }}>
        <h1>RCAgentX hit a problem</h1>
        <p>Nothing on your laptop was affected.</p>
        <button onClick={reset} style={{ padding: "0.6rem 1rem", background: "#14261d", color: "#fafbf8", border: 0, borderRadius: 4 }}>
          Reload
        </button>
      </body>
    </html>
  );
}
