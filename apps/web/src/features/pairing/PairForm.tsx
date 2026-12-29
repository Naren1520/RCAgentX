"use client";

import { useState, type FormEvent } from "react";
import { claimPairingCode, platformName } from "@/features/devices/api";
import { messageOf } from "@/shared/api";
import { Button, LinkButton, Notice } from "@/shared/ui/controls";

const ALLOWED = /[^ABCDEFGHJKMNPQRSTUVWXYZ23456789]/g;

/** "k7qm 2xpd" -> "K7QM2XPD" */
function clean(value: string) {
  return value.toUpperCase().replace(ALLOWED, "").slice(0, 8);
}

export function PairForm() {
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [paired, setPaired] = useState<{ name: string; platform: string }>();

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (code.length !== 8) {
      setProblem("Enter all 8 characters of the code shown on your laptop.");
      return;
    }
    setBusy(true);
    setProblem(undefined);
    try {
      const result = await claimPairingCode(code);
      setPaired({ name: result.device_name, platform: platformName[result.platform] });
    } catch (error) {
      setProblem(messageOf(error));
    } finally {
      setBusy(false);
    }
  }

  if (paired) {
    return (
      <div className="flex flex-col gap-5">
        <Notice tone="info">
          {paired.name} ({paired.platform}) is now paired with your account. If you did not just run the pair command on
          that laptop yourself, remove it from your laptops straight away.
        </Notice>
        <p className="text-moss">
          Next, on the laptop, run <span className="font-mono text-[0.9rem] text-ink">rcagentx run --dir your-project</span>
        </p>
        <LinkButton href="/app">Go to your laptops</LinkButton>
      </div>
    );
  }

  const shown = code.length > 4 ? `${code.slice(0, 4)} ${code.slice(4)}` : code;

  return (
    <form onSubmit={submit} noValidate className="flex flex-col gap-5">
      {problem && <Notice tone="error">{problem}</Notice>}
      <div className="flex flex-col gap-1.5">
        <label htmlFor="code" className="text-sm font-semibold">
          Pairing code
        </label>
        <input
          id="code"
          value={shown}
          onChange={(e) => setCode(clean(e.target.value))}
          inputMode="text"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          placeholder="XXXX XXXX"
          aria-describedby="code-hint"
          className="min-h-14 rounded-control border border-line bg-paper px-4 font-mono text-2xl tracking-[0.2em] placeholder:text-line hover:border-moss"
        />
        <p id="code-hint" className="text-sm text-moss">
          Only enter a code from a laptop in front of you. Pairing lets this account send work to that laptop.
        </p>
      </div>
      <Button type="submit" busy={busy}>
        {busy ? "Pairing…" : "Pair this laptop"}
      </Button>
    </form>
  );
}
