import { Logo } from "@/shared/ui/logo";
import Link from "next/link";
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from "react";

type Variant = "primary" | "signal" | "quiet" | "danger";

const variants: Record<Variant, string> = {
  primary: "bg-ink text-paper hover:bg-moss",
  signal: "bg-signal text-ink hover:bg-ink hover:text-signal",
  quiet: "border border-line bg-paper text-ink hover:border-ink",
  danger: "border border-rust text-rust hover:bg-rust hover:text-paper",
};

const base =
  "inline-flex min-h-11 items-center justify-center gap-2 rounded-control px-4 text-[0.95rem] font-semibold " +
  "transition-colors disabled:cursor-not-allowed disabled:opacity-50";

export function Button({
  variant = "primary",
  busy = false,
  className = "",
  children,
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; busy?: boolean }) {
  return (
    <button {...rest} disabled={rest.disabled || busy} aria-busy={busy} className={`${base} ${variants[variant]} ${className}`}>
      {children}
    </button>
  );
}

export function LinkButton({
  href,
  variant = "primary",
  className = "",
  children,
}: {
  href: string;
  variant?: Variant;
  className?: string;
  children: ReactNode;
}) {
  return (
    <Link href={href} className={`${base} ${variants[variant]} ${className}`}>
      {children}
    </Link>
  );
}

export function Field({
  label,
  hint,
  error,
  id,
  trailing,
  ...rest
}: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: string; error?: string; id: string; trailing?: ReactNode }) {
  const describedBy = error ? `${id}-error` : hint ? `${id}-hint` : undefined;
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-sm font-semibold">
        {label}
      </label>
      <div className="relative">
      <input
        id={id}
        {...rest}
        aria-invalid={Boolean(error)}
        aria-describedby={describedBy}
        className={`min-h-11 w-full rounded-control border bg-paper px-3 ${trailing ? "pr-12" : ""} text-base placeholder:text-moss/70 ${
          error ? "border-rust" : "border-line hover:border-moss"
        }`}
      />
      {trailing ? <div className="absolute inset-y-0 right-0 flex">{trailing}</div> : null}
      </div>
      {error ? (
        <p id={`${id}-error`} className="text-sm text-rust">
          {error}
        </p>
      ) : hint ? (
        <p id={`${id}-hint`} className="text-sm text-moss">
          {hint}
        </p>
      ) : null}
    </div>
  );
}

export function Notice({ tone, children }: { tone: "error" | "info"; children: ReactNode }) {
  const style = tone === "error" ? "border-rust bg-rust-wash text-rust" : "border-ink bg-signal-wash text-ink";
  return (
    <p role={tone === "error" ? "alert" : "status"} className={`rounded-control border-l-4 px-3 py-2.5 text-sm ${style}`}>
      {children}
    </p>
  );
}

/** The wordmark. The yellow square is the "line is open" signal used across the app. */
export function Wordmark({ href = "/" }: { href?: string }) {
  return (
    <Link href={href} className="inline-flex items-center gap-2 font-display text-lg font-bold tracking-tight">
      <Logo />
      RCAgentX
    </Link>
  );
}
