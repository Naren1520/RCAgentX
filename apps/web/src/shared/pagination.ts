/** One page of a list, and where the next one starts. `nextCursor` is null on the last page. */
export type Page<T> = { items: T[]; nextCursor: string | null };

/** The cursor a response carries. An older server sends none: that means there is no more. */
export function cursorOf(value: unknown): string | null {
  return typeof value === "string" && value !== "" ? value : null;
}

/** The query string for one page of a list. */
export function pageQuery(limit: number, cursor?: string | null): string {
  return `?limit=${limit}${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ""}`;
}

/** `list` followed by the items of `more` that are not in it yet. */
export function appendUnique<T>(list: readonly T[], more: readonly T[], keyOf: (item: T) => string): T[] {
  const seen = new Set(list.map(keyOf));
  const result = [...list];
  for (const item of more) {
    const key = keyOf(item);
    if (seen.has(key)) continue;
    seen.add(key);
    result.push(item);
  }
  return result;
}

/**
 * Reads a whole list by following its pages to the end. For lists that are
 * known to be short. It stops rather than loop for ever if the server repeats
 * a cursor, and after `maxPages` pages.
 */
export async function collectPages<T>(
  fetchPage: (cursor?: string) => Promise<Page<T>>,
  keyOf: (item: T) => string,
  maxPages = 20,
): Promise<T[]> {
  let all: T[] = [];
  let cursor: string | undefined;
  const followed = new Set<string>();
  for (let i = 0; i < maxPages; i++) {
    const page = await fetchPage(cursor);
    all = appendUnique(all, page.items, keyOf);
    if (!page.nextCursor || followed.has(page.nextCursor)) break;
    followed.add(page.nextCursor);
    cursor = page.nextCursor;
  }
  return all;
}
