import assert from "node:assert/strict";
import { test } from "node:test";
import { chunks, interpret, speakable } from "./speech.ts";

test("code blocks are not read aloud", () => {
  const out = speakable("I fixed the bug.\n\n```go\nfunc main() {}\n```\n");
  assert.equal(out, "I fixed the bug. The code is on screen.");
  assert.equal(speakable("```\nonly code\n```"), "The agent sent code. It is on screen.");
  assert.equal(speakable("Here:\n```js\nunfinished block"), "Here: The code is on screen.");
});

test("markdown is spoken as plain sentences", () => {
  const out = speakable("## Summary\n\n- Updated **the parser**\n- See [the docs](https://example.com/x) or https://example.com/y\n\nRun `go test`.");
  assert.equal(out, "Summary. Updated the parser. See the docs or a link. Run go test.");
});

test("tables are skipped", () => {
  assert.equal(speakable("Results:\n| a | b |\n|---|---|\n| 1 | 2 |\nAll passed."), "Results: All passed.");
});

test("long replies are cut at a sentence", () => {
  const out = speakable("This is one sentence. ".repeat(80));
  assert.ok(out.length < 700, String(out.length));
  assert.ok(out.endsWith("sentence. The rest is on screen."), out.slice(-60));
});

test("chunks are short and lose nothing", () => {
  const text = speakable("A fairly ordinary sentence about the work. ".repeat(12));
  const parts = chunks(text);
  assert.ok(parts.length > 1);
  assert.ok(parts.every((p) => p.length <= 180));
  assert.equal(parts.join(" "), text);
  assert.deepEqual(chunks("x".repeat(400)).map((p) => p.length), [180, 180, 40]);
  assert.deepEqual(chunks(""), []);
});

test("spoken commands", () => {
  assert.deepEqual(interpret("Stop."), { kind: "stop" });
  assert.deepEqual(interpret("end voice mode"), { kind: "end" });
  assert.deepEqual(interpret("stop the server and restart it"), { kind: "prompt", text: "stop the server and restart it" });
  assert.equal(interpret("   "), undefined);
});
