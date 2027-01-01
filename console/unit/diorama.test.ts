import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { test } from "node:test";
import * as T from "three";

// The real stage draws in a browser. This one notes from where it is looked at.
const looks: number[] = [];
Object.assign(globalThis, { aStage: { T, nimble: () => true, stage: () => (looks.push(0), { scene: new T.Scene(), look: (turn: number) => looks.push(turn), ready: async () => undefined, draw: () => undefined, dispose: () => undefined }) } });
registerHooks({
  resolve: (name, context, next) =>
    name === "./stage" ? { url: "data:text/javascript,export const { T, nimble, stage } = globalThis.aStage", shortCircuit: true } : next(name === "./view" ? "./view.ts" : name, context),
});
const { diorama } = await import("../src/ds/viz/diorama.ts"), { lying, TURN } = await import("../src/ds/viz/view.ts");

test("new data under a resting pointer: the parts are seen from where their labels are", async () => {
  const one = diorama(), look = { dark: false, ramp: [], css: () => [0, 0, 0] as [number, number, number] };
  const build = () => ({ all: new T.Group(), parts: [{ key: "a", body: new T.Group(), up: 0 }], reach: 10, mid: 0 });
  const see = (key: string) => one.see({ key, w: 100, h: 100, dpr: 1, dt: 0.05, lean: 0.05, hot: "", lift: 0, moving: true }, build, look);
  // It has come down first.
  for (let i = 0; i < 100 && !(await see("before")).still; i++);
  for (const key of ["before", "after"]) {
    const { at } = await see(key);
    assert.equal(at[0]![1], lying(TURN + looks.at(-1)!, 0, 0, 0, 50, 50), key);
    assert.equal(looks.at(-1), 0.05, key);
  }
});
