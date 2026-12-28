// What the console shows comes from the platform's API, and only from there.
// One read of an address for all who ask for it: what was read last stands at
// once, and is read anew each time a page asks.
import type { paths } from "./schema";

type Reads = { [P in keyof paths]: paths[P] extends { get: { responses: { 200: { content: { "application/json": infer R } } } } } ? R : never };
type Path = { [P in keyof Reads]: [Reads[P]] extends [never] ? never : P }[keyof Reads];

/** What did not work, as the API says it (E-519). */
export type Failure = { error: string; detail?: string };

const away: Failure = { error: "This page did not load", detail: "The console got no answer from the platform. Your apps are not affected by that." };

export class Read<T> {
  value = $state.raw<T>();
  failure = $state.raw<Failure>();
  #path: string;
  #under = false;

  constructor(path: string) {
    this.#path = path;
  }

  again = async () => {
    if (this.#under) return;
    this.#under = true;
    try {
      const r = await fetch(this.#path, { headers: { Accept: "application/json" } });
      const said: unknown = await r.json();
      if (r.ok) [this.value, this.failure] = [said as T, undefined];
      else this.failure = { ...away, ...(said as Failure) };
    } catch (e) {
      console.error(`${this.#path} was not read`, e);
      this.failure = away;
    }
    this.#under = false;
  };
}

const kept = new Map<string, Read<unknown>>();

export function read<P extends Path>(path: P): Read<Reads[P]> {
  let r = kept.get(path) as Read<Reads[P]> | undefined;
  if (!r) kept.set(path, (r = new Read<Reads[P]>(path)));
  void r.again();
  return r;
}
