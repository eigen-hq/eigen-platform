import assert from "node:assert/strict";
import { test } from "node:test";

const store: Record<string, string> = {};
const own = { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => void (store[k] = v), removeItem: (k: string) => void delete store[k] };
Object.assign(globalThis, { sessionStorage: new Proxy(store, { get: (_, k) => own[k as keyof typeof own] }) });
const { boxOf, forgetDrafts, keep, recall } = await import("../src/lib/draft.ts");

test("what someone wrote is theirs until it is sent, and gone with their sign-out (E-1056)", () => {
  const [dock, task] = [boxOf("anna", "dock", ""), boxOf("anna", "page", "ask-1")];
  keep(dock, "Please move the wiki");
  keep(task, "Yes, tonight");
  store["cell.tokens"] = "{}";
  assert.deepEqual([recall(dock), recall(task), recall(boxOf("ben", "dock", ""))], ["Please move the wiki", "Yes, tonight", ""]);
  keep(task, "");
  assert.deepEqual(Object.keys(store), ["cell.draft.anna dock ", "cell.tokens"]);
  forgetDrafts();
  assert.deepEqual(Object.keys(store), ["cell.tokens"]);
});
