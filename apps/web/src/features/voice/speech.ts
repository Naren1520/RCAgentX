// Turning agent output into something worth hearing, and spoken words into
// commands. Pure functions: no browser APIs, so they can be tested with Node.

const MAX_SPOKEN_CHARS = 600;
const MAX_CHUNK_CHARS = 180;

/**
 * Rewrites an agent reply for reading aloud. Code, tables and links are
 * useless to listen to, so they are replaced with a pointer to the screen,
 * and a long reply is cut at a sentence with a note that the rest is on screen.
 */
export function speakable(text: string): string {
  let sawCode = false;
  let out = text
    .replace(/```[\s\S]*?(```|$)/g, () => {
      sawCode = true;
      return " ";
    })
    .replace(/^\s*\|.*\|\s*$/gm, " ") // table rows
    .replace(/!\[[^\]]*\]\([^)]*\)/g, " ") // images
    .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1") // links keep their text
    .replace(/https?:\/\/\S+/g, "a link")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/^\s{0,3}#{1,6}\s+/gm, "")
    .replace(/^\s*([-*+]|\d+[.)])\s+/gm, "")
    .replace(/(\*\*|__|\*|_|~~)(\S(?:.*?\S)?)\1/g, "$2")
    .replace(/^\s*>\s?/gm, "")
    // A line that ends without punctuation (a heading, a list item) still needs a pause.
    .replace(/([^\s.!?:;,])\s*\n+/g, "$1. ")
    .replace(/\s+/g, " ")
    .trim();

  let cut = false;
  if (out.length > MAX_SPOKEN_CHARS) {
    const head = out.slice(0, MAX_SPOKEN_CHARS);
    const stop = Math.max(head.lastIndexOf(". "), head.lastIndexOf("? "), head.lastIndexOf("! "));
    out = stop > MAX_SPOKEN_CHARS / 3 ? head.slice(0, stop + 1) : head.slice(0, head.lastIndexOf(" ")) + ".";
    cut = true;
  }

  if (cut) return `${out} The rest is on screen.`;
  if (sawCode) return out ? `${out} The code is on screen.` : "The agent sent code. It is on screen.";
  return out;
}

/**
 * Splits text into short pieces at sentence ends. Some browsers stop
 * speaking part-way through a long utterance, so each piece is spoken on its own.
 */
export function chunks(text: string): string[] {
  const sentences = text.match(/[^.!?]+[.!?]*\s*/g) ?? [];
  const out: string[] = [];
  let current = "";
  for (const sentence of sentences) {
    if (current && current.length + sentence.length > MAX_CHUNK_CHARS) {
      out.push(current.trim());
      current = "";
    }
    current += sentence;
    while (current.length > MAX_CHUNK_CHARS) {
      const space = current.lastIndexOf(" ", MAX_CHUNK_CHARS);
      const at = space > 0 ? space : MAX_CHUNK_CHARS;
      out.push(current.slice(0, at).trim());
      current = current.slice(at);
    }
  }
  if (current.trim()) out.push(current.trim());
  return out;
}

export type Heard = { kind: "stop" } | { kind: "end" } | { kind: "prompt"; text: string };

/** A few fixed phrases control the mode; everything else is a prompt for the agent. */
export function interpret(spoken: string): Heard | undefined {
  const text = spoken.trim();
  if (!text) return undefined;
  const plain = text.toLowerCase().replace(/[.!?,]/g, "").trim();
  if (/^(stop|stop it|stop the agent|cancel that|cancel)$/.test(plain)) return { kind: "stop" };
  if (/^(end voice mode|end voice|stop listening|goodbye|hang up)$/.test(plain)) return { kind: "end" };
  return { kind: "prompt", text };
}
