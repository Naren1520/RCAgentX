import assert from "node:assert/strict";
import { test } from "node:test";
import { amount, invoiceDate, rate } from "./format.ts";
import { stateLabel, states } from "./states.ts";

test("amounts always show their decimals", () => {
  assert.equal(amount(49900, "INR"), "₹499.00");
  assert.equal(amount(380550, "INR"), "₹3,805.50");
  assert.equal(amount(0, "INR"), "₹0.00");
});

test("rates drop needless zeros", () => {
  assert.equal(rate(18), "18%");
  assert.equal(rate(9), "9%");
  assert.equal(rate(0.25), "0.25%");
});

test("invoice dates use Indian time", () => {
  // 19:00 UTC on 31 March is already 1 April in India.
  assert.equal(invoiceDate("2027-03-31T19:00:00Z"), "1 April 2027");
});

test("state codes are unique two-digit codes", () => {
  assert.equal(new Set(states.map((s) => s.code)).size, states.length);
  for (const s of states) assert.match(s.code, /^[0-9]{2}$/);
  assert.equal(stateLabel("29"), "Karnataka (29)");
  assert.equal(stateLabel(""), "");
  assert.equal(stateLabel("97"), "97");
});
