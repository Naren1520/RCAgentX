import assert from "node:assert/strict";
import { test } from "node:test";

import { linkify } from "./linkify.ts";

test("paths to our own pages become links", () => {
  assert.deepEqual(linkify("Go to /signup, then open /download."), [
    { text: "Go to " },
    { text: "/signup", href: "/signup" },
    { text: ", then open " },
    { text: "/download", href: "/download" },
    { text: "." },
  ]);
  assert.deepEqual(linkify("/guide"), [{ text: "/guide", href: "/guide" }]);
});

test("nothing else becomes a link", () => {
  for (const text of [
    "See https://evil.example/login for more",
    "Open //evil.example/signup",
    "The file is at src/docs/readme",
    "Try /admin or /signupnow or /docs/secret",
    "javascript:alert(1)",
  ]) {
    assert.ok(linkify(text).every((part) => part.href === undefined), text);
  }
});

test("the text is unchanged when put back together", () => {
  const text = "1. Open /login\n2. (see /docs) done";
  assert.equal(linkify(text).map((p) => p.text).join(""), text);
});
