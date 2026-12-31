"use client";

import { useState } from "react";
import type React from "react";
import { Logo } from "@/shared/ui/logo";
import { agents } from "./content";

type Key = { name: string; says: string };

const groups: { id: string; title: string; panel: string; cap: string; keys: Key[] }[] = [
  {
    id: "agents",
    title: "Agents on your laptop",
    panel: "bg-signal text-ink md:col-span-2",
    cap: "bg-paper text-ink shadow-[0_6px_0_var(--color-ink)]",
    keys: [
      ...agents.ready.map((name) => ({ name, says: `${name} is fully supported: read what it did, send tasks and answer its requests.` })),
      ...agents.experimental.map((name) => ({ name, says: `${name} works, and is still experimental.` })),
    ],
  },
  {
    id: "phone",
    title: "From your phone",
    panel: "bg-ink text-paper",
    cap: "bg-paper text-ink shadow-[0_6px_0_var(--color-moss)] hover:bg-signal focus-visible:bg-signal data-[on=true]:bg-signal",
    keys: [
      { name: "Read", says: "See the commands it ran, the files it changed and its own summary." },
      { name: "Send a task", says: "Type the next task and it starts on your laptop, in the same conversation." },
      { name: "Allow or refuse", says: "When the laptop is set to ask first, every command and file change waits for your tap." },
      { name: "Voice call", says: "Call your laptop, hear a short answer and give the next task out loud." },
    ],
  },
  {
    id: "laptop",
    title: "Runs on",
    panel: "bg-paper text-ink",
    cap: "bg-stone text-ink shadow-[0_6px_0_var(--color-ink)] hover:bg-signal focus-visible:bg-signal data-[on=true]:bg-signal",
    keys: [
      { name: "Windows", says: "The laptop app runs on Windows 10 and 11." },
      { name: "macOS", says: "The laptop app runs on Macs with Apple or Intel chips." },
      { name: "Linux", says: "The laptop app runs on Linux." },
      { name: "Any browser", says: "Nothing to install on the phone: the website is the app." },
    ],
  },
];

const resting = "Point at a key, or tap one, to see what it does.";

const marquee = `
@keyframes agent-drift { to { transform: translateX(-100%); } }
.agent-run { animation: agent-drift 22s linear infinite; }
.agent-back { animation-direction: reverse; }
.agent-rows:has(:focus-visible) .agent-run { animation: none; flex-wrap: wrap; justify-content: flex-start; padding-inline: 1.25rem; min-width: 0; flex-shrink: 1; }
.agent-rows:has(:focus-visible) .agent-run[aria-hidden], .agent-rows:has(:focus-visible) .agent-row + .agent-row { display: none; }
@media (prefers-reduced-motion: reduce) {
  .agent-run { flex-wrap: wrap; justify-content: flex-start; padding-inline: 1.25rem; min-width: 0; flex-shrink: 1; }
  .agent-run[aria-hidden], .agent-row + .agent-row { display: none; }
}
`;

export function Hub() {
  const [picked, setPicked] = useState<Key>();

  const cap = (key: Key, style: string, copy = false, hovers = true) => (
    <button
      type="button"
      tabIndex={copy ? -1 : undefined}
      data-on={picked?.name === key.name}
      onPointerEnter={hovers ? () => setPicked(key) : undefined}
      // Only for a mouse: a finger "leaves" as soon as the tap ends.
      onPointerLeave={hovers ? (e) => e.pointerType === "mouse" && setPicked(undefined) : undefined}
      onFocus={() => setPicked(key)}
      onClick={() => setPicked(key)}
      className={`cursor-pointer rounded-xl border-2 border-ink px-3 py-2 font-display text-sm font-bold sm:px-4 sm:py-2.5 sm:text-base transition-[translate,background-color,color] duration-150 active:translate-y-1 ${hovers ? "motion-safe:hover:-translate-y-1.5 motion-safe:data-[on=true]:-translate-y-1.5" : ""} ${style}`}
    >
      {key.name}
    </button>
  );

  return (
    <div className="mx-auto max-w-5xl">
      <div className="grid grid-cols-1 border-2 border-ink md:grid-cols-2" onPointerLeave={() => setPicked(undefined)}>
        {groups.map((group, i) => (
          <section
            key={group.id}
            aria-label={group.title}
            className={`${group.panel} relative min-w-0 border-ink px-5 py-7 sm:px-8 ${i === 0 ? "border-b-2 pb-12 sm:pb-20" : ""} ${i === 1 ? "pt-12 sm:pt-16 max-md:border-b-2 md:border-r-2" : ""} ${i === 2 ? "md:pt-16" : ""}`}
          >
            {i === 0 ? (
              <span
                aria-hidden
                className={`sx sx-spin pointer-events-none absolute bottom-0 left-1/2 z-10 flex size-16 sm:size-24 -translate-x-1/2 translate-y-1/2 items-center justify-center rounded-full border-2 border-ink bg-paper transition-[scale] duration-200 ${picked ? "motion-safe:scale-110" : ""}`}
              >
                <Logo className="size-8 sm:size-12" />
              </span>
            ) : null}
            <h3 className="font-mono text-sm">{group.title}</h3>
            {group.id === "agents" ? (
              <div className="agent-rows -mx-5 mt-3 flex flex-col sm:-mx-8">
                <style>{marquee}</style>
                {[0, 5, 10].map((start) => [...group.keys.slice(start), ...group.keys.slice(0, start)]).map((row, r) => (
                  <div key={r} className="agent-row flex overflow-x-clip py-2">
                    {[false, true].map((copy) => (
                      <ul
                        key={String(copy)}
                        aria-hidden={copy || undefined}
                        className={`agent-run flex shrink-0 gap-2 pr-2 sm:gap-3 sm:pr-3 ${r === 1 ? "agent-back" : ""}`}
                      >
                        {row.map((key) => (
                          <li key={key.name} className="whitespace-nowrap">
                            {cap(key, group.cap, copy, false)}
                          </li>
                        ))}
                      </ul>
                    ))}
                  </div>
                ))}
              </div>
            ) : (
              <ul className="sx sx-rise mt-5 grid grid-cols-2 gap-x-3 gap-y-4 sm:flex sm:flex-wrap" style={{ "--sx-distance": `${3 + i * 2}rem` } as React.CSSProperties}>
                {group.keys.map((key) => (
                  <li key={key.name} className="*:h-full *:w-full">{cap(key, group.cap)}</li>
                ))}
              </ul>
            )}
          </section>
        ))}
      </div>
      <p aria-live="polite" className="mt-5 min-h-14 text-center text-base text-moss sm:min-h-7 sm:text-lg">
        {picked ? (
          <>
            <b className="text-ink">{picked.name}.</b> {picked.says}
          </>
        ) : (
          resting
        )}
      </p>
    </div>
  );
}
