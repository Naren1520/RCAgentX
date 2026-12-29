export const topics = ["Help with the product", "My account or billing", "A security report", "Something else"];

export type Message = { name: string; email: string; topic: string; message: string };

/** The mailto link that carries a contact-form message. Line breaks are kept. */
export function buildMailto(to: string, m: Message): string {
  const topic = topics.includes(m.topic) ? m.topic : topics[topics.length - 1];
  const subject = `RCAgentX: ${topic}`;
  const body = `${m.message}\n\nFrom: ${m.name}\nReply to: ${m.email}`;
  // mailto bodies use CRLF line breaks.
  const encode = (s: string) => encodeURIComponent(s.replace(/\r?\n/g, "\r\n"));
  return `mailto:${to}?subject=${encode(subject)}&body=${encode(body)}`;
}
