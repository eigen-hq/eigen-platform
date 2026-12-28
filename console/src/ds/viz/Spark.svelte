<script lang="ts">
  // A month's spend as a comet (E-587): its tail is what was spent so far,
  // its head is today, and the sparks ahead are where it flies at this pace.
  // The budget is the ceiling above it. As a card's main picture it says its
  // amounts where they stand, and last month hangs behind it as a faint trail.
  import { onMount } from "svelte";
  import { dice, fit, hand, lights, lit, loop, palette, spark } from "../motion";

  let {
    sofar,
    days,
    budget,
    label,
    height: H = 60,
    end: ends,
    last = [],
    says,
  }: {
    sofar: number[];
    days: number;
    budget?: number;
    label: string;
    /** As a card's main picture it stands higher. */
    height?: number;
    /** Where the month ends; null while it is too early to say. Without it, at the pace so far. */
    end?: number | null;
    /** Last month's running sum. */
    last?: number[];
    /** What is written in it: the ceiling, where it ends, last month, the first day and the last. */
    says?: { budget: string; end: string; last: string; first: string; final: string };
  } = $props();
  let cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;

  // Where a day and an amount stand, for the light and for the words.
  function place(w: number) {
    const n = Math.max(1, sofar.length - 1), now = sofar.at(-1) ?? 0, end = ends === undefined ? (now / n) * (days - 1) : ends;
    const top = Math.max(budget ?? 0, end ?? 0, now, last.at(-1) ?? 0, 1) * (says ? 1.16 : 1.04), low = says ? 30 : 6;
    return { n, now, end, X: (d: number) => 4 + (d / Math.max(1, days - 1)) * (w - 12), Y: (v: number) => h(low) - (v / top) * (h(low) - 8) };
  }
  const h = (low: number) => H - low;
  // The words keep apart: last month's stands on the side of its end away from this month's.
  let wide = $state(0);
  const at = $derived.by(() => {
    const { n, now, end, X, Y } = place(wide), e = Y(end ?? now), l = Y(last.at(-1) ?? 0), b = budget ? Y(budget) : -99, gap = 17;
    let up = e - 9;
    if (Math.abs(up - (b - 9)) < gap && (end ?? now) <= (budget ?? 0)) up = b + 11;
    // Under its trail, it clears the trail where the name begins.
    const begins = Y(last[Math.max(0, Math.floor(last.length * (1 - 96 / (wide || 300))))] ?? 0);
    let old = l > e ? Math.max(begins + 13, up + gap) : Math.min(l - 12, up - gap);
    if (l > e && Math.abs(old - b) < 11) old = b + 13;
    // It stays above the days, and a month that cost nothing needs no name.
    old = Math.min(old, h(30) - 4);
    return { today: X(n), now: now && n > 2 && n < days - 3, end: up, last: old, budget: b - 9, over: (end ?? 0) > (budget ?? 0) };
  });

  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(), at = hand(el), glow = lights(), R = dice(3);
    const ps = Array.from({ length: H > 90 ? 900 : 320 }, () => ({ k: R(), v: (R() + R() + R() - 1.5) / 1.5, s: 1.6 + R() * R() * 4, seed: R() * 40 }));
    let grown = 0, dust: HTMLCanvasElement | undefined, of: unknown;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c);
      if (!w || !sofar.length) return;
      at.ease(dt);
      grown += (1 - grown) * (live ? 1 - Math.exp(-dt * 2.6) : 1);
      const { n, now, end, X, Y } = place(w), big = H > 90;
      const val = (d: number) => {
        const a = Math.max(0, Math.min(n, Math.floor(d))), b = Math.min(n, a + 1);
        return (sofar[a] ?? now) + ((sofar[b] ?? now) - (sofar[a] ?? now)) * Math.max(0, Math.min(1, d - a));
      };
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      const ink = c.ink.map(Math.round).join();
      if (budget) {
        const g = ctx.createLinearGradient(0, 0, w, 0);
        g.addColorStop(0, `rgba(${ink},.05)`);
        g.addColorStop(1, `rgba(${ink},.5)`);
        ctx.strokeStyle = g;
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(0, Y(budget));
        ctx.lineTo(w, Y(budget));
        ctx.stroke();
      }
      if (of !== c) (of = c), (dust = spark(c.ink, 0.1));
      if (last.length > 1)
        for (let i = 0; i < 260; i++) {
          const p = ps[i]!, d = p.k * (last.length - 1), a = Math.floor(d), v = last[a]! + ((last[a + 1] ?? last[a]!) - last[a]!) * (d - a), z = 1.4 + p.s * 0.6;
          ctx.globalAlpha = 0.16 + p.k * 0.3;
          ctx.drawImage(dust!, X((d / (last.length - 1)) * (days - 1)) - z / 2, Y(v) + p.v * 1.6 - z / 2, z, z);
        }
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      const head = n * grown;
      for (const p of ps) {
        // Denser and brighter toward today; the light runs up the tail.
        const k = live ? (p.k + t * 0.05) % 1 : p.k, f = Math.sqrt(k), d = head * f, x = X(d), lean = p.v * (1.2 + (1 - f) * 4 + Math.sin(t * 1.4 + p.seed) * 0.6) * (big ? 1.9 : 1);
        let y = Y(val(d)) + lean;
        const mx = x - at.x, my = y - at.y, q = Math.hypot(mx, my) || 1;
        y += (my / q) * 14 * at.on * Math.max(0, 1 - q / 34) ** 2;
        const z = p.s * (1.2 + f * 1.1) * (big ? 1.15 : 1);
        ctx.globalAlpha = c.dark ? 0.1 + f * f * 0.5 : 0.2 + f * f * 0.7;
        ctx.drawImage(lit(all, 0.05 + (x / w) * 0.9), x - z / 2, y - z / 2, z, z);
      }
      // Ahead of today: where it goes at this pace.
      const ahead = end === null ? 0 : days - 1 - n, grow = big ? 1.5 : 1;
      for (let i = 1; i <= ahead; i++) {
        const x = X(n + i), y = Y(now + ((end! - now) * i) / Math.max(1, ahead)), z = (5 + 1.6 * Math.sin(t * 3 - i * 0.7)) * grow;
        ctx.globalAlpha = (0.25 + 0.45 * Math.max(0, Math.sin(t * 2.2 - i * 0.55)) + (live ? 0 : 0.3)) * grown;
        ctx.drawImage(lit(all, 0.05 + (x / w) * 0.9), x - z / 2, y - z / 2, z, z);
      }
      const hx = X(head), hy = Y(val(head));
      for (const [z, al] of [[38, 0.45], [16, 0.9]] as const) {
        ctx.globalAlpha = al;
        const s = z * grow * (1 + 0.07 * Math.sin(t * 2.6));
        ctx.drawImage(lit(all, 0.05 + (hx / w) * 0.9), hx - s / 2, hy - s / 2, s, s);
      }
      ctx.globalCompositeOperation = "source-over";
      ctx.globalAlpha = 1;
      ctx.fillStyle = `rgb(${ink})`;
      ctx.beginPath();
      ctx.arc(hx, hy, 3.2 * Math.sqrt(grow), 0, 7);
      ctx.fill();
    }, 30);
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void sofar, void days, void budget, void ends, void last, drawn?.kick()));
</script>

