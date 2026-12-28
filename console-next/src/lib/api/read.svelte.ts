// What the console shows comes from the platform's API, and only from there.
// One read of an address for all who ask for it: what was read last stands at
// once, and is read anew each time a page asks.
import { onDestroy } from "svelte";
import type { paths } from "./schema";
import { LANG } from "../language";

type Reads = { [P in keyof paths]: paths[P] extends { get: { responses: { 200: { content: { "application/json": infer R } } } } } ? R : never };
type Path = { [P in keyof Reads]: [Reads[P]] extends [never] ? never : P }[keyof Reads];

/** What did not work, as the API says it (E-519). */
export type Failure = { code?: string; error: string; detail?: string; next?: { text: string }[]; raw?: string };

const away: Failure = { error: "This page did not load", detail: "The console got no answer from the platform. Your apps are not affected by that." };

export class Read<T> {
  value = $state.raw<T>();
  failure = $state.raw<Failure>();
  #path: string;
  #under?: Promise<void>;
  #next?: Promise<void>;
  /** How many on the page show it. */
  asked = 0;

  constructor(path: string) {
    this.#path = path;
  }

  again = () => (this.#under ??= this.#get().finally(() => (this.#under = undefined)));

  /** As it is from now on: a read on its way may have left before what was just changed. */
  anew = () =>
    (this.#next ??= (async () => {
      await this.#under;
      this.#next = undefined;
      await this.again();
    })());

  #get = async () => {
    try {
      const r = await fetch(this.#path, { headers: { Accept: "application/json", "Accept-Language": LANG } });
      const said: unknown = await r.json();
      if (r.ok) [this.value, this.failure] = [said as T, undefined];
      else this.failure = (said as Partial<Failure>).error ? (said as Failure) : away;
    } catch (e) {
      console.error(`${this.#path} was not read`, e);
      this.failure = away;
    }
  };
}

const kept = new Map<string, Read<unknown>>();

/** For a component as it is made: what it shows is kept fresh as long as it stands. */
export function read<P extends Path>(path: P): Read<Reads[P]> {
  let r = kept.get(path) as Read<Reads[P]> | undefined;
  if (!r) kept.set(path, (r = new Read<Reads[P]>(path)));
  const it = r;
  it.asked++;
  onDestroy(() => it.asked--);
  void it.again();
  return it;
}

/** All that stands on the page, read anew after something was changed. */
export const renew = () => Promise.all([...kept.values()].filter((r) => r.asked).map((r) => r.anew()));

/** Something is under way that ends by itself: looked at again and again until it has. For a component as it is made. */
export function until(r: Read<unknown>, under: () => boolean) {
  $effect(() => {
    if (!under()) return;
    const again = setInterval(r.again, 2500);
    return () => clearInterval(again);
  });
}
