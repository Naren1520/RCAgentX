"use client";

import { Bone, Skeleton } from "@/shared/ui/skeleton";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { legal } from "@/features/legal/site";
import { messageOf } from "@/shared/api";
import { actionKeys } from "@/shared/idempotency";
import { optimistic } from "@/shared/optimistic";
import { supabase } from "@/shared/supabase/client";
import { AppHeader } from "@/features/app-shell/AppHeader";
import { Button, Notice } from "@/shared/ui/controls";
import { confirmPayment, getAccount, startCheckout, stopRenewing, type Account, type Plan } from "./api";
import { pay } from "./razorpay";
import { BillingDetails } from "@/features/invoices/BillingDetails";
import { InvoiceList } from "@/features/invoices/InvoiceList";
import { minutesUsed, percent, price } from "./format";

const day = new Intl.DateTimeFormat(undefined, { day: "numeric", month: "long" });

function Meter({ label, used, limit, unit, note }: { label: string; used: number; limit: number; unit: string; note?: string }) {
  const full = used >= limit;
  return (
    <div>
      <div className="flex items-baseline justify-between gap-4">
        <h3 className="font-semibold">{label}</h3>
        <p className={full ? "font-semibold text-rust" : undefined}>
          {used} of {limit} {unit}
        </p>
      </div>
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={limit}
        aria-valuenow={Math.min(used, limit)}
        className="mt-2 h-4 border border-ink bg-stone"
      >
        <div className={`h-full ${full ? "bg-rust" : "bg-ink"}`} style={{ width: `${percent(used, limit)}%` }} />
      </div>
      {note && <p className="mt-2 text-sm text-moss">{note}</p>}
    </div>
  );
}

function allowance(plan: Plan): string[] {
  return [
    plan.max_devices === 1 ? "1 laptop" : `${plan.max_devices} laptops`,
    plan.voice_minutes_per_month === 0
      ? "Free voice mode in your browser"
      : `${plan.voice_minutes_per_month} minutes of voice calls a month, up to ${plan.max_call_minutes} minutes a call`,
  ];
}

