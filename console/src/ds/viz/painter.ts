// The painter of all solid pictures, in a worker (E-1829): bringing 3D,
// building a picture and drawing it take seconds on a computer without a
// graphics card. Here they hold up nobody; the page shows each picture once
// it is there.
import { kinds, type Kind } from "../../pages/solids";
import type { RGB } from "../motion";
import { diorama, type Ask, type Build, type Look, type Seen } from "./diorama";

/** The page sends data and colors only when they changed. */
export type Order = { id: number } & ({ gone: true } | { kind: Kind; ask: Ask; data?: string; look?: { dark: boolean; ramp: RGB[]; colors: Record<string, RGB> } });
export type Reply = { id: number } & (Seen | { failed: string });

type Picture = { of: ReturnType<typeof diorama>; data?: unknown; look?: Look };
const all = new Map<number, Picture>();
const reply = (r: Reply, along: Transferable[] = []) => (self as unknown as Worker).postMessage(r, along);

addEventListener("message", async ({ data: o }: MessageEvent<Order>) => {
  if ("gone" in o) {
    all.get(o.id)?.of.stop();
    return void all.delete(o.id);
  }
  let p = all.get(o.id);
  if (!p) all.set(o.id, (p = { of: diorama() }));
  if (o.data) p.data = JSON.parse(o.data);
  if (o.look) {
    const { dark, ramp, colors } = o.look;
    p.look = { dark, ramp, css: (c) => colors[c] ?? [136, 136, 136] };
  }
  try {
    const { build } = (await kinds[o.kind]()) as { build: Build };
    if (all.get(o.id) !== p) return; // left meanwhile
    const { data, look } = p, seen = p.of.see(o.ask, (c) => build(data as never, c), look!);
    reply({ id: o.id, ...seen }, seen.image ? [seen.image] : []);
  } catch (e) {
    reply({ id: o.id, failed: String(e) });
  }
});
