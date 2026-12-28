// Whether somebody is signed in, for the page around it all (Door.svelte).
import { LoginError, signOut, SOMEBODY_ELSE } from "$lib/api/auth";
import { onEnded, onWho } from "$lib/api/call";
import type { Failure } from "$lib/api/read.svelte";
import { onAway, type Away } from "$lib/api/starts";
import { who } from "./who.svelte";

type Out = { why: Failure; /** Signing out is what helps. */ leave?: boolean };
let out = $state.raw<Out>();
/** How many calls wait for each. */
const waiting = $state<Record<Away, number>>({ signin: 0, mail: 0 });
export const session = {
  /** Why nobody is signed in here. */
  get out() {
    return out;
  },
  /** What of the platform starts just now, so that something waits for it (starts.ts). */
  get starts(): Away | undefined {
    return waiting.signin ? "signin" : waiting.mail ? "mail" : undefined;
  },
};

export const refuse = (e: unknown) => {
  console.error("Nobody is signed in", e);
  out = { leave: e instanceof LoginError && e.failure.code === SOMEBODY_ELSE, why: e instanceof LoginError ? e.failure : { error: "The console did not open", detail: "Nothing was changed.", next: [{ text: "Try again in a minute." }], raw: String(e) } };
};

/** Signs out here and at the platform's sign-in, so its other pages ask again too. */
export const leave = () =>
  signOut().catch((e: unknown) => {
    console.error("The sign-in did not hear of the sign-out", e);
    out = { leave: true, why: { error: "You are not signed out everywhere yet", detail: "This page forgot your sign-in, but the platform did not answer. Its other pages may still be open to whoever uses this device.", next: [{ text: "Sign out once more." }], raw: e instanceof LoginError ? e.failure.raw : String(e) } };
  });

onEnded((why) => (out = { why }));
onWho(who.ask);
onAway((on, what) => (waiting[what] += on ? 1 : -1));
