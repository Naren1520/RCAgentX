"use client";

import { Bone, Skeleton } from "@/shared/ui/skeleton";
import { useEffect, useRef } from "react";
import type { SessionEvent } from "@/shared/protocol";

function Entry({ event }: { event: SessionEvent }) {
  switch (event.kind) {
    case "user":
      return (
        <li className="ml-auto max-w-[85%] rounded-control bg-ink px-3.5 py-2.5 whitespace-pre-wrap text-paper">{event.text}</li>
      );
    case "assistant":
      return <li className="max-w-[70ch] whitespace-pre-wrap break-words">{event.text}</li>;
    case "tool":
      return (
        <li className="flex gap-2 border-l-2 border-line pl-3 font-mono text-[0.8rem] text-moss">
          <span className="shrink-0 font-semibold text-ink">{event.tool}</span>
          <span className="truncate">{event.text}</span>
        </li>
      );
    case "error":
      return (
        <li role="alert" className="rounded-control border-l-4 border-rust bg-rust-wash px-3 py-2.5 text-sm whitespace-pre-wrap text-rust">
          {event.text}
        </li>
      );
    case "approval":
      return <li className="border-l-2 border-ink pl-3 text-sm break-words">{event.text}</li>;
    case "result":
      return (
        <li className="flex items-center gap-3 text-sm text-moss">
          <span className="h-px flex-1 bg-line" />
          {event.text}
          <span className="h-px flex-1 bg-line" />
        </li>
      );
  }
}

/**
 * A message the person has just sent, shown before the laptop's own record of
 * it arrives. It is dimmed until the laptop has accepted it (`sent`).
 */
export type Outgoing = { id: number; text: string; sent?: boolean };

export function Transcript({
  events,
  working,
  waiting,
  sending,
}: {
  events: SessionEvent[];
  working: boolean;
  waiting: boolean;
  sending?: Outgoing;
}) {
  const end = useRef<HTMLDivElement>(null);
  const last = events.at(-1)?.seq;

  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [last, working, waiting, sending?.id]);

  return (
    <div className="flex-1 overflow-y-auto px-4 py-5 sm:px-6" aria-live="polite">
      {events.length === 0 && !working && !sending && (
        <Skeleton what="this conversation" className="flex flex-col gap-4">
          <Bone className="ml-auto h-10 w-3/5" />
          <Bone className="h-4 w-4/5" />
          <Bone className="h-4 w-2/3" />
          <Bone className="h-4 w-1/2" />
        </Skeleton>
      )}
      <ol className="flex flex-col gap-4">
        {events.map((event) => (
          <Entry key={event.seq} event={event} />
        ))}
        {sending && (
          <li
            className={`ml-auto max-w-[85%] rounded-control bg-ink px-3.5 py-2.5 whitespace-pre-wrap text-paper ${
              sending.sent ? "" : "opacity-60"
            }`}
          >
            {sending.text}
            {!sending.sent && <span className="sr-only"> (sending)</span>}
          </li>
        )}
        {working && (
          <li className="flex items-center gap-2 text-sm text-moss">
            <span aria-hidden className="size-2.5 animate-pulse bg-signal outline outline-1 outline-ink" />
            {waiting ? "Waiting for your answer below…" : "Working…"}
          </li>
        )}
      </ol>
      <div ref={end} />
    </div>
  );
}
