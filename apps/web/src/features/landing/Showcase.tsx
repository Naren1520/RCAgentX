"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";

type Answer = "allowed" | "refused" | undefined;

const slides = [
  {
    id: "see",
    title: "See what got done",
    body: "Read the commands it ran, the files it touched and its own summary. Type the next task and it starts on your laptop, in the same conversation.",
  },
  {
    id: "approve",
    title: "Say yes or no first",
    body: "Set the laptop to ask first and every command or file change waits for you. If you do not answer in four minutes, the answer is no.",
  },
  {
    id: "call",
    title: "Or just call and ask",
    body: "Talk to your laptop, hear a short answer and give the next task out loud. A call can start work, but approving an action always takes a tap.",
  },
];

const ink = "var(--color-ink)";
const paper = "var(--color-paper)";
const signal = "var(--color-signal)";

function Screw({ className }: { className: string }) {
  return (
    <svg aria-hidden viewBox="0 0 24 24" className={`absolute size-4 sm:size-6 ${className}`}>
      <circle cx="12" cy="12" r="10" fill={paper} stroke={ink} strokeWidth="2.5" />
      <path d="M8 8l8 8M16 8l-8 8" stroke={ink} strokeWidth="2.5" />
    </svg>
  );
}

/** The contraption around a screen: a lopsided plate with a cog, a lamp, a cable and screws. */
function Machine({ children }: { children: ReactNode }) {
  return (
    <div className="relative px-4 py-8 sm:px-12 sm:py-12">
      <svg aria-hidden viewBox="0 0 100 100" className="absolute -top-1 left-[12%] size-16 sm:size-24">
        <path
          d="M43 4h14l2 13 9 4 11-8 10 10-8 11 4 9 13 2v14l-13 2-4 9 8 11-10 10-11-8-9 4-2 13H43l-2-13-9-4-11 8-10-10 8-11-4-9-13-2V45l13-2 4-9-8-11 10-10 11 8 9-4z"
          fill={ink}
        />
        <circle cx="50" cy="52" r="15" fill={signal} />
      </svg>
      <div className="absolute inset-x-0 inset-y-4 bg-signal [clip-path:polygon(3%_0,97%_2%,96%_44%,100%_46%,98%_96%,64%_94%,63%_100%,5%_97%,6%_62%,0_60%)]" />
      <svg aria-hidden viewBox="0 0 40 110" className="absolute top-2 right-0 h-20 sm:-right-3 sm:h-28">
        <path d="M8 58a12 12 0 0 1 24 0v26H8z" fill={paper} stroke={ink} strokeWidth="3" transform="translate(0 -24)" />
        <path d="M3 60h34v12H3zM20 72v24H0" fill="none" stroke={ink} strokeWidth="5" />
      </svg>
      <svg aria-hidden viewBox="0 0 160 60" className="absolute -bottom-3 left-0 h-10 sm:h-14">
        <path d="M0 40h90c30 0 20-30 50-30h20" fill="none" stroke={ink} strokeWidth="14" />
        <path d="M0 40h90c30 0 20-30 50-30h20" fill="none" stroke={paper} strokeWidth="8" strokeDasharray="10 3" />
        <path d="M28 28v24M52 28v24" stroke={ink} strokeWidth="6" />
      </svg>
      <Screw className="top-[45%] left-1 sm:left-3" />
      <Screw className="top-[60%] right-1 sm:right-3" />
      <Screw className="bottom-5 left-[58%] sm:bottom-6" />
      <div className="relative border-2 border-ink p-1.5 sm:p-2.5">{children}</div>
    </div>
  );
}

function Screen({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="flex h-[24rem] flex-col bg-ink text-left font-mono text-[0.72rem] text-line sm:text-sm">
      <div className="flex items-center gap-1.5 border-b border-moss px-3 py-2 text-xs">
        <span aria-hidden className="size-2 rounded-full bg-moss" />
        <span aria-hidden className="size-2 rounded-full bg-moss" />
        <span aria-hidden className="size-2 rounded-full bg-moss" />
        <span className="ml-2 truncate">{title}</span>
        <span className="ml-auto whitespace-nowrap">Your Agent</span>
      </div>
      <div className="flex min-h-0 flex-1 flex-col gap-2.5 overflow-y-auto p-3 sm:p-5">{children}</div>
    </div>
  );
}

