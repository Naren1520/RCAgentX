import { env } from "@/shared/env";
import { supabase } from "@/shared/supabase/client";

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

/** Calls the RCAgentX API as the signed-in user. Throws ApiError on any failure. */
export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const { data } = await supabase().auth.getSession();
  const token = data.session?.access_token;
  if (!token) {
    throw new ApiError("unauthorized", "Your session has ended. Sign in again.", 401);
  }

  let response: Response;
  try {
    response = await fetch(`${env.apiUrl}${path}`, {
      method: init.method ?? "GET",
      headers: {
        Authorization: `Bearer ${token}`,
        ...(init.body !== undefined ? { "Content-Type": "application/json" } : {}),
      },
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
      signal: AbortSignal.timeout(TIMEOUT_MS),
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
