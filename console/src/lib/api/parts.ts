// What a page shows is read in parts, each on its own: one the person may not
// read is left out, one that failed is named, and the others show.
import { isForbidden } from "./client";

/** What came of one part: v its answer, err what went wrong, neither for one the person may not read. */
export type Part<T> = { v?: T; err?: unknown };

/** Reads one part; without a question (not theirs to ask, or not needed) it is left out. */
export async function part<T>(asked: Promise<T> | undefined): Promise<Part<T>> {
  try {
    return { v: await asked };
  } catch (e) {
    return isForbidden(e) ? {} : { err: e };
  }
}

/** Reads the parts together: what came of them, and the ones that failed. */
// T is a plain object so its promises keep their own types (a narrower bound would make must() answer unknown).
export async function parts<T extends object>(list: T): Promise<{ got: { [K in keyof T]?: Awaited<T[K]> }; missed: (keyof T & string)[] }> {
  const keys = Object.keys(list) as (keyof T & string)[];
  const came = await Promise.all(Object.values(list).map(part));
  return {
    got: Object.fromEntries(keys.flatMap((k, i) => ("v" in came[i]! ? [[k, came[i].v]] : []))) as { [K in keyof T]?: Awaited<T[K]> },
    missed: keys.filter((_, i) => came[i]!.err),
  };
}

/** Reads the parts that are theirs, each of which puts its answer where it belongs, and names the ones that failed in the page's words. */
export async function each(list: readonly (readonly [what: string, theirs: boolean, read: () => Promise<unknown>])[]): Promise<string[]> {
  const theirs = list.filter(([, on]) => on);
  const came = await Promise.all(theirs.map(([, , read]) => part(read())));
  return theirs.filter((_, i) => came[i]!.err).map(([what]) => what);
}

/** For a page whose parts join one by one: each sets its value as it comes, and lost keeps what went wrong with the ones that failed. */
export const joining =
  (lost: Record<string, unknown>) =>
  async <T>(name: string, asked: Promise<T>, set: (v: T | undefined) => void) => {
    const { v, err } = await part(asked);
    set(v);
    if (err) lost[name] = err;
    else delete lost[name];
  };
