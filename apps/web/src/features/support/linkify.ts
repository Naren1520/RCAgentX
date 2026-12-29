/** The only pages an answer may link to. Anything else stays plain text. */
const pages = ["signup", "login", "download", "pair", "guide", "docs", "contact", "privacy", "terms"];

const pattern = new RegExp(`(^|[\\s(])(/(?:${pages.join("|")}))(?![\\w/-])`, "g");

export type Part = { text: string; href?: string };

/**
 * Splits an answer into plain text and links to our own pages. The assistant
 * writes paths such as /signup; only those exact paths become links, so an
 * answer can never send a visitor to another website.
 */
export function linkify(text: string): Part[] {
  const parts: Part[] = [];
  let last = 0;
  for (const match of text.matchAll(pattern)) {
    const start = match.index + match[1].length;
    if (start > last) parts.push({ text: text.slice(last, start) });
    parts.push({ text: match[2], href: match[2] });
    last = start + match[2].length;
  }
  if (last < text.length) parts.push({ text: text.slice(last) });
  return parts;
}
