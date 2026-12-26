<script lang="ts">
  // What happened lately as a stream of light that flows toward now (E-1321):
  // it runs quietly while everything runs. Where something was down it thins
  // out to a few embers that sink, so the hole is seen before a word is read.
  // Above it stand the nights' backups as moons, on it what was changed.
  import { onMount } from "svelte";
  import { clock24, day } from "../../lib/time";
  import { dice, fit, hand, lights, lit, loop, palette, spark, spread } from "../motion";
  import Moon from "./Moon.svelte";

  type Hole = { from: number; to?: number; name: string; says: string };
  let {
    from,
    now = Date.now(),
    holes,
    moons = [],
    marks = [],
    label,
  }: {
    from: number;
    now?: number;
    /** When something did not run; without an end it lasts. */
    holes: Hole[];
    /** A night's backup, at the hour it was done. */
    moons?: { at: number; state: "ok" | "late" | "part"; label: string }[];
    /** Changes, each a point that rises from the stream. */
    marks?: { at: number; label: string }[];
    label: string;
  } = $props();

  const H = 92, LINE = 56, EDGE = 6;
  let cv = $state<HTMLCanvasElement>(), wide = $state(0), named = $state(0), drawn: ReturnType<typeof loop> | undefined;
  const X = (t: number, w: number) => EDGE + ((t - from) / Math.max(1, now - from)) * (w - EDGE * 2 - 10);
  // A short hole is as wide as a finger all the same: it is what the picture is for.
  const span = (h: Hole, w: number): [number, number] => {
    const a = X(Math.max(h.from, from), w), b = X(h.to ?? now, w), more = Math.max(0, 22 - (b - a)) / 2;
    return [Math.max(EDGE, a - more), Math.min(w - EDGE, b + more)];
  };
  // The days or hours under the stream, as many as there is room for.
  const ticks = $derived.by(() => {
    if (!wide) return [];
    const out: { x: number; says: string }[] = [], days = (now - from) / 864e5, step = days > 1.6 ? 24 : 6;
    const t = new Date(from);
    t.setMinutes(0, 0, 0);
    for (t.setHours(step === 24 ? 24 : (Math.floor(t.getHours() / step) + 1) * step); t.getTime() < now; t.setHours(t.getHours() + step)) {
      const x = X(t.getTime(), wide);
      if (x > 24 && x < wide - 64 && x - (out.at(-1)?.x ?? -99) > 58) out.push({ x, says: step === 24 ? day(t.toISOString(), now).split(",")[0]! : clock24(t.toISOString()) });
    }
    return out;
  });

  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(el), at = hand(el), glow = lights(), R = dice(11);
    const ps = Array.from({ length: 760 }, () => ({ k: R(), v: spread(R), s: 1.5 + R() * R() * 3.6, seed: R() * 40, stays: R() < 0.4 }));
    let grown = 0, ember: HTMLCanvasElement | undefined, dot: HTMLCanvasElement | undefined, of: unknown;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c);
      if (!w) return;
      at.ease(dt);
      grown += (1 - grown) * (live ? 1 - Math.exp(-dt * 2.4) : 1);
      if (of !== c) (of = c), (ember = spark(c.css("var(--warn)"), 0.12)), (dot = spark(c.ink, 0.2));
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      const gaps = holes.map((x) => span(x, w));
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      const reach = (w - EDGE * 2 - 10) * grown;
      for (const p of ps) {
        const k = live ? (p.k + t * 0.012) % 1 : p.k, x = EDGE + k * reach;
        let y = LINE + p.v * (4.4 + Math.sin(k * 9 + t * 0.5) * 1.6) + Math.sin(k * 7 + t * 0.35) * 1.6;
        const hole = gaps.find(([a, b]) => x > a && x < b);
        const mx = x - at.x, my = y - at.y, q = Math.hypot(mx, my) || 1;
        y += (my / q) * 12 * at.on * Math.max(0, 1 - q / 34) ** 2;
        if (hole) {
          if (!p.stays) continue;
          // It sinks as it goes through, and comes up again.
          const u = (x - hole[0]) / (hole[1] - hole[0]), z = p.s * 2.4;
          y += Math.sin(u * Math.PI) * (10 + p.v * 6);
          ctx.globalAlpha = (0.5 + 0.4 * Math.sin(t * 2.4 + p.seed)) * grown;
          ctx.drawImage(ember!, x - z / 2, y - z / 2, z, z);
          continue;
        }
        const z = p.s * (1.5 + k * 0.8);
        ctx.globalAlpha = (c.dark ? 0.16 + k * 0.42 : 0.3 + k * 0.55) * grown;
        ctx.drawImage(lit(all, 0.04 + k * 0.92), x - z / 2, y - z / 2, z, z);
      }
      for (const m of marks) {
        const x = X(m.at, w);
        if (x < EDGE || x > reach + EDGE + 1) continue;
        const z = 9;
        ctx.globalAlpha = 0.85;
        ctx.drawImage(dot!, x - z / 2, LINE - 13 - z / 2, z, z);
      }
      // Now: the head of the stream.
      const hx = EDGE + reach, down = holes.some((x) => !x.to);
      for (const [z, al] of [[34, 0.4], [14, 0.9]] as const) {
        ctx.globalAlpha = al * grown;
        const s = z * (1 + 0.07 * Math.sin(t * 2.6));
        ctx.drawImage(down ? ember! : lit(all, 0.96), hx - s / 2, LINE - s / 2, s, s);
      }
      ctx.globalCompositeOperation = "source-over";
      ctx.globalAlpha = 1;
      ctx.fillStyle = `rgb(${c.ink.map(Math.round).join()})`;
      ctx.beginPath();
      ctx.arc(hx, LINE, 3, 0, 7);
      ctx.fill();
    }, 24);
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void from, void now, void holes, void marks, drawn?.kick()));
</script>

