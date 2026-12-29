import assert from "node:assert/strict";
import { test } from "node:test";
import { detectSystem, downloadBase } from "./builds.ts";

test("detects desktop systems and ignores phones", () => {
  assert.equal(detectSystem("Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/140"), "windows");
  assert.equal(detectSystem("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605"), "mac");
  assert.equal(detectSystem("Mozilla/5.0 (X11; Linux x86_64) Firefox/140"), "linux");
  assert.equal(detectSystem("Mozilla/5.0 (Linux; Android 15; Pixel 9) Chrome/140 Mobile"), null);
  assert.equal(detectSystem("Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)"), null);
});

test("only accepts an https download address", () => {
  assert.equal(downloadBase("https://github.com/o/r/releases/latest/download/"), "https://github.com/o/r/releases/latest/download");
  assert.equal(downloadBase("http://example.com/files"), null);
  assert.equal(downloadBase("javascript:alert(1)"), null);
  assert.equal(downloadBase("not a url"), null);
  assert.equal(downloadBase(undefined), null);
});
