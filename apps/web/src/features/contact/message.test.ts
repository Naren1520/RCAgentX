import assert from "node:assert/strict";
import { test } from "node:test";

import { buildMailto, topics } from "./message.ts";

const base = { name: "Asha", email: "asha@example.com", topic: topics[0], message: "It stopped.\nSecond line & more?" };

test("the link is addressed to us and carries the message", () => {
  const link = buildMailto("help@example.com", base);
  assert.ok(link.startsWith("mailto:help@example.com?subject="));
  const params = new URLSearchParams(link.split("?")[1]);
  assert.equal(params.get("subject"), "RCAgentX: Help with the product");
  assert.equal(params.get("body"), "It stopped.\r\nSecond line & more?\r\n\r\nFrom: Asha\r\nReply to: asha@example.com");
});

test("what a visitor types cannot add recipients or headers", () => {
  const link = buildMailto("help@example.com", { ...base, message: "hi&cc=evil@example.com\nBcc: x@example.com", name: "A?bcc=y@example.com" });
  const params = new URLSearchParams(link.split("?")[1]);
  assert.deepEqual([...params.keys()], ["subject", "body"]);
  assert.equal(link.split("?").length, 2);
});

test("an unknown topic falls back to the last one", () => {
  const link = buildMailto("help@example.com", { ...base, topic: "Free money\r\nBcc: x@example.com" });
  assert.equal(new URLSearchParams(link.split("?")[1]).get("subject"), "RCAgentX: Something else");
});
