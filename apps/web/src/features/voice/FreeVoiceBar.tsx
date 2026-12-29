"use client";

import { Button, Notice } from "@/shared/ui/controls";
import type { FreeVoicePhase } from "./use-browser-voice";

type Props = {
  live: boolean;
  deviceName?: string;
  phase: FreeVoicePhase;
  hearing: string;
  canListen: boolean;
  notice?: string;
  problem?: string;
  onMute: () => void;
  onInterrupt: () => void;
  onEnd: () => void;
  onClearProblem: () => void;
};

function statusText({ phase, hearing, canListen }: Props): string {
  if (phase === "speaking") return "reading the reply aloud";
  if (phase === "muted") return "microphone off";
  if (phase === "listening") return hearing ? `heard: ${hearing}` : "listening, say what the agent should do";
  return canListen ? "ready" : "replies are read aloud, type to answer";
}

/** The strip under the page header while free voice mode is on. */
export function FreeVoiceBar(props: Props) {
  const { live, problem, notice } = props;
  if (!live && !problem) return null;

  const control = "min-h-9 rounded-control border border-paper/50 px-3 text-sm font-semibold hover:border-paper";

  return (
    <div className="border-b border-line">
      {live && (
        <div className="flex items-center justify-between gap-3 bg-ink px-4 py-2.5 text-paper" role="status">
          <p className="flex min-w-0 items-center gap-3">
            <span
              aria-hidden
              className={`size-2.5 shrink-0 ${props.phase === "speaking" ? "bg-signal" : "outline outline-1 outline-paper"}`}
            />
            <span className="min-w-0 truncate">
              <span className="font-semibold">Free voice with {props.deviceName ?? "your laptop"}</span>
              <span className="text-paper/75">
                {", "}
                {statusText(props)}
              </span>
            </span>
          </p>
          <div className="flex shrink-0 gap-2">
            {props.phase === "speaking" && (
              <button onClick={props.onInterrupt} className={control}>
                Skip
              </button>
            )}
            {props.canListen && props.phase !== "speaking" && (
              <button onClick={props.onMute} aria-pressed={props.phase === "muted"} className={control}>
                {props.phase === "muted" ? "Unmute" : "Mute"}
              </button>
            )}
            <button onClick={props.onEnd} className="min-h-9 rounded-control bg-signal px-3 text-sm font-semibold text-ink">
              End
            </button>
          </div>
        </div>
      )}

      {live && notice && <p className="bg-paper px-4 py-2.5 text-sm text-moss">{notice}</p>}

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
    </div>
  );
}
