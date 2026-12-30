"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState, type FormEvent } from "react";
import { safeNext } from "@/shared/safe-next";
import { supabase } from "@/shared/supabase/client";
import { Button, Field, Notice } from "@/shared/ui/controls";
import { LampSwitch } from "./LampSwitch";
import { authMessage, checkEmail, checkPassword, MIN_PASSWORD } from "./errors";

type FieldErrors = { email?: string; password?: string };

function fields(form: HTMLFormElement) {
  const data = new FormData(form);
  return { email: String(data.get("email") ?? "").trim(), password: String(data.get("password") ?? "") };
}

function LinkProblem() {
  if (useSearchParams().get("problem") !== "link") return null;
  return <Notice tone="error">That link has expired or was already used. Sign in, or request a new one.</Notice>;
}

export function LoginForm() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [errors, setErrors] = useState<FieldErrors>({});
  const [shown, setShown] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { email, password } = fields(event.currentTarget);
    const found: FieldErrors = { email: checkEmail(email), password: password ? undefined : "Enter your password." };
    setErrors(found);
    setProblem(undefined);
    if (found.email || found.password) return;

    setBusy(true);
    try {
      const { error } = await supabase().auth.signInWithPassword({ email, password });
      if (error) {
        setProblem(authMessage(error));
        return;
      }
      router.replace(safeNext(new URLSearchParams(window.location.search).get("next")));
    } catch {
      setProblem("Cannot reach the sign-in service. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form
      onSubmit={submit}
      noValidate
      className="flex flex-col gap-5 sm:flex-row sm:items-center"
    >
      <div className="flex min-w-0 flex-1 flex-col gap-5">
      {problem ? (
        <Notice tone="error">{problem}</Notice>
      ) : (
        <Suspense>
          <LinkProblem />
        </Suspense>
      )}
      <Field id="email" name="email" type="email" label="Email" autoComplete="email" error={errors.email} required />
      <Field id="password" name="password" type={shown ? "text" : "password"} label="Password" autoComplete="current-password"
        error={errors.password}
        required
        trailing={
          <button
            type="button"
            aria-label="Show password"
            aria-pressed={shown}
            onClick={() => setShown((v) => !v)}
            className="flex w-11 cursor-pointer items-center justify-center rounded-control text-moss hover:text-ink"
          >
            {/* An open eye; a line through it while the password is showing. */}
            <svg aria-hidden viewBox="0 0 24 24" className="size-5 fill-none stroke-current" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12z" />
              <circle cx="12" cy="12" r="3" />
              {shown ? <path d="M4 4l16 16" /> : null}
            </svg>
          </button>
        }
      />
      <p className="text-sm text-moss">
        <Link href="/forgot-password" className="underline underline-offset-4 hover:text-ink">
          Forgot your password?
        </Link>
      </p>
      </div>
      <LampSwitch busy={busy} />
    </form>
  );
}

