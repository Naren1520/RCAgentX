import assert from "node:assert/strict";
import { test } from "node:test";
import { minutesUsed, percent, price } from "./format.ts";

test("prices are shown in the currency's own units", () => {
  assert.equal(price(0, "INR", "en-IN"), "Free");
  assert.equal(price(49900, "INR", "en-IN"), "₹499");
  assert.equal(price(49950, "INR", "en-IN"), "₹499.50");
  assert.equal(price(1200, "USD", "en-US"), "$12");
  assert.equal(price(500, "JPY", "en-US"), "¥500"); // yen has no smaller unit
  assert.equal(price(1234, "???", "en-US"), "12.34 ???");
});

test("a started minute counts as used", () => {
  assert.equal(minutesUsed(0), 0);
  assert.equal(minutesUsed(1), 1);
  assert.equal(minutesUsed(60), 1);
  assert.equal(minutesUsed(61), 2);
  assert.equal(minutesUsed(-5), 0);
});

test("meters stay between empty and full", () => {
  assert.equal(percent(0, 10), 0);
  assert.equal(percent(5, 10), 50);
  assert.equal(percent(15, 10), 100);
  assert.equal(percent(0, 0), 100);
});