<div class="lately" role="img" aria-label={label} style:height="{H}px" bind:clientWidth={wide}>
  <canvas bind:this={cv} aria-hidden="true"></canvas>
  {#if wide}
    {#each moons as m (m.at)}<span class="moon" style:left="{X(m.at, wide)}px"><Moon state={m.state} size={12} title={m.label} /></span>{/each}
    {#each holes as h, i (h.from + h.name)}
      {@const [a, b] = span(h, wide)}
      <span class="hole" style:left="{a}px" style:width="{b - a}px" title="{h.name}: {h.says}"></span>
      <!-- One name is read, more would cover each other: the list below says them all. -->
      {#if i === 0}<span class="name" bind:clientWidth={named} style:left="{Math.max(0, Math.min(a > wide * 0.6 ? b - named : a, wide - named))}px"><b>{h.name}</b> {h.says}</span>{/if}
    {/each}
    {#each marks as m, i (i)}<span class="mark" style:left="{X(m.at, wide)}px" title={m.label}></span>{/each}
    {#each ticks as k (k.x)}<span class="tick" style:left="{k.x}px">{k.says}</span>{/each}
    <span class="tick now">now</span>
  {/if}
</div>

<style>
  .lately {
    position: relative;
    width: 100%;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  span {
    position: absolute;
  }
  .moon {
    top: 22px;
    translate: -50% 0;
  }
  .hole {
    top: 34px;
    height: 42px;
  }
  .mark {
    top: 34px;
    width: 14px;
    height: 16px;
    translate: -50% 0;
  }
  .name,
  .tick {
    font-size: var(--t-cap);
    line-height: 1;
    color: var(--mute);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
    text-shadow: 0 0 3px var(--surface), 0 0 6px var(--surface);
    pointer-events: none;
  }
  .name {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    top: 2px;
  }
  .name b {
    color: var(--ink);
    font-weight: 600;
  }
  .tick {
    bottom: 0;
    translate: -50% 0;
  }
  .now {
    right: 0;
    translate: none;
    color: var(--ink);
    font-weight: 600;
  }
</style>
