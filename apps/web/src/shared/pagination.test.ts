import assert from "node:assert/strict";
import { test } from "node:test";
import { appendUnique, collectPages, cursorOf, pageQuery, type Page } from "./pagination.ts";

const same = (value: string) => value;

test("a missing or empty cursor means there is no more", () => {
  assert.equal(cursorOf("abc"), "abc");
  assert.equal(cursorOf(null), null);
  assert.equal(cursorOf(undefined), null);
  assert.equal(cursorOf(""), null);
});

test("the cursor is escaped in the address", () => {
  assert.equal(pageQuery(20), "?limit=20");
  assert.equal(pageQuery(20, null), "?limit=20");
  assert.equal(pageQuery(50, "a+b/c="), "?limit=50&cursor=a%2Bb%2Fc%3D");
});

test("a later page is added without repeating what is already listed", () => {
  assert.deepEqual(appendUnique(["a", "b"], ["b", "c", "c"], same), ["a", "b", "c"]);
  assert.deepEqual(appendUnique([], [], same), []);
});

test("every page is read, in order, until there is no cursor", async () => {
  const pages: Record<string, Page<string>> = {
    start: { items: ["a", "b"], nextCursor: "2" },
    "2": { items: ["c"], nextCursor: "3" },
    "3": { items: ["d"], nextCursor: null },
  };
  const asked: (string | undefined)[] = [];
  const all = await collectPages(async (cursor) => {
    asked.push(cursor);
    return pages[cursor ?? "start"];
  }, same);
  assert.deepEqual(all, ["a", "b", "c", "d"]);
  assert.deepEqual(asked, [undefined, "2", "3"]);
});

test("a server that repeats a cursor does not cause an endless loop", async () => {
  let calls = 0;
  const all = await collectPages(async () => {
    calls += 1;
    return { items: [`item ${calls}`], nextCursor: "again" };
  }, same);
  assert.equal(calls, 2);
  assert.deepEqual(all, ["item 1", "item 2"]);
});

test("reading stops at the page limit", async () => {
  let calls = 0;
  await collectPages(
    async () => {
      calls += 1;
      return { items: [], nextCursor: `page ${calls + 1}` };
    },
    same,
    3,
  );
  assert.equal(calls, 3);
});

test("a failed page fails the whole read", async () => {
  await assert.rejects(
    collectPages(async (cursor) => {
      if (cursor) throw new Error("page two failed");
      return { items: ["a"], nextCursor: "2" };
    }, same),
    /page two failed/,
  );
});
