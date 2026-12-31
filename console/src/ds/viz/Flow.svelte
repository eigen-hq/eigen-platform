<script lang="ts" module>
  export type FlowNode = { id: string; title: string; note?: string; num?: string };
  export type FlowBand = { from: string; to: string; w: number };
</script>

<script lang="ts">
  // Who asks on the left, who answers on the right, and between them streams
  // of light (E-587), each as wide and as dense as what went that way. The
  // pointer parts them; pointing at a name lights what goes through it.
  import { onMount, type Snippet } from "svelte";
  import { dice, drift, fit, hand, lights, lit, loop, palette } from "../motion";
  import { stamps } from "./stamps";

  type Side = "from" | "to";
  let {
    left,
    right,
    bands,
    lead,
    onopen,
    label,
  }: {
    left: FlowNode[];
    right: FlowNode[];
    bands: FlowBand[];
    /** The face or logo of a node, on both sides. */
    lead?: Snippet<[FlowNode, Side]>;
    onopen?: (id: string, side: Side) => void;
    label: string;
  } = $props();

  // What the pointer or the focus is on.
  let hot = $state<{ side: Side; id: string } | null>(null);

  const GAP = 5;
  type Span = { a: number; b: number };
  function stack(nodes: FlowNode[], side: "from" | "to"): Map<string, Span> {
    const w = nodes.map((n) => bands.filter((x) => x[side] === n.id).reduce((s, x) => s + x.w, 0));
    const total = w.reduce((s, x) => s + x, 0) || 1;
    const room = 100 - GAP * Math.max(0, nodes.length - 1);
    let y = 0;
    return new Map(nodes.map((n, i) => {
      const h = Math.max(2, (w[i]! / total) * room);
      const s = { a: y, b: y + h };
      y += h + GAP;
      return [n.id, s];
    }));
  }
  // Labels keep apart, though their bars may be thin: each at least LABEL
  // below the one above, then pulled back up from the bottom.
  // More names than that room holds make the picture taller.
  const rows = $derived(Math.max(5, left.length, right.length));
  const LABEL = $derived(rows > 5 ? 100 / rows : 18);
  function labels(nodes: FlowNode[], spans: Map<string, Span>): Map<string, number> {
    const y = nodes.map((n) => (spans.get(n.id)!.a + spans.get(n.id)!.b) / 2);
    for (let i = 0; i < y.length; i++) y[i] = Math.max(y[i]!, LABEL / 2, i ? y[i - 1]! + LABEL : 0);
    for (let i = y.length - 1; i >= 0; i--) y[i] = Math.min(y[i]!, 100 - LABEL / 2, i < y.length - 1 ? y[i + 1]! - LABEL : 100);
    return new Map(nodes.map((n, i) => [n.id, y[i]!]));
  }
  const geo = $derived.by(() => {
    const L = stack(left, "from"), R = stack(right, "to");
    const order = (ids: FlowNode[]) => new Map(ids.map((n, i) => [n.id, i]));
    const lo = order(left), ro = order(right);
    // Each node's bands one under the other, in the order of the other side.
    const slices = (spans: Map<string, Span>, side: "from" | "to", by: Map<string, number>, other: "from" | "to") => {
      const out = new Map<FlowBand, Span>();
      for (const [id, s] of spans) {
        const mine = bands.filter((x) => x[side] === id).sort((x, y) => by.get(x[other])! - by.get(y[other])!);
        const total = mine.reduce((t, x) => t + x.w, 0) || 1;
        let y = s.a;
        for (const x of mine) {
          const h = ((s.b - s.a) * x.w) / total;
          out.set(x, { a: y, b: y + h });
          y += h;
        }
      }
      return out;
    };
    const fromL = slices(L, "from", ro, "to"), toR = slices(R, "to", lo, "from");
    const ly = labels(left, L), ry = labels(right, R);
    // As many on both sides stand level, name beside name.
    if (left.length === right.length)
      left.forEach((n, i) => {
        const y = (ly.get(n.id)! + ry.get(right[i]!.id)!) / 2;
        ly.set(n.id, y);
        ry.set(right[i]!.id, y);
      });
    return {
      L, R, ly, ry,
      streams: bands.filter((x) => fromL.has(x) && toR.has(x)).map((x) => ({ band: x, p: fromL.get(x)!, q: toR.get(x)! })),
    };
  });

  // The streams: most of the light runs in threads that wind around each
  // other, the rest loose between them.
  const OUT = 16;
  let cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  onMount(() => {
    type Grain = { s: number; v: number; th: number; sp: number; seed: number; size: number };
    const el = cv!, ctx = el.getContext("2d")!, look = palette(), at = hand(el), glow = lights(), dots = stamps(ctx), R = dice(23);
    let of: unknown, grains: Grain[][] = [], shine: number[] = [], front = 0;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c), W = w - 2 * OUT, tall = h - 2 * OUT;
      if (W <= 0) return;
      const px = tall / 100, Y = (v: number) => OUT + v * px;
      if (of !== geo) {
        of = geo;
        grains = geo.streams.map(({ p, q }) => Array.from({ length: Math.round(Math.max(30, Math.min(2800, ((p.b - p.a + q.b - q.a) / 2) * px * W * 0.08))) }, () => ({ s: R(), v: R() * 2 - 1, th: R() < 0.62 ? 1 : 0, sp: 0.7 + R() * 0.6, seed: R() * 40, size: 2.6 + R() * R() * 3.8 })));
        shine = geo.streams.map(() => 1);
      }
      at.ease(dt);
      front += (1.15 - front) * (live ? 1 - Math.exp(-dt * 2.2) : 1);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      geo.streams.forEach(({ band, p, q }, i) => {
        const on = !!hot && band[hot.side] === hot.id;
        shine[i]! += ((on ? 1.5 : hot ? 0.16 : 1) - shine[i]!) * (live ? 1 - Math.exp(-dt * 9) : 1);
        const mean = ((p.b - p.a + q.b - q.a) / 2) * px, threads = Math.max(1, Math.round(mean / 16));
        for (const g of grains[i]!) {
          if (live) g.s += (dt * g.sp * (on ? 100 : 56)) / W;
          if (g.s > 1) g.s -= 1;
          const k = g.s * g.s * (3 - 2 * g.s), top = Y(p.a + (q.a - p.a) * k), wide = (p.b - p.a + (q.b - q.a - p.b + p.a) * k) * px;
          // Its own thread's place in the stream, winding; or anywhere in it.
          let v = g.v;
          if (g.th) {
            const n = Math.floor(((g.v + 1) / 2) * threads), own = threads > 1 ? ((n + 0.5) / threads) * 2 - 1 : 0;
            v = own * 0.9 + (drift(n * 2.1 + i, g.s * 2.6, t * 0.45) * 2.6) / threads + ((g.seed % 1) - 0.5) * (0.7 / threads);
          }
          let x = OUT + g.s * W, y = top + wide * (0.5 + Math.max(-1, Math.min(1, v)) * 0.47) + drift(g.seed, g.s * 3, t) * 0.8;
          const mx = x - at.x, my = y - at.y, d = Math.hypot(mx, my) || 1, f = 20 * at.on * Math.max(0, 1 - d / 52) ** 2;
          x += (mx / d) * f;
          y += (my / d) * f;
          const ends = Math.min(1, g.s * 14 + 0.25, (1 - g.s) * 14 + 0.25, Math.max(0, (front - g.s) * 8));
          const alpha = Math.min(1, ends * shine[i]! * (g.th ? 0.72 : 0.4) * (0.75 + 0.25 * Math.sin(t * 2.2 + g.seed * 6)));
          const z = g.size * (g.th ? 1.7 : 1.4);
          dots.put(lit(all, 0.04 + g.s * 0.92), x, y, z, alpha);
        }
      });
      dots.flush(dpr);
      // Where a stream begins and ends: an edge of light.
      for (const [spans, x, k, side] of [[geo.L, OUT, 0.04, "from"], [geo.R, w - OUT, 0.96, "to"]] as const)
        for (const [id, { a, b }] of spans) {
          const used = bands.some((y) => y[side] === id), on = !hot || (hot.side === side ? hot.id === id : bands.some((y) => y[side] === id && y[hot!.side] === hot!.id)), y0 = Y(a) - 5, tall = (b - a) * px + 10;
          for (const [z, al] of [[22, 0.35], [6, 0.95]] as const) {
            ctx.globalAlpha = al * (used ? (on ? 1 : 0.2) : 0.3) * Math.min(1, front);
            ctx.drawImage(lit(all, k).img, x - z / 2, y0, z, tall);
          }
        }
      ctx.globalAlpha = 1;
    });
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void geo, void hot, drawn?.kick()));
</script>

