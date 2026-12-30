"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { claimPairingCode, lookupPairingCode, platformName, type Device } from "@/features/devices/api";
import { messageOf } from "@/shared/api";
import { actionKeys, mayHaveHappened } from "@/shared/idempotency";
import { Button, LinkButton, Notice } from "@/shared/ui/controls";

const ALLOWED = /[^ABCDEFGHJKMNPQRSTUVWXYZ23456789]/g;

/** "k7qm 2xpd" -> "K7QM2XPD" */
function clean(value: string) {
  return value.toUpperCase().replace(ALLOWED, "").slice(0, 8);
}

const spaced = (code: string) => (code.length > 4 ? `${code.slice(0, 4)} ${code.slice(4)}` : code);

type Laptop = { name: string; platform: Device["platform"] };

/**
 * Connects a waiting laptop to the signed-in account in two steps: find the
 * laptop the code belongs to, then ask before connecting it. The second step
 * matters for links that arrive with the code filled in: nothing is connected
 * until the person has seen which laptop it is and agreed.
 */
export function PairForm() {
  const linked = clean(useSearchParams().get("code") ?? "");

  const [code, setCode] = useState(linked);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [found, setFound] = useState<Laptop>();
  const [paired, setPaired] = useState<Laptop>();
  // Connecting the same code again after a lost answer repeats the request, not the pairing.
  const [claimKeys] = useState(actionKeys);

  async function find(value: string) {
    if (value.length !== 8) {
      setProblem("Enter all 8 characters of the code shown on your laptop.");
      return;
    }
    setBusy(true);
    setProblem(undefined);
    try {
      const result = await lookupPairingCode(value);
      setFound({ name: result.device_name, platform: result.platform });
    } catch (error) {
      setProblem(messageOf(error));
    } finally {
      setBusy(false);
    }
  }

  // A link from the desktop app carries the code, so look it up straight away.
  useEffect(() => {
    if (linked.length !== 8) return;
    let stale = false;
    lookupPairingCode(linked)
      .then((result) => !stale && setFound({ name: result.device_name, platform: result.platform }))
      .catch((error) => !stale && setProblem(messageOf(error)));
    return () => {
      stale = true;
    };
  }, [linked]);

  async function connect() {
    if (!found) return;
    setBusy(true);
    setProblem(undefined);
    const key = claimKeys.for(code);
    try {
      const result = await claimPairingCode(code, key);
      claimKeys.settle(key);
      setPaired({ name: result.device_name, platform: result.platform });
    } catch (error) {
      claimKeys.settle(key, error);
      // No clear answer: stay on this step, so trying again repeats the same request.
      if (!mayHaveHappened(error)) setFound(undefined);
      setProblem(messageOf(error));
    } finally {
      setBusy(false);
    }
  }

  if (paired) {
    return (
      <div className="flex flex-col gap-5">
        <Notice tone="info">
          {paired.name} ({platformName[paired.platform]}) is now connected to your account.
        </Notice>
        <p className="text-moss">
          Go back to the RCAgentX app on that laptop. It finishes signing in by itself within a few seconds.
        </p>
        <LinkButton href="/app">Go to your laptops</LinkButton>
      </div>
    );
  }

  if (found) {
    return (
      <div className="flex flex-col gap-5">
        {problem && <Notice tone="error">{problem}</Notice>}
        <dl className="rounded-control border border-line bg-paper">
          <div className="flex items-baseline justify-between gap-4 px-4 py-3">
            <dt className="text-sm text-moss">Laptop</dt>
            <dd className="truncate font-semibold">
              {found.name} ({platformName[found.platform]})
            </dd>
          </div>
          <div className="flex items-baseline justify-between gap-4 border-t border-line px-4 py-3">
            <dt className="text-sm text-moss">Code</dt>
            <dd className="font-mono text-lg tracking-[0.15em]">{spaced(code)}</dd>
          </div>
        </dl>
        <p className="text-sm text-moss">
          Check that this code matches the one on the laptop&rsquo;s screen. Connecting lets this account send work to
          that laptop, so only continue for a laptop that is yours and in front of you. If someone sent you this link,
          stop here.
        </p>
        <div className="flex gap-3">
          <Button onClick={() => void connect()} busy={busy} className="flex-1">
            {busy ? "Connecting…" : "Connect this laptop"}
          </Button>
          <LinkButton href="/app" variant="quiet">
            Cancel
          </LinkButton>
        </div>
      </div>
    );
  }

  return (
    <form
      onSubmit={(event: FormEvent) => {
        event.preventDefault();
        void find(code);
      }}
      noValidate
      className="flex flex-col gap-5"
    >
      {problem && <Notice tone="error">{problem}</Notice>}
      <div className="flex flex-col gap-1.5">
        <label htmlFor="code" className="text-sm font-semibold">
          Code from the laptop
        </label>
        <input
          id="code"
          value={spaced(code)}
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
          Only enter a code from a laptop in front of you.
        </p>
      </div>
      <Button type="submit" busy={busy}>
        {busy ? "Checking…" : "Continue"}
      </Button>
    </form>
  );
}
