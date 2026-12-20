// What the area pages of backups and storage share (E-552): reading the
// parts a role may read, and deciding a change the person confirmed.
import { ApiError } from "../../lib/api/client";

/** Each part only for who may read it (undefined: not asked for): one the API refuses for the role is absent, any other failure is missed and said. */
// T is a plain object so its promises keep their own types (a narrower bound would make must() answer unknown).
export async function parts<T extends object>(list: T): Promise<{ got: { [K in keyof T]?: Awaited<T[K]> }; missed: string[] }> {
  const keys = Object.keys(list);
  const got = await Promise.allSettled(Object.values(list));
  const out: Record<string, unknown> = {};
  const missed: string[] = [];
  got.forEach((r, i) => {
    if (r.status === "fulfilled") out[keys[i]!] = r.value;
    else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) missed.push(keys[i]!);
  });
  return { got: out as { [K in keyof T]?: Awaited<T[K]> }, missed };
}

export { decided, waits } from "../../lib/decide";
