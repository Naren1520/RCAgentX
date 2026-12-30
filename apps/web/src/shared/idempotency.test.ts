import assert from "node:assert/strict";
import { test } from "node:test";
import { actionKeys, mayHaveHappened, newIdempotencyKey } from "./idempotency.ts";

/** Keys "k1", "k2", ... so a test can tell them apart. */
function counter() {
  let n = 0;
  return () => `k${++n}`;
}

test("a new key is a UUID and differs each time", () => {
  const a = newIdempotencyKey();
  const b = newIdempotencyKey();
  assert.match(a, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.notEqual(a, b);
});

test("only failures with no clear answer may have happened", () => {
  assert.equal(mayHaveHappened({ code: "network", status: 0 }), true);
  assert.equal(mayHaveHappened({ code: "unknown", status: 503 }), true);
  assert.equal(mayHaveHappened({ code: "invalid", status: 422 }), false);
  assert.equal(mayHaveHappened({ code: "not_found", status: 404 }), false);
  assert.equal(mayHaveHappened(new Error("anything else")), false);
  assert.equal(mayHaveHappened(undefined), false);
});

test("a retry after a network error sends the same key", () => {
  const keys = actionKeys(counter());
  const first = keys.for("laptop-1");
  keys.settle(first, { code: "network" });
  assert.equal(keys.for("laptop-1"), first);
});

test("a retry after a server error sends the same key", () => {
  const keys = actionKeys(counter());
  const first = keys.for();
  keys.settle(first, { code: "unknown", status: 500 });
  assert.equal(keys.for(), first);
});

test("success, or a clear refusal, ends the attempt", () => {
  const keys = actionKeys(counter());
  const first = keys.for("a");
  keys.settle(first);
  const second = keys.for("a");
  assert.notEqual(second, first);
  keys.settle(second, { code: "invalid", status: 400 });
  assert.notEqual(keys.for("a"), second);
});

test("asking for something else gets a new key, even after a network error", () => {
  const keys = actionKeys(counter());
  const first = keys.for('{"name":"A"}');
  keys.settle(first, { code: "network" });
  assert.notEqual(keys.for('{"name":"B"}'), first);
});

test("an older request finishing does not drop the key of a newer one", () => {
  const keys = actionKeys(counter());
  const first = keys.for("a");
  const second = keys.for("b");
  keys.settle(first);
  keys.settle(second, { code: "network" });
  assert.equal(keys.for("b"), second);
});
