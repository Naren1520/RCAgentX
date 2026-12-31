"use client";

import { useEffect, useRef, useState } from "react";

const ink = "var(--color-ink)";
const paper = "var(--color-paper)";
const signal = "var(--color-signal)";

const MAX_PULL = 36;

export function LampSwitch({ busy, label = "Pull to sign in", busyLabel = "Signing in…" }: { busy: boolean; label?: string; busyLabel?: string }) {
  const from = useRef<number | null>(null);
  const [pull, setPull] = useState(0);
  const [pulled, setPulled] = useState(false);
  useEffect(() => {
    if (!pulled) return;
    const timer = setTimeout(() => setPulled(false), 900);
    return () => clearTimeout(timer);
  }, [pulled]);
  const lit = pull > 8 || pulled || busy;
  const release = () => {
    from.current = null;
    setPull(0);
  };

  return (
    <button
      type="submit"
      disabled={busy}
      aria-busy={busy}
      onClick={() => setPulled(true)}
      onPointerDown={(e) => {
        from.current = e.clientY;
        e.currentTarget.setPointerCapture(e.pointerId);
      }}
      onPointerMove={(e) => {
        if (from.current !== null) setPull(Math.max(0, Math.min(MAX_PULL, e.clientY - from.current)));
      }}
      onPointerUp={(e) => {
        if (e.pointerType !== "mouse" && from.current !== null && e.clientY - from.current >= 24) {
          setPulled(true);
          e.currentTarget.form?.requestSubmit();
        }
        release();
      }}
      onPointerCancel={release}
      className="group mx-auto flex cursor-pointer touch-none shrink-0 flex-col items-center rounded-2xl px-2 pb-2 select-none disabled:cursor-wait"
    >
      <svg aria-hidden viewBox="0 0 160 190" className="w-28 overflow-visible">
        <g className={`transition-opacity duration-300 ${lit ? "opacity-100" : "opacity-0"} ${busy ? "animate-pulse" : ""}`}>
          <circle cx="80" cy="62" r="62" fill={signal} opacity="0.2" />
          <circle cx="80" cy="62" r="46" fill={signal} opacity="0.3" />
          <path d="M80 8V-6M30 26l-10-10M130 26l10-10M18 66H4M142 66h14" stroke={signal} strokeWidth="6" strokeLinecap="round" />
        </g>
        <path
          d="M80 24a38 38 0 0 1 22 69c-5 4-7 8-7 14H65c0-6-2-10-7-14a38 38 0 0 1 22-69z"
          fill={lit ? signal : paper}
          stroke={ink}
          strokeWidth="5"
          className="transition-[fill] duration-300"
        />
        <path d="M68 74l6-12 6 10 6-10 6 12M80 100V74" fill="none" stroke={ink} strokeWidth="3" strokeLinejoin="round" />
        <path d="M64 107h32v18H64zM70 125h20v8H70z" fill={ink} />
        <g className="transition-transform duration-150 group-hover:translate-y-1 group-active:translate-y-2" style={pull ? { transform: `translateY(${pull}px)` } : undefined}>
          <path d="M92 90V166" stroke={ink} strokeWidth="3" />
          <circle cx="92" cy="174" r="10" fill={signal} stroke={ink} strokeWidth="4" />
        </g>
      </svg>
      <span className="mt-3 font-semibold">{busy ? busyLabel : label}</span>
    </button>
  );
}
