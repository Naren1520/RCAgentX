"use client";

import { Button, Notice } from "@/shared/ui/controls";
import type { AssistantState, CallStatus, Snippet } from "./use-call";

const stateLabel: Record<AssistantState, string> = {
  joining: "Assistant is joining",
  listening: "Listening",
  thinking: "Checking your laptop",
  speaking: "Speaking",
};

type Props = {
  status: CallStatus;
  deviceName?: string;
  assistant: AssistantState;
  muted: boolean;
  snippets: Snippet[];
  problem?: string;
  onMute: () => void;
  onEnd: () => void;
  onDismissSnippet: (id: number) => void;
  onClearProblem: () => void;
};

/** The strip under the page header while a call is on, plus anything the assistant put on screen. */
export function CallBar(props: Props) {
  const { status, snippets, problem } = props;
  if (status === "idle" && snippets.length === 0 && !problem) return null;

  return (
    <div className="border-b border-line">
      {status !== "idle" && (
        <div className="flex items-center justify-between gap-3 bg-ink px-4 py-2.5 text-paper" role="status">
          <p className="flex min-w-0 items-center gap-3">
            <span aria-hidden className={`size-2.5 shrink-0 ${props.assistant === "speaking" ? "bg-signal" : "outline outline-1 outline-paper"}`} />
            <span className="min-w-0 truncate">
              <span className="font-semibold">On a call with {props.deviceName ?? "your laptop"}</span>
              <span className="text-paper/75">
                {", "}
                {status === "connecting" ? "connecting" : props.muted ? "you are muted" : stateLabel[props.assistant].toLowerCase()}
              </span>
            </span>
          </p>
          <div className="flex shrink-0 gap-2">
            {status === "live" && (
              <button
                onClick={props.onMute}
                aria-pressed={props.muted}
                className="min-h-9 rounded-control border border-paper/50 px-3 text-sm font-semibold hover:border-paper"
              >
                {props.muted ? "Unmute" : "Mute"}
              </button>
            )}
            <button onClick={props.onEnd} className="min-h-9 rounded-control bg-signal px-3 text-sm font-semibold text-ink">
              End call
            </button>
          </div>
        </div>
      )}

      {problem && (
        <div className="flex items-start gap-3 bg-paper px-4 py-3">
          <div className="flex-1">
            <Notice tone="error">{problem}</Notice>
          </div>
          <Button variant="quiet" onClick={props.onClearProblem}>
            Dismiss
          </Button>
        </div>
      )}

      {snippets.length > 0 && (
        <ul className="max-h-[45dvh] overflow-y-auto bg-paper" aria-label="Shown during the call">
          {snippets.map((snippet) => (
            <li key={snippet.id} className="border-t border-line px-4 py-3 first:border-t-0">
              <div className="flex items-center justify-between gap-3">
                <h3 className="truncate text-base">{snippet.title}</h3>
                <button onClick={() => props.onDismissSnippet(snippet.id)} className="shrink-0 text-sm underline underline-offset-4">
                  Hide
                </button>
              </div>
              <pre className="mt-2 max-h-64 overflow-auto rounded-control border border-line bg-stone p-3 font-mono text-[0.8rem] leading-relaxed whitespace-pre-wrap">
                {snippet.content}
              </pre>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
