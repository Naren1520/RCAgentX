"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState, type FormEvent } from "react";
import { safeNext } from "@/shared/safe-next";
import { supabase } from "@/shared/supabase/client";
import { Button, Field, Notice } from "@/shared/ui/controls";
import { authMessage, checkEmail, checkPassword, MIN_PASSWORD } from "./errors";

type FieldErrors = { email?: string; password?: string };

function fields(form: HTMLFormElement) {
  const data = new FormData(form);
  return { email: String(data.get("email") ?? "").trim(), password: String(data.get("password") ?? "") };
}

/** Shown when the email-link handler sends someone back with a dead link. */
function LinkProblem() {
  if (useSearchParams().get("problem") !== "link") return null;
  return <Notice tone="error">That link has expired or was already used. Sign in, or request a new one.</Notice>;
}

export function LoginForm() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [errors, setErrors] = useState<FieldErrors>({});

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
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      {problem ? (
        <Notice tone="error">{problem}</Notice>
      ) : (
        <Suspense>
          <LinkProblem />
        </Suspense>
      )}
      <Field id="email" name="email" type="email" label="Email" autoComplete="email" error={errors.email} required />
      <Field id="password" name="password" type="password" label="Password" autoComplete="current-password" error={errors.password} required />
      <Button type="submit" busy={busy}>
        {busy ? "Signing in…" : "Sign in"}
      </Button>
      <p className="text-sm text-moss">
        <Link href="/forgot-password" className="underline underline-offset-4 hover:text-ink">
          Forgot your password?
        </Link>
      </p>
    </form>
  );
}

export function SignupForm() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [errors, setErrors] = useState<FieldErrors>({});
  const [sentTo, setSentTo] = useState<string>();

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

  if (sentTo) {
    return (
      <Notice tone="info">
        We sent a confirmation link to {sentTo}. Open it on this device to finish creating your account. If an account
        already exists for that address, sign in instead.
      </Notice>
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
