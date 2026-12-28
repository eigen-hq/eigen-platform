// The question whether it is still them (E-1142): somebody stays signed in for
// weeks, and before what does lasting harm they sign in once more. One question
// for all that waits for it.
import type { Failure } from "$lib/api/read.svelte";

type Asked = { why: Failure; /** How old a sign-in may be, in seconds. */ within: number; answer: (yes: boolean) => void };
let now = $state.raw<Asked>();
let waits: Promise<boolean> | undefined;

export const who = {
  get now() {
    return now;
  },
  /** True once they signed in, false when they leave it. */
  ask: (why: Failure, within: number) => (waits ??= new Promise<boolean>((answer) => (now = { why, within, answer })).finally(() => (now = waits = undefined))),
};
