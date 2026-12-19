<script lang="ts" module>
  export type Day = { /** Says the day, such as "Today" or "16 Dec". */ when: string; /** Says its numbers. */ note: string; up: number; /** What stands under the ground: tries that failed. */ down?: number; /** So many of the pieces are plain, without light: what people did among what agents did. */ plain?: number };
</script>

<script lang="ts">
  // Days as hills (E-587): every piece is one that was really counted. They
  // fall into place, today's hill on the right is lit, and the pointer
  // stirs them up. Where there are too many to tell apart, a piece stands
  // for several; the numbers are in the line below either way.
  import { onMount } from "svelte";
  import { dice, fit, hand, lights, lit, loop, palette, spark } from "../motion";
  import { critter } from "./critter";
  import { drawFoe } from "./shield";

  let {
    days,
    label,
    foes = false,
    legend = [],
    small = false,
    height = 128,
  }: {
    days: Day[];
    label: string;
    /** Attackers, drawn as such where there is room. */
    foes?: boolean;
    /** What the filled and the hollow pieces are. */
    legend?: string[];
    /** On a tile: lower, the days named under it instead of the line. */
    small?: boolean;
    /** As a card's main picture it stands higher. */
    height?: number;
  } = $props();

  let over = $state(-1), cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  const seen = $derived(days[over] ?? days.at(-1));
  const under = $derived(days.some((d) => d.down));
  const H = $derived(small ? 46 : height), LOW = $derived(height > 160 ? height * 0.3 : 34);

  type Piece = { d: number; up: boolean; plain: boolean; tx: number; ty: number; x: number; y: number; vx: number; vy: number; wait: number; seed: number; path?: Path2D };
  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(el), at = hand(el, el.parentElement!), glow = lights(), R = dice(17);
    let ps: Piece[] = [], of: unknown, paint: unknown, ink: HTMLCanvasElement | undefined, wide = 0, size = 8, age = 0;
    // The places a hill fills, from the ground up: a close packing, the lowest first and the sides after the middle.
    function slope(room: number, half: number) {
      const cells: { x: number; y: number; at: number }[] = [];
      for (let row = 0; row * size * 0.87 < room + size; row++)
        for (let k = -Math.ceil(half / size) - 1; k <= Math.ceil(half / size) + 1; k++) {
          const x = (k + (row % 2) / 2) * size, y = (row + 0.5) * size * 0.87;
          cells.push({ x, y, at: y + room * (Math.abs(x) / half) ** 1.5 });
        }
      return cells.sort((p, q) => p.at - q.at);
    }
    function lay(w: number) {
      [of, wide] = [days, w];
      const base = H - (under ? LOW : 4), col = (w - 20) / Math.max(1, days.length), room = base - 8, most = Math.max(1, ...days.map((d) => d.up)), low = Math.max(0, ...days.map((d) => d.down ?? 0));
      const fits = (each = 1) => (cells[Math.ceil(most / each) - 1]?.at ?? Infinity) <= room && (!low || (cells[Math.ceil(low / each) - 1]?.y ?? Infinity) <= LOW - 12);
      // The largest piece with which the fullest day still fits.
      let cells = slope(room, col), each = 1;
      for (size = foes ? 17 : small ? 7 : 11; size > (small ? 3 : 3.6); size -= 0.25) if (((cells = slope(room, col)), fits())) break;
      while (!fits(each) && each < 1e6) each = Math.ceil(each * 1.2);
      ps = days.flatMap((d, i) =>
        [d.up, d.down ?? 0].flatMap((n, side) =>
          cells.slice(0, Math.ceil(n / each)).map((c, j) => {
            const tx = 10 + col * (i + 0.5) + c.x + (R() - 0.5) * size * 0.2, ty = side ? base + 5 + c.y : base - c.y;
            return { d: i, up: !side, plain: !side && j * each < (d.plain ?? 0), tx, ty, x: tx + (R() - 0.5) * 20, y: side ? base : -10 - R() * 60, vx: 0, vy: 0, wait: i * 0.035 + j * 0.006 + R() * 0.12, seed: R() * 40, path: foes && !side && i === days.length - 1 ? new Path2D(critter(`c${i}-${j}`, 0, 0, size * 0.5)) : undefined };
          }),
        ),
      );
    }
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c);
      if (!w) return;
      if (of !== days || wide !== w) lay(w);
      if (paint !== c) (paint = c), (ink = undefined);
      at.ease(dt);
      age += dt;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      const last = days.length - 1, bright = over >= 0 ? over : last;
      const css = (a: number) => `rgba(${c.ink.map(Math.round).join()},${a})`;
      for (const p of ps) {
        if (!live) [p.x, p.y] = [p.tx, p.ty];
        else if (age > p.wait) {
          const mx = p.x - at.x, my = p.y - at.y, d = Math.hypot(mx, my) || 1, f = at.on * Math.max(0, 1 - d / 34) ** 2, damp = Math.exp(-dt * 9);
          p.vx = (p.vx + ((p.tx - p.x) * 130 + (mx / d) * 2600 * f + at.vx * 6 * f) * dt) * damp;
          p.vy = (p.vy + ((p.ty - p.y) * 130 + (my / d) * 2600 * f + at.vy * 6 * f) * dt) * damp;
          p.x += p.vx * dt;
          p.y += p.vy * dt;
        }
        const on = p.d === bright, k = Math.min(1, Math.max(0, p.x / w));
        if (!p.up) {
          ctx.globalAlpha = on ? 0.95 : 0.4;
          ctx.strokeStyle = css(1);
          ctx.lineWidth = Math.min(1.5, size * 0.2);
          ctx.beginPath();
          ctx.arc(p.x, p.y, size * 0.33, 0, 7);
          ctx.stroke();
        } else if (p.path && size >= 7) {
          ctx.globalAlpha = over < 0 || on ? 1 : 0.6;
          ctx.save();
          ctx.translate(p.x, p.y);
          ctx.rotate(live ? Math.sin(t * 1.6 + p.seed * 7) * 0.1 : 0);
          drawFoe(ctx, p.path, c.ink, c.surface, size * 0.5);
          ctx.restore();
        } else {
          // A slow light runs over the heaps.
          ctx.globalAlpha = Math.min(1, (on || small ? 1 : foes ? 0.62 : 0.78) * (0.8 + 0.2 * Math.sin(k * 9 - t * 1.3 + p.seed * 0.3)));
          const z = size * (on ? 2.3 : 2.05);
          ctx.drawImage(p.plain ? (ink ??= spark(c.ink, 0.22)) : lit(all, 0.04 + k * 0.92), p.x - z / 2, p.y - z / 2, z, z);
        }
      }
      ctx.globalAlpha = 1;
    });
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void days, void over, drawn?.kick()));
</script>

