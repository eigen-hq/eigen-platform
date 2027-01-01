// The painter of all solid pictures, in a worker (E-1829): bringing 3D,
// building a picture and drawing it take seconds on a computer without a
// graphics card. Here they hold up nobody; the page shows each picture once
// it is there.
import { kinds, type Kind } from "../../pages/solids";
import type { RGB } from "../motion";
import { diorama, type Ask, type Build, type Look, type Seen } from "./diorama";
import { done, nimble } from "./stage";

/** The page sends data and colors only when they changed. */
export type Order = { id: number } & ({ gone: true } | { /** Get ready for whatever comes. */ warm: { dark: boolean; ramp: RGB[] } } | { kind: Kind; ask: Ask; data?: string; look?: { dark: boolean; ramp: RGB[]; colors: Record<string, RGB> } });
export type Reply = { id: number } & (Seen | { failed: string });

type Picture = { of: ReturnType<typeof diorama>; data?: unknown; look?: Look };
const all = new Map<number, Picture>();
const reply = (r: Reply, along: Transferable[] = []) => (self as unknown as Worker).postMessage(r, along);

async function paint(o: Order): Promise<void> {
  if ("gone" in o) {
    all.get(o.id)?.of.stop();
    return void all.delete(o.id);
  }
  if ("warm" in o) {
    // Only where a card draws them: by hand there is nothing to learn.
    const { sample } = await import("./parts"), one = diorama(), look: Look = { ...o.warm, css: () => [136, 136, 136] };
    if (nimble()) await one.see({ key: "sample", w: 64, h: 48, dpr: 1, dt: 0, lean: 0, hot: "", lift: 0, moving: false }, sample, look);
    return one.stop();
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
    await done();
    const { data, look } = p, seen = await p.of.see(o.ask, (c) => build(data as never, c), look!);
    reply({ id: o.id, ...seen }, seen.image ? [seen.image] : []);
  } catch (e) {
    reply({ id: o.id, failed: String(e) });
  }
}
// One after the other, and never more than the graphics card is through with.
// One that breaks off, such as getting ready without a connection, holds up none after it.
let last = Promise.resolve();
addEventListener("message", ({ data }: MessageEvent<Order>) => void (last = last.then(() => paint(data)).catch((e) => console.error("the painter:", e))));