export function SignupForm() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [errors, setErrors] = useState<FieldErrors>({});
  const [sentTo, setSentTo] = useState<string>();
  const [resent, setResent] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { email, password } = fields(event.currentTarget);
    const found: FieldErrors = { email: checkEmail(email), password: checkPassword(password) };
    setErrors(found);
    setProblem(undefined);
    if (found.email || found.password) return;

    setBusy(true);
    try {
      const { data, error } = await supabase().auth.signUp({
        email,
        password,
        options: { emailRedirectTo: `${window.location.origin}/auth/callback?next=/app` },
      });
      if (error) {
        setProblem(authMessage(error));
        return;
      }
      if (data.session) {
        router.replace("/app");
        return;
      }
      setSentTo(email);
    } catch {
      setProblem("Cannot reach the sign-in service. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  async function resend() {
    if (!sentTo) return;
    setBusy(true);
    setProblem(undefined);
    try {
      const { error } = await supabase().auth.resend({ type: "signup", email: sentTo });
      setResent(!error);
      if (error) setProblem(authMessage(error));
    } catch {
      setProblem("Cannot reach the sign-in service. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  if (sentTo) {
    return (
      <div className="flex flex-col gap-5">
        <Notice tone="info">
          We sent a confirmation link to {sentTo}. Open it to finish creating your account. If an account already
          exists for that address, sign in instead.
        </Notice>
        {problem && <Notice tone="error">{problem}</Notice>}
        <p className="text-sm text-moss">
          Nothing after a few minutes? Check your spam folder, or{" "}
          <button type="button" onClick={() => void resend()} disabled={busy} className="font-semibold text-ink underline underline-offset-4 disabled:opacity-50">
            {resent ? "sent again" : "send it again"}
          </button>
          .
        </p>
      </div>
    );
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      {problem && <Notice tone="error">{problem}</Notice>}
      <Field id="email" name="email" type="email" label="Email" autoComplete="email" error={errors.email} required />
      <Field
        id="password"
        name="password"
        type="password"
        label="Password"
        autoComplete="new-password"
        hint={`At least ${MIN_PASSWORD} characters. A long phrase works well.`}
        error={errors.password}
        required
      />
      <Button type="submit" busy={busy}>
        {busy ? "Creating account…" : "Create account"}
      </Button>
      <p className="text-sm text-moss">
        By creating an account you agree to the{" "}
        <Link href="/terms" className="underline underline-offset-4 hover:text-ink">
          terms of use
        </Link>{" "}
        and the{" "}
        <Link href="/privacy" className="underline underline-offset-4 hover:text-ink">
          privacy policy
        </Link>
        .
      </p>
    </form>
  );
}

export function ForgotPasswordForm() {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [error, setError] = useState<string>();
  const [sent, setSent] = useState(false);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { email } = fields(event.currentTarget);
    const found = checkEmail(email);
    setError(found);
    setProblem(undefined);
    if (found) return;

    setBusy(true);
    try {
      const { error } = await supabase().auth.resetPasswordForEmail(email, {
        redirectTo: `${window.location.origin}/auth/callback?next=/reset-password`,
      });
      // Only rate limiting is reported. Otherwise the answer is the same
      // whether or not the address has an account.
      if (error && (error.code === "over_email_send_rate_limit" || error.code === "over_request_rate_limit")) {
        setProblem(authMessage(error));
        return;
      }
      setSent(true);
    } catch {
      setProblem("Cannot reach the sign-in service. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  if (sent) {
    return <Notice tone="info">If that address has an account, a reset link is on its way. It works once and expires in an hour.</Notice>;
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      {problem && <Notice tone="error">{problem}</Notice>}
      <Field id="email" name="email" type="email" label="Email" autoComplete="email" error={error} required />
      <Button type="submit" busy={busy}>
        {busy ? "Sending…" : "Send reset link"}
      </Button>
    </form>
  );
}

export function ResetPasswordForm() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [error, setError] = useState<string>();

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const { password } = fields(event.currentTarget);
    const found = checkPassword(password);
    setError(found);
    setProblem(undefined);
    if (found) return;

    setBusy(true);
    try {
      const { error } = await supabase().auth.updateUser({ password });
      if (error) {
        setProblem(authMessage(error));
        return;
      }
      // Sign out every other device: whoever had the old password is out.
      await supabase().auth.signOut({ scope: "others" });
      router.replace("/app");
    } catch {
      setProblem("Cannot reach the sign-in service. Check your connection and try again.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      {problem && <Notice tone="error">{problem}</Notice>}
      <Field
        id="password"
        name="password"
        type="password"
        label="New password"
        autoComplete="new-password"
        hint={`At least ${MIN_PASSWORD} characters.`}
        error={error}
        required
      />
      <Button type="submit" busy={busy}>
        {busy ? "Saving…" : "Save new password"}
      </Button>
    </form>
  );
}