export function PlanAndUsage() {
  const [account, setAccount] = useState<Account>();
  const [problem, setProblem] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  // What the payment buttons are doing: the id of the plan being paid for, "stop", or nothing.
  const [busy, setBusy] = useState<string>();
  const [confirmStop, setConfirmStop] = useState(false);
  const [payProblem, setPayProblem] = useState<string>();
  const [notice, setNotice] = useState<string>();
  // Repeating a payment or a cancellation after a lost answer must not do it twice.
  const [checkoutKeys] = useState(actionKeys);
  const [stopKeys] = useState(actionKeys);

  useEffect(() => {
    let stale = false;
    getAccount()
      .then((a) => {
        if (stale) return;
        setAccount(a);
        setProblem(undefined);
      })
      .catch((error) => !stale && setProblem(messageOf(error)));
    return () => {
      stale = true;
    };
  }, [attempt]);

  const plan = account?.plan;
  const paid = account?.paid ?? undefined;

  /** Waits for a payment that Razorpay has taken to show on the account. */
  const waitForPlan = useCallback(async (planId: string) => {
    for (let i = 0; i < 20; i++) {
      await new Promise((r) => setTimeout(r, 3000));
      try {
        const fresh = await getAccount();
        if (fresh.plan.id === planId && fresh.paid) {
          setAccount(fresh);
          return true;
        }
      } catch {
        // keep waiting: one failed check does not mean the payment failed
      }
    }
    return false;
  }, []);

  async function choose(target: Plan) {
    setPayProblem(undefined);
    setNotice(undefined);
    setBusy(target.id);
    const key = checkoutKeys.for(target.id);
    try {
      let checkout;
      try {
        checkout = await startCheckout(target.id, key);
        checkoutKeys.settle(key);
      } catch (error) {
        checkoutKeys.settle(key, error);
        throw error;
      }
      const { data } = await supabase().auth.getUser();
      let proof;
      try {
        proof = await pay(checkout, data.user?.email);
      } catch {
        setPayProblem("The payment window could not open. Check your connection, or switch off any content blocker for this page, and try again.");
        return;
      }
      if (!proof) return; // closed without paying: nothing was charged
      let active = false;
      try {
        active = await confirmPayment(proof);
      } catch {
        // The payment went through at Razorpay; our server will hear about it from Razorpay too.
      }
      if (active) {
        setAccount(await getAccount());
        setNotice(`You are on the ${target.name} plan.`);
        return;
      }
      setNotice("Payment received. Your plan is being updated; this can take a minute.");
      if (await waitForPlan(target.id)) {
        setNotice(`You are on the ${target.name} plan.`);
      } else {
        setNotice(undefined);
        setPayProblem(
          `Your payment went through, but the plan has not updated yet. Reload this page in a few minutes. If it still shows the old plan, write to ${legal.contactEmail}; you will not be charged twice.`,
        );
      }
    } catch (error) {
      setPayProblem(messageOf(error));
    } finally {
      setBusy(undefined);
    }
  }

  async function stop() {
    setPayProblem(undefined);
    setNotice(undefined);
    setBusy("stop");
    const key = stopKeys.for();
    const setCancelled = (cancelled: boolean) =>
      setAccount((current) => (current?.paid ? { ...current, paid: { ...current.paid, cancelled } } : current));
    // The plan reads as ending straight away. If the request fails, it goes
    // back to renewing, with the question open again and the reason shown.
    const outcome = await optimistic({
      apply() {
        setCancelled(true);
        setConfirmStop(false);
      },
      run: () => stopRenewing(key),
      rollback(error) {
        setCancelled(false);
        setConfirmStop(true);
        setPayProblem(messageOf(error));
      },
    });
    stopKeys.settle(key, outcome.ok ? undefined : outcome.error);
    if (outcome.ok) {
      try {
        setAccount(await getAccount());
      } catch {
        // Renewal is stopped either way; what is shown already says so.
      }
    }
    setBusy(undefined);
  }

  return (
    <div className="flex min-h-dvh flex-col">
      <AppHeader />

      <main className="mx-auto w-full max-w-4xl flex-1 px-5 py-10 sm:px-8 sm:py-14">
        <h1 className="text-[clamp(1.9rem,4.5vw,3rem)] font-bold tracking-tight">Plan and usage</h1>
        <p className="mt-3 max-w-[56ch] text-lg text-moss">What your account includes, and how much of it you have used this month.</p>

        {problem && (
          <div className="mt-6">
            <Notice tone="error">{problem}</Notice>
            <div className="mt-3">
              <Button variant="quiet" onClick={() => setAttempt((n) => n + 1)}>
                Try again
              </Button>
            </div>
          </div>
        )}
        {!account && !problem && (
          <Skeleton what="your plan" className="mt-10 border border-line bg-paper p-5 sm:p-7">
            <div className="flex items-end justify-between gap-4">
              <div className="flex-1">
                <Bone className="h-3 w-20" />
                <Bone className="mt-2 h-8 w-32" />
              </div>
              <Bone className="h-7 w-24" />
            </div>
            <Bone className="mt-4 h-4 w-2/3" />
            <div className="mt-7 grid gap-x-10 gap-y-7 border-t border-line pt-6 md:grid-cols-2">
              {[0, 1].map((i) => (
                <div key={i}>
                  <Bone className="h-4 w-1/3" />
                  <Bone className="mt-3 h-3 w-full" />
                  <Bone className="mt-3 h-3 w-1/2" />
                </div>
              ))}
            </div>
          </Skeleton>
        )}

        {account && plan && (
          <>
            <section aria-label="Your plan" className="mt-10 border border-ink bg-paper p-5 sm:p-7">
              <div className="flex items-baseline justify-between gap-4">
                <h2 className="text-3xl">
                  <span className="block font-sans text-sm font-semibold tracking-normal text-moss">Your plan</span>
                  {plan.name}
                </h2>
                <p className="font-display text-2xl font-bold">
                  {price(plan.price_minor, plan.currency)}
                  {plan.price_minor > 0 && <span className="text-sm text-moss"> a month</span>}
                </p>
              </div>
              {plan.description && <p className="mt-1 text-moss">{plan.description}</p>}
              {paid?.period_end &&
                (paid.cancelled ? (
                  <p className="mt-2 text-sm">
                    Ends on {day.format(new Date(paid.period_end))}. It will not renew, and you will not be charged again.
                  </p>
                ) : (
                  <p className="mt-2 text-sm">
                    Renews on {day.format(new Date(paid.period_end))} for {price(paid.price_minor, paid.currency)}.
                  </p>
                ))}
              {paid && !paid.cancelled && account.payments_enabled && (
                <div className="mt-3">
                  {confirmStop ? (
                    <div className="rounded-control border border-ink p-3.5">
                      <p>
                        Stop renewing the {plan.name} plan?
                        {paid.period_end && ` You keep it until ${day.format(new Date(paid.period_end))}, then move to the free plan.`}
                      </p>
                      <div className="mt-3 flex flex-wrap gap-2">
                        <Button onClick={() => void stop()} disabled={busy !== undefined}>
                          {busy === "stop" ? "Stopping…" : "Stop renewing"}
                        </Button>
                        <Button variant="quiet" onClick={() => setConfirmStop(false)} disabled={busy !== undefined}>
                          Keep the plan
                        </Button>
                      </div>
                    </div>
                  ) : (
                    <button onClick={() => setConfirmStop(true)} className="text-sm font-semibold underline underline-offset-4">
                      Stop renewing
                    </button>
                  )}
                </div>
              )}
              {notice && (
                <div className="mt-4" role="status">
                  <Notice tone="info">{notice}</Notice>
                </div>
              )}
              {payProblem && (
                <div className="mt-4">
                  <Notice tone="error">{payProblem}</Notice>
                </div>
              )}
              {account.plan_ends_at && (
                <p className="mt-2 text-sm">Your {plan.name} plan runs until {day.format(new Date(account.plan_ends_at))}.</p>
              )}

              <div className="mt-7 grid gap-x-10 gap-y-7 border-t border-line pt-6 md:grid-cols-2">
              <Meter
                label="Laptops"
                used={account.usage.devices}
                limit={plan.max_devices}
                unit={plan.max_devices === 1 ? "laptop" : "laptops"}
                note={
                  account.usage.devices >= plan.max_devices
                    ? "To connect another laptop, remove one from the list or change plan."
                    : undefined
                }
              />
              {!account.voice_enabled ? (
                <Notice tone="info">
                  Voice calls are switched off at the moment. The free voice mode in your browser still works.
                </Notice>
              ) : plan.voice_minutes_per_month === 0 ? (
                <div>
                  <h3 className="font-semibold">Voice calls</h3>
                  <p className="mt-1 text-sm text-moss">
                    Not part of the {plan.name} plan. The free voice mode in your browser still works.
                  </p>
                </div>
              ) : (
                <Meter
                  label="Voice calls this month"
                  used={minutesUsed(account.usage.voice_seconds)}
                  limit={plan.voice_minutes_per_month}
                  unit="minutes"
                  note={`Starts again on ${day.format(new Date(account.usage.period_end))}. When the minutes run out, the free voice mode in your browser still works.`}
                />
              )}
              </div>
            </section>

            {account.plans.length > 0 && (
              <section className="mt-12">
                <h2 className="text-2xl">Plans</h2>
                <ul className="mt-4 grid gap-4 md:grid-cols-2">
                  {account.plans.map((p) => {
                    const mine = p.id === plan.id;
                    return (
                      <li key={p.id} className={`flex flex-col border p-5 ${mine ? "border-ink bg-paper" : "border-line"}`}>
                        <div className="flex items-start justify-between gap-4">
                          <h3 className="text-2xl">{p.name}</h3>
                          {mine && <span className="rounded-control bg-signal px-2 py-0.5 text-sm font-semibold">Your plan</span>}
                        </div>
                        <p className="mt-3 font-display text-3xl font-bold">
                          {price(p.price_minor, p.currency)}
                          {p.price_minor > 0 && <span className="font-sans text-base font-normal text-moss"> a month</span>}
                        </p>
                        <ul className="mt-4 flex flex-1 flex-col gap-2 border-t border-line pt-4">
                          {allowance(p).map((line) => (
                            <li key={line} className="flex gap-2.5">
                              <span aria-hidden className="mt-2 size-2 shrink-0 bg-ink" />
                              {line}
                            </li>
                          ))}
                        </ul>
                        {account.payments_enabled && p.price_minor > 0 && !(mine && paid) && (
                          <div className="mt-5">
                            <Button variant="signal" onClick={() => void choose(p)} disabled={busy !== undefined}>
                              {busy === p.id ? "Opening…" : `Get ${p.name}`}
                            </Button>
                          </div>
                        )}
                      </li>
                    );
                  })}
                </ul>
                {account.payments_enabled ? (
                  <p className="mt-4 text-sm text-moss">
                    Paid plans are charged every month through Razorpay until you stop renewing. Card and bank details are
                    entered on Razorpay and never reach us. See the <Link href="/terms" className="underline underline-offset-4">terms</Link>.
                  </p>
                ) : (
                  <p className="mt-4 text-sm">
                    To change plan, write to{" "}
                    <a href={`mailto:${legal.contactEmail}`} className="font-semibold underline underline-offset-4">
                      {legal.contactEmail}
                    </a>{" "}
                    from the email address you sign in with.
                  </p>
                )}
              </section>
            )}

            {/* A new invoice appears when the paid period changes. */}
            <InvoiceList refreshKey={paid?.period_end} />
            {(account.payments_enabled || paid) && <BillingDetails />}
          </>
        )}
      </main>
    </div>
  );
}