{#snippet body(n: FlowNode, side: Side)}
  {#if side === "to" && n.num}<b class="num">{n.num}</b>{/if}
  {#if lead}<span class="ld">{@render lead(n, side)}</span>{/if}
  <span class="nm"><b>{n.title}</b>{#if n.note}<small>{n.note}</small>{/if}</span>
  {#if side === "from" && n.num}<b class="num">{n.num}</b>{/if}
{/snippet}

{#snippet column(nodes: FlowNode[], side: Side)}
  {@const at = side === "from" ? geo.ly : geo.ry}
  <div class="sk-c {side === 'from' ? 'l' : 'r'}">
    {#each nodes as n (n.id)}
      {@const on = () => (hot = { side, id: n.id })}
      {@const off = () => (hot = null)}
      {#if onopen}
        <button type="button" class="sk-n" style:top="{at.get(n.id)}%" onclick={() => onopen(n.id, side)} onpointerenter={on} onpointerleave={off} onfocus={on} onblur={off}>{@render body(n, side)}</button>
      {:else}
        <div class="sk-n" style:top="{at.get(n.id)}%">{@render body(n, side)}</div>
      {/if}
    {/each}
  </div>
{/snippet}

<div class="sk" role="group" aria-label={label} style:height={rows > 5 ? `${rows * 50}px` : undefined}>
  {@render column(left, "from")}
  <div class="sk-s"><canvas bind:this={cv} style:--out="{OUT}px" aria-hidden="true"></canvas></div>
  {@render column(right, "to")}
</div>

<style>
  .sk {
    display: grid;
    grid-template-columns: minmax(0, 0.8fr) minmax(56px, 1fr) minmax(0, 0.7fr);
    height: 264px;
    margin: var(--s5) 0 calc(var(--s5) + 4px);
  }
  .sk-c {
    position: relative;
    min-width: 0;
  }
  .sk-s {
    position: relative;
  }
  canvas {
    position: absolute;
    inset: calc(-1 * var(--out));
    width: calc(100% + 2 * var(--out));
    height: calc(100% + 2 * var(--out));
  }
  .sk-n {
    position: absolute;
    transform: translateY(-50%);
    display: flex;
    align-items: center;
    gap: 12px;
    font: inherit;
    font-size: var(--t-sm);
    color: inherit;
    min-width: 0;
    text-align: left;
    background: transparent;
    border: 0;
  }
  .l .sk-n {
    left: -8px;
    right: 14px;
    padding: 6px 8px;
    border-radius: var(--r-md);
  }
  button.sk-n {
    cursor: pointer;
  }
  button.sk-n:hover,
  button.sk-n:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  .r .sk-n {
    left: 10px;
    right: -8px;
    padding: 6px 8px;
    border-radius: var(--r-md);
  }
  .r .num {
    min-width: 3.7em;
  }
  .ld {
    display: flex;
    flex: none;
  }
  .nm {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 1px;
  }
  .nm b {
    font-weight: 600;
    overflow-wrap: anywhere;
    line-height: 1.3;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .num {
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  @container sec (max-width: 560px) {
    .sk {
      grid-template-columns: minmax(0, 1fr) 40px minmax(0, 1fr);
      height: 260px;
    }
    .nm small,
    .l .ld,
    .r .num {
      display: none;
    }
    .l .sk-n {
      right: 8px;
      padding: 4px;
    }
    .r .sk-n {
      left: 8px;
      padding: 4px;
    }
    .sk-n {
      gap: 6px;
    }
  }
</style>
