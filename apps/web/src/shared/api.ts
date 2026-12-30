import { env } from "@/shared/env";
import { supabase } from "@/shared/supabase/client";

export { newIdempotencyKey } from "@/shared/idempotency";

/** An error with a message that is safe and useful to show to the user. */
export class ApiError extends Error {
  constructor(
    public code: string,
    message: string,
    public status = 0,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

const TIMEOUT_MS = 15_000;

type CallInit = {
  method?: string;
  body?: unknown;
  /**
   * Sent as the `Idempotency-Key` header on a request that must not take
   * effect twice. The API answers a repeated key with the answer it gave the
   * first time. Make it with `newIdempotencyKey()`, once per thing the person
   * does, and send the same one again when retrying that same thing.
   */
  idempotencyKey?: string;
};

type RequestInit = CallInit & { headers?: Record<string, string>; timeoutMs?: number };

/** Calls the RCAgentX API as the signed-in user. Throws ApiError on any failure. */
export async function api<T>(path: string, init: CallInit = {}): Promise<T> {
  const { data } = await supabase().auth.getSession();
  const token = data.session?.access_token;
  if (!token) {
    throw new ApiError("unauthorized", "Your session has ended. Sign in again.", 401);
  }
  return request<T>(path, { ...init, headers: { Authorization: `Bearer ${token}` } });
}

/** One call to the RCAgentX API, with whatever headers the caller gives. Throws ApiError on any failure. */
export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response;
  try {
    response = await fetch(`${env.apiUrl}${path}`, {
      method: init.method ?? "GET",
      headers: {
        ...init.headers,
        ...(init.idempotencyKey ? { "Idempotency-Key": init.idempotencyKey } : {}),
        ...(init.body !== undefined ? { "Content-Type": "application/json" } : {}),
      },
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
      signal: AbortSignal.timeout(init.timeoutMs ?? TIMEOUT_MS),
      cache: "no-store",
    });
  } catch (cause) {
    const timedOut = cause instanceof DOMException && cause.name === "TimeoutError";
    throw new ApiError(
      "network",
      timedOut ? "The server took too long to answer. Try again." : "Cannot reach the server. Check your connection and try again.",
    );
  }

  if (response.status === 204) return undefined as T;

  let body: unknown;
  try {
    body = await response.json();
  } catch {
    body = undefined;
  }

  if (!response.ok) {
    const detail = (body as { error?: { code?: string; message?: string } } | undefined)?.error;
    throw new ApiError(
      detail?.code ?? "unknown",
      detail?.message ?? "Something went wrong on our side. Try again in a moment.",
      response.status,
    );
  }
  return body as T;
}

/** The message to show for any thrown value. */
export function messageOf(error: unknown): string {
  return error instanceof ApiError ? error.message : "Something unexpected went wrong. Try again.";
}
