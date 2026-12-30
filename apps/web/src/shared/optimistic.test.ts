import assert from "node:assert/strict";
import { test } from "node:test";
import { optimistic, takeOut } from "./optimistic.ts";

type Row = { id: string };
const rows = (...ids: string[]): Row[] => ids.map((id) => ({ id }));
const ids = (list: readonly Row[]) => list.map((row) => row.id).join("");
const idOf = (row: Row) => row.id;

test("taking an item out leaves the rest in order", () => {
  const removal = takeOut(rows("a", "b", "c"), idOf, "b");
  assert.equal(removal?.item.id, "b");
  assert.equal(ids(removal!.next), "ac");
});

test("taking out something that is not there does nothing", () => {
  assert.equal(takeOut(rows("a"), idOf, "z"), undefined);
});

test("an item goes back to the position it had", () => {
  for (const id of ["a", "b", "c"]) {
    const removal = takeOut(rows("a", "b", "c"), idOf, id)!;
    assert.equal(ids(removal.restore(removal.next)), "abc");
  }
});

test("an item goes back in the right place when the list changed meanwhile", () => {
  const removal = takeOut(rows("a", "b", "c", "d"), idOf, "c")!;
  assert.equal(ids(removal.restore(rows("a", "d", "e"))), "acde"); // b went away: after a
  assert.equal(ids(removal.restore(rows("x", "a", "b", "d"))), "xabcd"); // x arrived first
  assert.equal(ids(removal.restore(rows("d"))), "cd"); // nothing that was before it is left
  assert.equal(ids(removal.restore([])), "c");
});

test("an item that is already back is not added twice", () => {
  const removal = takeOut(rows("a", "b"), idOf, "b")!;
  assert.equal(ids(removal.restore(rows("a", "b"))), "ab");
});

test("restoring does not change the list it is given", () => {
  const removal = takeOut(rows("a", "b"), idOf, "a")!;
  const current = rows("b");
  removal.restore(current);
  assert.equal(ids(current), "b");
});

test("an action that works is applied and not rolled back", async () => {
  const log: string[] = [];
  const outcome = await optimistic({
    apply: () => log.push("apply"),
    run: async () => {
      log.push("run");
      return 7;
    },
    rollback: () => log.push("rollback"),
  });
  assert.deepEqual(outcome, { ok: true, value: 7 });
  assert.deepEqual(log, ["apply", "run"]);
});

test("an action that fails is rolled back with its error", async () => {
  const log: string[] = [];
  const failure = new Error("no");
  const outcome = await optimistic({
    apply: () => log.push("apply"),
    run: async () => {
      throw failure;
    },
    rollback: (error) => log.push(error === failure ? "rollback with the error" : "rollback"),
  });
  assert.deepEqual(outcome, { ok: false, error: failure });
  assert.deepEqual(log, ["apply", "rollback with the error"]);
});

test("the result shows before the work has finished", async () => {
  let shown = false;
  let seenDuringRun = false;
  await optimistic({
    apply: () => {
      shown = true;
    },
    run: async () => {
      seenDuringRun = shown;
    },
    rollback: () => {},
  });
  assert.equal(seenDuringRun, true);
});