function Step({ children }: { children: ReactNode }) {
  return (
    <p className="flex gap-2.5">
      <span aria-hidden className="mt-[0.45em] size-2 shrink-0 rounded-full bg-signal" />
      <span className="min-w-0">{children}</span>
    </p>
  );
}

// Level bars of the call, as fractions of the row. Fixed so the picture is the same on every visit.
const levels = [0.3, 0.55, 0.9, 0.45, 0.7, 1, 0.6, 0.35, 0.8, 0.5, 0.25, 0.65, 0.4, 0.75, 0.3, 0.55, 0.85, 0.4];

function ScreenFor({ id, answer, onAnswer }: { id: string; answer: Answer; onAnswer: (a: Answer) => void }) {
  if (id === "see") {
    return (
      <Screen title="~/billing-service">
        <p className="text-paper">&gt; did the invoice export get finished? (sent from your phone)</p>
        <Step>
          <b className="text-paper">Bash</b> go test ./billing/...
          <br />
          <span className="text-signal">39 passed, 2 failed</span> in JPY rounding
        </Step>
        <Step>
          <b className="text-paper">Update</b> (billing/money.go)
        </Step>
        <div className="whitespace-pre-wrap">
          <p className="bg-rust/45 px-2 py-1 text-paper">- return round(amount, 2)</p>
          <p className="bg-moss/60 px-2 py-1 text-paper">+ return round(amount, decimals(currency))</p>
        </div>
        <Step>
          <b className="text-paper">Bash</b> <span className="text-signal">41 passed</span>
        </Step>
        <Step>Fixed. Open a pull request?</Step>
      </Screen>
    );
  }
  if (id === "approve") {
    return (
      <Screen title="~/billing-service">
        <p className="text-paper">&gt; apply the new invoice columns</p>
        <Step>
          <b className="text-paper">Bash</b> npm run db:migrate
        </Step>
        <div className="border border-signal p-3 font-sans text-sm">
          <p className="font-semibold text-paper">Asking on your phone</p>
          <div aria-live="polite">
            {answer ? (
              <>
                <p className="mt-2 text-signal">{answer === "allowed" ? "Allowed once. Running…" : "Not allowed. Nothing ran."}</p>
                <button type="button" onClick={() => onAnswer(undefined)} className="min-h-11 cursor-pointer underline underline-offset-4 focus-visible:outline-signal">
                  Ask again
                </button>
              </>
            ) : (
              <div className="mt-3 flex flex-wrap gap-2 font-semibold">
                <button type="button" onClick={() => onAnswer("allowed")} className="min-h-11 cursor-pointer rounded-control bg-signal px-4 text-ink focus-visible:outline-paper">
                  Allow this once
                </button>
                <button type="button" onClick={() => onAnswer("refused")} className="min-h-11 cursor-pointer rounded-control border border-line px-4 text-paper focus-visible:outline-signal">
                  Do not allow
                </button>
              </div>
            )}
          </div>
        </div>
      </Screen>
    );
  }
  return (
    <Screen title="On a call with Work laptop">
      <div aria-hidden className="flex h-24 shrink-0 items-center gap-1">
        {levels.map((h, i) => (
          <span key={i} className="w-full rounded-full bg-signal" style={{ height: `${h * 100}%` }} />
        ))}
      </div>
      <p className="text-paper">&gt; what happened while I was out?</p>
      <Step>The export is done and two rounding tests are fixed.</Step>
      <Step>It is waiting for you to say whether to open a pull request.</Step>
    </Screen>
  );
}

const arrow =
  "absolute top-1/2 z-30 flex size-11 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border-2 border-ink bg-paper " +
  "text-xl font-bold hover:bg-signal sm:size-14";

