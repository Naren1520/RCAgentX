/**
 * Idempotency keys: a random id sent with a request that must not take effect
 * twice (a payment, a cancellation, a removal). The API remembers the answer
 * it gave for a key and gives it again if the same key arrives a second time,
 * so repeating a request whose answer was lost on the way back is safe.
 */

/** A new key, as a UUID. Make one per thing the person does, not per render. */
export function newIdempotencyKey(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  // randomUUID only exists on secure pages; build the same shape by hand elsewhere.
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

/**
 * Whether a failed request may still have taken effect on the server: nothing
 * came back (no connection, or it timed out), or the server failed part-way.
 * A clear refusal (a 4xx answer) did not.
 */
export function mayHaveHappened(error: unknown): boolean {
  if (typeof error !== "object" || error === null) return false;
  const { code, status } = error as { code?: unknown; status?: unknown };
  return code === "network" || (typeof status === "number" && status >= 500);
}

/** Hands out the key for one kind of action, and keeps it for a retry of the same attempt. */
export type ActionKeys = {
  /**
   * The key to send now. `what` says what is being asked for (an id, or the
   * values being saved): asking for the same thing again after an unclear
   * failure gets the same key, asking for something else gets a new one.
   */
  for(what?: string): string;
  /**
   * Reports how the request sent with `key` ended. The key is kept only when
   * it failed in a way that may still have taken effect, so that trying again
   * cannot do it twice. Otherwise the next attempt starts with a new key.
   */
  settle(key: string, error?: unknown): void;
};

export function actionKeys(make: () => string = newIdempotencyKey): ActionKeys {
  let held: { what: string; key: string } | undefined;
  return {
    for(what = "") {
      if (held?.what !== what) held = { what, key: make() };
      return held.key;
    },
    settle(key, error) {
      if (held?.key === key && !mayHaveHappened(error)) held = undefined;
    },
  };
}
