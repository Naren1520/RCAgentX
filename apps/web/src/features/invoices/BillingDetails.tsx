"use client";

import { useEffect, useState, type FormEvent } from "react";
import { messageOf } from "@/shared/api";
import { actionKeys } from "@/shared/idempotency";
import { Button, Field, Notice } from "@/shared/ui/controls";
import { getBillingProfile, saveBillingProfile, type BillingProfile } from "./api";
import { stateLabel, states } from "./states";

const empty: BillingProfile = { name: "", address: "", state_code: "", gstin: "" };

/** Name, address, state and GSTIN to print on invoices. All of it is optional. */
export function BillingDetails() {
  const [saved, setSaved] = useState<BillingProfile>();
  const [draft, setDraft] = useState<BillingProfile>(empty);
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  // Saving the same details again after a lost answer repeats the request, not the change.
  const [saveKeys] = useState(actionKeys);

  useEffect(() => {
    let current = true;
    getBillingProfile()
      .then((profile) => current && setSaved(profile))
      .catch(() => current && setSaved(empty)); // the form still works; saving reports any real problem
    return () => {
      current = false;
    };
  }, []);

  if (!saved) return null;

  function edit() {
    setDraft(saved ?? empty);
    setProblem(undefined);
    setEditing(true);
  }

  async function save(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setProblem(undefined);
    const key = saveKeys.for(JSON.stringify(draft));
    try {
      setSaved(await saveBillingProfile(draft, key));
      saveKeys.settle(key);
      setEditing(false);
    } catch (error) {
      saveKeys.settle(key, error);
      setProblem(messageOf(error));
    } finally {
      setBusy(false);
    }
  }

  const filled = saved.name || saved.address || saved.state_code || saved.gstin;

  return (
    <section className="mt-12">
      <h2 className="text-2xl">Invoice details</h2>
      {!editing ? (
        <>
          {filled ? (
            <div className="mt-3 text-sm">
              {saved.name && <p className="font-semibold">{saved.name}</p>}
              {saved.address && <p className="whitespace-pre-line">{saved.address}</p>}
              {saved.state_code && <p>{stateLabel(saved.state_code)}</p>}
              {saved.gstin && <p>GSTIN {saved.gstin}</p>}
            </div>
          ) : (
            <p className="mt-2 text-sm text-moss">
              Invoices are made out to your email address. Add a name, address or GSTIN if you need them on your invoices.
            </p>
          )}
          <div className="mt-3">
            <Button variant="quiet" onClick={edit}>
              {filled ? "Change" : "Add details"}
            </Button>
          </div>
        </>
      ) : (
        <form onSubmit={(event) => void save(event)} className="mt-4 flex flex-col gap-4" noValidate>
          <Field
            id="billing-name"
            label="Name or business name"
            value={draft.name}
            maxLength={120}
            autoComplete="organization"
            onChange={(event) => setDraft({ ...draft, name: event.target.value })}
          />
          <div className="flex flex-col gap-1.5">
            <label htmlFor="billing-address" className="text-sm font-semibold">
              Address
            </label>
            <textarea
              id="billing-address"
              rows={3}
              maxLength={400}
              value={draft.address}
              autoComplete="street-address"
              onChange={(event) => setDraft({ ...draft, address: event.target.value })}
              className="rounded-control border border-line bg-paper px-3 py-2 text-base hover:border-moss"
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor="billing-state" className="text-sm font-semibold">
              State
            </label>
            <select
              id="billing-state"
              value={draft.state_code}
              onChange={(event) => setDraft({ ...draft, state_code: event.target.value })}
              className="min-h-11 rounded-control border border-line bg-paper px-3 text-base hover:border-moss"
            >
              <option value="">Not given</option>
              {states.map((state) => (
                <option key={state.code} value={state.code}>
                  {state.name}
                </option>
              ))}
            </select>
          </div>
          <Field
            id="billing-gstin"
            label="GSTIN"
            hint="Only if you are registered for GST and want to claim the tax."
            value={draft.gstin}
            maxLength={15}
            autoCapitalize="characters"
            spellCheck={false}
            onChange={(event) => setDraft({ ...draft, gstin: event.target.value.toUpperCase() })}
          />
          {problem && <Notice tone="error">{problem}</Notice>}
          <p className="text-sm text-moss">Used on invoices from now on. Invoices you already have stay as they are.</p>
          <div className="flex flex-wrap gap-2">
            <Button type="submit" busy={busy}>
              {busy ? "Saving…" : "Save details"}
            </Button>
            <Button type="button" variant="quiet" onClick={() => setEditing(false)} disabled={busy}>
              Cancel
            </Button>
          </div>
        </form>
      )}
    </section>
  );
}