/** A self-advancing carousel of three machines, one per thing you can do from the phone. */
export function Showcase() {
  const [index, setIndex] = useState(0);
  const [answer, setAnswer] = useState<Answer>();
  const [held, setHeld] = useState(false);
  const current = slides[index];

  // Moves on by itself, and waits while someone is pointing at it or using it.
  // With reduced motion it stays where it is.
  useEffect(() => {
    if (held || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const timer = setTimeout(() => setIndex((i) => (i + 1) % slides.length), 5000);
    return () => clearTimeout(timer);
  }, [index, held]);

  // The mouse wheel steps through the machines. At the first and last one the
  // wheel is left alone, so the page scrolls on and nobody gets stuck here.
  const stage = useRef<HTMLDivElement>(null);
  const turnedAt = useRef(0);
  useEffect(() => {
    const el = stage.current;
    if (!el) return;
    function wheel(event: WheelEvent) {
      const delta = Math.abs(event.deltaX) > Math.abs(event.deltaY) ? event.deltaX : event.deltaY;
      const next = index + Math.sign(delta);
      if (event.ctrlKey || !delta || next < 0 || next >= slides.length) return;
      event.preventDefault();
      // One flick sends many events; take one step for each.
      if (event.timeStamp - turnedAt.current < 700) return;
      turnedAt.current = event.timeStamp;
      setIndex(next);
    }
    // Not React's onWheel: that one cannot stop the page from scrolling.
    el.addEventListener("wheel", wheel, { passive: false });
    return () => el.removeEventListener("wheel", wheel);
  }, [index]);

  // Dragging sideways, by mouse or finger, turns it too.
  const dragFrom = useRef<number | null>(null);
  function drop(x: number) {
    if (dragFrom.current === null) return;
    const moved = x - dragFrom.current;
    dragFrom.current = null;
    if (Math.abs(moved) > 50) setIndex((i) => (i - Math.sign(moved) + slides.length) % slides.length);
  }

  return (
    <div
      role="region"
      aria-roledescription="carousel"
      aria-label="What you can do from your phone"
      onPointerEnter={() => setHeld(true)}
      onPointerLeave={() => setHeld(false)}
      onFocus={() => setHeld(true)}
      onBlur={() => setHeld(false)}
    >
      <div
        ref={stage}
        className="relative cursor-grab touch-pan-y overflow-hidden py-6 select-none active:cursor-grabbing"
        onPointerDown={(e) => {
          // A press on a button is a click, not the start of a drag.
          if (e.button !== 0 || (e.target as Element).closest("button")) return;
          dragFrom.current = e.clientX;
          e.currentTarget.setPointerCapture(e.pointerId);
        }}
        onPointerUp={(e) => drop(e.clientX)}
        onPointerCancel={() => {
          dragFrom.current = null;
        }}
      >
        <div className="grid justify-items-center">
          {slides.map((slide, i) => {
            // With three slides, each is either in front, waiting on the right or waiting on the left.
            const place = (i - index + slides.length) % slides.length;
            const position = place === 0 ? "z-10" : place === 1 ? "translate-x-[88%] scale-[0.8] rotate-6" : "-translate-x-[88%] scale-[0.8] -rotate-6";
            return (
              <div
                key={slide.id}
                inert={place !== 0}
                className={`col-start-1 row-start-1 w-full max-w-[46rem] px-2 transition-transform duration-500 ease-out ${position}`}
              >
                <Machine>
                  <ScreenFor id={slide.id} answer={answer} onAnswer={setAnswer} />
                </Machine>
              </div>
            );
          })}
        </div>
        <button type="button" aria-label="Previous" onClick={() => setIndex((i) => (i + slides.length - 1) % slides.length)} className={`${arrow} left-2 lg:left-[calc(50%-29rem)]`}>
          <span aria-hidden>‹</span>
        </button>
        <button type="button" aria-label="Next" onClick={() => setIndex((i) => (i + 1) % slides.length)} className={`${arrow} right-2 lg:right-[calc(50%-29rem)]`}>
          <span aria-hidden>›</span>
        </button>
      </div>
      <div className="mx-auto grid max-w-4xl gap-4 px-5 pt-4 md:min-h-32 md:grid-cols-2 md:gap-0">
        <h2 className="text-3xl sm:text-4xl md:border-r md:border-line md:pr-8 md:text-right">{current.title}</h2>
        <p className="max-w-[48ch] text-left text-moss md:pl-8">{current.body}</p>
      </div>
    </div>
  );
}
