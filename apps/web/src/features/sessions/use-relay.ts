"use client";

import { useEffect, useState } from "react";
import { Relay, type RelayState } from "./relay";

/** Owns the relay connection for the page and tracks which laptops are online. */
export function useRelay() {
  const [relay] = useState(() => new Relay());
  const [state, setState] = useState<RelayState>("connecting");
  const [online, setOnline] = useState<ReadonlySet<string>>(new Set());

  useEffect(() => {
    const r = relay;
    const offState = r.onState((s) => {
      setState(s);
      if (s !== "open") setOnline(new Set());
    });
    const offMessage = r.onMessage((env) => {
      if (env.type === "auth.ok") {
        setOnline(new Set((env.payload as { online?: string[] })?.online ?? []));
      } else if (env.type === "presence" && env.device_id) {
        const id = env.device_id;
        const isOnline = Boolean((env.payload as { online?: boolean })?.online);
        setOnline((prev) => {
          const next = new Set(prev);
          if (isOnline) next.add(id);
          else next.delete(id);
          return next;
        });
      }
    });
    r.start();
    return () => {
      offState();
      offMessage();
      r.stop();
    };
  }, [relay]);

  return { relay, state, online };
}