<div class="w">
<div class="pl" class:small role="img" title={small && over >= 0 && seen ? `${seen.when}: ${seen.note}` : undefined} aria-label={label} style:height="{H}px" onpointermove={(e) => (over = Math.min(days.length - 1, Math.max(0, Math.floor(((e.clientX - cv!.getBoundingClientRect().left) / cv!.clientWidth) * days.length))))} onpointerleave={() => (over = -1)}>
  <canvas bind:this={cv} aria-hidden="true"></canvas>
  {#if under}<hr style:bottom="{LOW - 1}px" />{/if}
</div>
{#if small}<p class="ax" aria-hidden="true">{#each days as d, i (i)}<span title="{d.when}: {d.note}">{d.when[0]}</span>{/each}</p>
{:else}<p class="lg">
  {#each legend as l, i (l)}<span><i class:f={i === 1}></i>{l}</span>{/each}
  <span class="r">{#if seen}<b>{seen.when}</b>{seen.note}{/if}</span>
</p>{/if}
</div>

<style>
  .w {
    width: 100%;
  }
  .pl {
    position: relative;
    margin-top: var(--s3);
  }
  .pl.small {
    margin: 0;
  }
  .ax {
    display: flex;
    padding: 0 10px;
    margin: 2px 0 0;
    font-size: 9px;
    line-height: 1.2;
    color: var(--mute);
  }
  .ax span {
    flex: 1 1 0;
    text-align: center;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  hr {
    position: absolute;
    inset-inline: 0;
    margin: 0;
    border: 0;
    height: 1px;
    background: linear-gradient(90deg, transparent, var(--hl3) 12%, var(--hl3) 88%, transparent);
  }
  .lg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    align-items: center;
    margin: 8px 0 var(--s3);
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .lg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .lg i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ink);
  }
  .lg i.f {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .lg .r {
    margin-left: auto;
  }
  .lg b {
    color: var(--ink);
    font-weight: 600;
  }
</style>
