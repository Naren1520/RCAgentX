import type { ReactNode } from "react";

const dot = "size-2.5 shrink-0 bg-signal outline outline-1 outline-ink";

function Frame({ title, label, children }: { title: string; label: string; children: ReactNode }) {
  return (
    <figure aria-label={label} className="border border-ink bg-paper">
      <figcaption className="flex items-center gap-2 border-b border-ink px-4 py-2.5 text-sm font-semibold">
        <span aria-hidden className={dot} />
        {title}
      </figcaption>
      {children}
    </figure>
  );
}

const mine = "ml-auto max-w-[85%] rounded-control bg-ink px-3.5 py-2.5 text-paper";
const tool = "border-l-2 border-line pl-3 font-mono text-[0.8rem] text-moss";

/** A real exchange, as it appears in the app. */
export function TranscriptMock() {
  return (
    <Frame title="Work laptop, Claude Code" label="Example conversation with an agent">
      <ol className="flex flex-col gap-4 p-4 text-[0.95rem]">
        <li className={mine}>Did the invoice export get finished?</li>
        <li className={tool}>
          <span className="font-semibold text-ink">Bash</span> go test ./billing/...
        </li>
        <li>
          The export is written and 39 of 41 tests pass. The two failures are both in the currency rounding for JPY
          invoices, which the old code rounded to two decimals.
        </li>
        <li className={mine}>Fix the rounding, then run them again.</li>
        <li className="flex items-center gap-2 text-sm text-moss">
          <span aria-hidden className={dot} />
          Working…
        </li>
      </ol>
    </Frame>
  );
}

/** What a waiting question looks like on the phone. The buttons are part of the picture. */
export function ApprovalMock() {
  return (
    <Frame title="Work laptop is asking" label="Example of an agent asking for permission">
      <div className="p-4">
        <p className="font-semibold">Claude Code wants to run a command</p>
        <p className="mt-3 overflow-x-auto bg-stone px-3 py-2 font-mono text-sm whitespace-nowrap">npm run db:migrate</p>
        <p className="mt-3 text-sm text-moss">In billing-service. It waits four minutes for your answer; no answer means no.</p>
        <div aria-hidden className="mt-4 flex flex-wrap gap-2 text-sm font-semibold">
          <span className="rounded-control bg-signal px-4 py-2">Allow this once</span>
          <span className="rounded-control border border-line bg-paper px-4 py-2">Do not allow</span>
        </div>
      </div>
    </Frame>
  );
}

// Heights of the level bars, as fractions of the row. Fixed so the picture is the same on every visit.
const levels = [0.3, 0.55, 0.9, 0.45, 0.7, 1, 0.6, 0.35, 0.8, 0.5, 0.25, 0.65, 0.4, 0.75, 0.3, 0.55];

export function VoiceMock() {
  return (
    <Frame title="On a call with Work laptop" label="Example of a voice call with an agent">
      <div className="p-4">
        <div aria-hidden className="flex h-12 items-end gap-1 border-b border-line pb-3">
          {levels.map((h, i) => (
            <span key={i} className="w-full bg-ink" style={{ height: `${h * 100}%` }} />
          ))}
        </div>
        <dl className="mt-4 flex flex-col gap-3 text-[0.95rem]">
          <div>
            <dt className="text-sm font-semibold text-moss">You</dt>
            <dd>What happened while I was out?</dd>
          </div>
          <div>
            <dt className="text-sm font-semibold text-moss">RCAgentX</dt>
            <dd>The export is done and two rounding tests were fixed. It is waiting for you to say whether to open a pull request.</dd>
          </div>
        </dl>
      </div>
    </Frame>
  );
}
