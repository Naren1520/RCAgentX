import { env } from "@/shared/env";
import { PROTOCOL_VERSION, type Envelope, type ErrorPayload } from "@/shared/protocol";
import { supabase } from "@/shared/supabase/client";

export type RelayState = "connecting" | "open" | "offline" | "signed-out";

/** A failed request to a laptop, with a message that can be shown as is. */
export class RelayError extends Error {
  constructor(
    public code: string,
    message: string,
  ) {
    super(message);
    this.name = "RelayError";
  }
}

type Pending = { resolve: (env: Envelope) => void; reject: (err: Error) => void; timer: ReturnType<typeof setTimeout> };
type Listener = (env: Envelope) => void;

const REQUEST_TIMEOUT_MS = 20_000;
const CLOSE_UNAUTHORIZED = 4001;

/**
 * The browser's connection to the relay. It signs in with the Supabase access
 * token as its first message, re-sends the token whenever it is refreshed,
 * and reconnects with backoff when the network drops.
 */
export class Relay {
  private ws?: WebSocket;
  private pending = new Map<string, Pending>();
  private listeners = new Set<Listener>();
  private stateListeners = new Set<(s: RelayState) => void>();
  private retry = 0;
  private retryTimer?: ReturnType<typeof setTimeout>;
  private closed = false;
  private counter = 0;
  private generation = 0; // bumped on start/stop so a stale connect() gives up
  private unsubscribeAuth?: () => void;

  state: RelayState = "connecting";

  start() {
    this.closed = false;
    this.retry = 0;
    this.generation += 1;
    const { data } = supabase().auth.onAuthStateChange((event, session) => {
      if (event === "TOKEN_REFRESHED" && session && this.ws?.readyState === WebSocket.OPEN) {
        this.sendRaw({ v: PROTOCOL_VERSION, type: "auth", payload: { token: session.access_token } });
      }
      if (event === "SIGNED_OUT") this.setState("signed-out");
    });
    this.unsubscribeAuth = () => data.subscription.unsubscribe();
    window.addEventListener("online", this.reconnectNow);
    void this.connect();
  }

  stop() {
    this.closed = true;
    this.generation += 1;
    clearTimeout(this.retryTimer);
    this.unsubscribeAuth?.();
    window.removeEventListener("online", this.reconnectNow);
    this.ws?.close();
    this.failAll(new RelayError("closed", "Connection closed."));
  }

  onMessage(fn: Listener) {
    this.listeners.add(fn);
    return () => void this.listeners.delete(fn);
  }

  onState(fn: (s: RelayState) => void) {
    this.stateListeners.add(fn);
    return () => void this.stateListeners.delete(fn);
  }

  /** Sends a request to a laptop and resolves with its reply. */
  request<T>(deviceId: string, type: string, payload?: unknown): Promise<Envelope<T>> {
    return new Promise((resolve, reject) => {
      if (this.ws?.readyState !== WebSocket.OPEN || this.state !== "open") {
        reject(new RelayError("offline", "Not connected yet. Check your connection and try again."));
        return;
      }
      const id = `q${++this.counter}`;
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new RelayError("timeout", "Your laptop did not answer in time. It may be asleep or offline."));
      }, REQUEST_TIMEOUT_MS);
      this.pending.set(id, { resolve: resolve as (env: Envelope) => void, reject, timer });
      this.sendRaw({ v: PROTOCOL_VERSION, type, id, device_id: deviceId, payload });
    });
  }

  /** Sends a message that has no reply, such as "stop". */
  send(deviceId: string, type: string, payload?: unknown) {
    if (this.ws?.readyState === WebSocket.OPEN && this.state === "open") {
      this.sendRaw({ v: PROTOCOL_VERSION, type, device_id: deviceId, payload });
    }
  }

  private reconnectNow = () => {
    if (this.state === "offline") {
      clearTimeout(this.retryTimer);
      this.retry = 0;
      void this.connect();
    }
  };

  private setState(state: RelayState) {
    this.state = state;
    for (const fn of this.stateListeners) fn(state);
  }

  private sendRaw(env: Envelope) {
    if (this.ws?.readyState === WebSocket.OPEN) this.ws.send(JSON.stringify(env));
  }

  private failAll(err: Error) {
    for (const p of this.pending.values()) {
      clearTimeout(p.timer);
      p.reject(err);
    }
    this.pending.clear();
  }

  private async connect() {
    if (this.closed) return;
    const generation = this.generation;
    this.setState(this.retry === 0 ? "connecting" : "offline");

    // getSession refreshes the access token first if it has expired.
    const { data, error } = await supabase().auth.getSession();
    const token = data.session?.access_token;
    if (this.closed || generation !== this.generation) return;
    if (error || !token) {
      this.setState("signed-out");
      return;
    }

    let ws: WebSocket;
    try {
      ws = new WebSocket(`${env.relayUrl}/ws/browser`);
    } catch {
      this.scheduleRetry();
      return;
    }
    this.ws = ws;

    ws.onopen = () => ws.send(JSON.stringify({ v: PROTOCOL_VERSION, type: "auth", id: "auth", payload: { token } }));

    ws.onmessage = (message) => {
      if (this.ws !== ws) return; // a newer connection has replaced this one
      let env: Envelope;
      try {
        env = JSON.parse(String(message.data));
      } catch {
        return; // ignore anything that is not a well formed message
      }
      if (env.type === "auth.ok") {
        this.retry = 0;
        this.setState("open");
      }
      const waiting = env.id ? this.pending.get(env.id) : undefined;
      if (waiting && env.id) {
        this.pending.delete(env.id);
        clearTimeout(waiting.timer);
        if (env.type === "error") {
          const p = env.payload as ErrorPayload | undefined;
          waiting.reject(new RelayError(p?.code ?? "unknown", p?.message ?? "Your laptop reported an error."));
        } else {
          waiting.resolve(env);
        }
      }
      for (const fn of this.listeners) fn(env);
    };

    ws.onclose = async (event) => {
      if (this.ws !== ws) return;
      this.failAll(new RelayError("offline", "The connection dropped. Reconnecting…"));
      if (this.closed) return;
      if (event.code === CLOSE_UNAUTHORIZED) {
        const { data, error } = await supabase().auth.refreshSession();
        if (error || !data.session) {
          this.setState("signed-out");
          return;
        }
      }
      this.scheduleRetry();
    };
  }

  private scheduleRetry() {
    if (this.closed) return;
    this.setState("offline");
    const delay = Math.min(30_000, 1000 * 2 ** this.retry) * (0.5 + Math.random() / 2);
    this.retry += 1;
    this.retryTimer = setTimeout(() => void this.connect(), delay);
  }
}
