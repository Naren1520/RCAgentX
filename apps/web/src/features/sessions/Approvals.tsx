"use client";

import { useState } from "react";
import type { PermissionRequest } from "@/shared/protocol";
import { Button } from "@/shared/ui/controls";

const clock = new Intl.DateTimeFormat(undefined, { hour: "numeric", minute: "2-digit" });

function Request({ request, onAnswer }: { request: PermissionRequest; onAnswer: (allow: boolean) => Promise<void> }) {
  const [sent, setSent] = useState(false);

  async function answer(allow: boolean) {
    setSent(true);
    await onAnswer(allow);
    setSent(false); // still here only if the answer did not get through
  }

  return (
    <li className="rounded-control border border-ink bg-signal-wash p-3.5">
      <p className="font-semibold">The agent wants to use {request.tool}</p>
      {request.summary && <p className="mt-1.5 font-mono text-[0.8rem] break-all">{request.summary}</p>}
      {request.detail && (
        <details className="mt-2 text-sm">
          <summary className="cursor-pointer underline underline-offset-4">Show the full request</summary>
          <pre className="mt-2 max-h-56 overflow-auto rounded-control border border-line bg-paper p-2.5 font-mono text-[0.75rem] whitespace-pre-wrap break-all">
            {request.detail}
          </pre>
        </details>
      )}
      <div className="mt-3 flex flex-wrap items-center gap-2">
        <Button onClick={() => void answer(true)} disabled={sent}>
          Allow
        </Button>
        <Button variant="quiet" onClick={() => void answer(false)} disabled={sent}>
          Do not allow
        </Button>
        <span className="text-sm text-moss">No answer by {clock.format(new Date(request.expires_at))} means no.</span>
      </div>
    </li>
  );
}

/** Actions an agent is waiting for an answer on. */
export function Approvals({
  requests,
  onAnswer,
}: {
  requests: PermissionRequest[];
  onAnswer: (request: PermissionRequest, allow: boolean) => Promise<void>;
}) {
  if (requests.length === 0) return null;
  return (
    <ul className="flex max-h-[45vh] flex-col gap-2 overflow-y-auto border-t border-line px-4 py-3 sm:px-6" aria-label="Waiting for your answer">
      {requests.map((request) => (
        <Request key={request.id} request={request} onAnswer={(allow) => onAnswer(request, allow)} />
      ))}
    </ul>
  );
}