<div class="vs" role="img" aria-label={label} style:height="{H}px" bind:clientWidth={wide}>
  <canvas bind:this={cv} aria-hidden="true"></canvas>
  {#if says && wide}
    {#if budget}<span class:r={!at.over} style:top="{at.budget}px">{says.budget}</span>{/if}
    {#if says.end}<span class="r" style:top="{at.end}px"><b>{says.end}</b></span>{/if}
    {#if last.at(-1)}<span class="r" style:top="{at.last}px">{says.last}</span>{/if}
    <span style:top="{H - 8}px">{says.first}</span>
    {#if at.now}<span class="c" style:top="{H - 8}px" style:left="{at.today}px"><b>today</b></span>{/if}
    {#if !at.now || at.today < wide - 90}<span class="r" style:top="{H - 8}px">{says.final}</span>{/if}
  {/if}
</div>

<style>
  .vs {
    position: relative;
    width: 100%;
  }
  span {
    position: absolute;
    left: 0;
    transform: translateY(-50%);
    font-size: var(--t-cap);
    line-height: 1;
    color: var(--mute);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
    text-shadow: 0 0 3px var(--surface), 0 0 6px var(--surface);
    pointer-events: none;
  }
  .r {
    left: auto;
    right: 4px;
  }
  .c {
    transform: translate(-50%, -50%);
  }
  b {
    color: var(--ink);
    font-weight: 600;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
</style>
