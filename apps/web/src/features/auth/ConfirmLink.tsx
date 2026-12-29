"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { supabase } from "@/shared/supabase/client";
import { Button, Notice } from "@/shared/ui/controls";
import { authMessage } from "./errors";

// What each kind of emailed link does, and where it leads afterwards.
const kinds = {
  email: { title: "Confirm your email", body: "One click finishes creating your account.", action: "Confirm email", next: "/app" },
  recovery: { title: "Reset your password", body: "Continue to choose a new password.", action: "Continue", next: "/reset-password" },
  email_change: { title: "Confirm your new email", body: "One click finishes the change.", action: "Confirm new email", next: "/app" },
} as const;

type Kind = keyof typeof kinds;

/**
 * Landing page for links in account emails. The token is only used when the
 * person presses the button: mail scanners open links automatically, and a
 * link that acted on load would be spent before its owner saw it.
 */
export function ConfirmLink() {
  const router = useRouter();
  const params = useSearchParams();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  const tokenHash = params.get("token_hash") ?? "";
  const type = params.get("type") ?? "";
  const kind = type in kinds ? kinds[type as Kind] : undefined;

  if (!kind || !/^[A-Za-z0-9_-]{16,128}$/.test(tokenHash)) {
    return (
      <>
        <h1 className="text-3xl">This link is not valid</h1>
        <p className="mt-3 mb-8 text-moss">It may have been cut off when it was copied. Open it again from the email, or ask for a new one.</p>
        <Link href="/login" className="font-semibold underline underline-offset-4">
          Go to sign in
        </Link>
      </>
    );
  }

  async function confirm() {
    setBusy(true);
    setProblem(undefined);
    try {
      const { error } = await supabase().auth.verifyOtp({ token_hash: tokenHash, type: type as Kind });
      if (error) {
        setProblem(
          error.code === "otp_expired" || error.status === 403
            ? "This link has expired or was already used. Ask for a new one."
            : authMessage(error),
        );
        return;
      }
      router.replace(kind!.next);
    } catch {
      setProblem("Cannot reach the sign-in service. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <h1 className="text-3xl">{kind.title}</h1>
      <p className="mt-3 mb-8 text-moss">{kind.body}</p>
      <div className="flex flex-col gap-5">
        {problem && <Notice tone="error">{problem}</Notice>}
        <Button onClick={() => void confirm()} busy={busy} className="self-start">
          {busy ? "Working…" : kind.action}
        </Button>
        {problem && (
          <p className="text-sm text-moss">
            <Link href={type === "recovery" ? "/forgot-password" : "/login"} className="underline underline-offset-4 hover:text-ink">
              {type === "recovery" ? "Send a new reset link" : "Go to sign in"}
            </Link>
          </p>
        )}
      </div>
    </>
  );
}
