/**
 * Returns `next` only if it is a path on this site. Anything else (absolute
 * URLs, protocol-relative URLs, backslash tricks) falls back, so a crafted
 * sign-in link cannot bounce someone to another site.
 */
export function safeNext(next: string | null | undefined, fallback = "/app"): string {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.includes("\\") || next.includes("\n")) {
    return fallback;
  }
  return next;
}
