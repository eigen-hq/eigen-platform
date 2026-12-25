<script lang="ts">
  // How long something lasts, as a comet (E-587): its head is how full it is
  // today, the sparks ahead are the way it fills at the pace measured, and
  // where they end it meets its limit. It flies level when nothing grows.
  import { onMount } from "svelte";
  import { dice, fit, hand, lights, lit, loop, palette, spark, spread } from "../motion";

  let { pct, until, label, tight = false }: { /** How full it is now, 0 to 100. */ pct: number; /** When it is full, in words; "" when it never is at this pace. */ until: string; /** The picture in words. */ label: string; tight?: boolean } = $props();
  const H = 176, TOP = 30, LOW = 42;
  // Today stands further on where nothing lies ahead.
  const head = $derived(until ? 0.34 : 0.72);
  // The way left to the limit, opened up a little, so a disk that is nearly full still shows one.
  const y = $derived(TOP + 6 + (1 - Math.max(0, Math.min(100, pct)) / 100) ** 0.5 * (H - TOP - LOW - 6));

  let cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(el), at = hand(el), glow = lights(), R = dice(5);
    const tail = Array.from({ length: 640 }, () => ({ k: R(), v: spread(R), s: 2 + R() * R() * 5, seed: R() * 40 }));
    let grown = 0, red: HTMLCanvasElement | undefined, of: unknown;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c);
      if (!w) return;
      if (of !== c) (of = c), (red = spark(c.bad));
      at.ease(dt);
      grown += (1 - grown) * (live ? 1 - Math.exp(-dt * 2.6) : 1);
      const hx = w * head, end = w - 20, rise = until ? y - TOP : 0, lean = (rise * 0.6) / (end - hx);
      // It climbs a little faster the closer it gets; behind today it follows the same way down.
      const Y = (x: number) => (x < hx ? y + (hx - x) * lean : y - rise * (((k) => k * (0.6 + 0.4 * k))((x - hx) / (end - hx))));
      const part = (x: number, py: number) => {
        const dx = x - at.x, dy = py - at.y, d = Math.hypot(dx, dy) || 1;
        return py + (dy / d) * 16 * at.on * Math.max(0, 1 - d / 40) ** 2;
      };
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      if (until) {
        const ink = (tight ? c.bad : c.ink).map(Math.round).join(), g = ctx.createLinearGradient(0, 0, w, 0);
        g.addColorStop(0, `rgba(${ink},.04)`);
        g.addColorStop(1, `rgba(${ink},.6)`);
        ctx.fillStyle = g;
        ctx.fillRect(0, TOP, w, 1.5);
      }
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      for (const p of tail) {
        const k = live ? (p.k + t * 0.05) % 1 : p.k, f = Math.sqrt(k), x = hx * f * grown, py = part(x, Y(x) + p.v * (2.2 + (1 - f) * 10 + Math.sin(t * 1.4 + p.seed) * 0.7)), z = p.s * (1.3 + f * 1.3);
        ctx.globalAlpha = c.dark ? f * f * 0.6 : f * f * 0.85;
        ctx.drawImage(lit(all, (x / w) * 0.95), x - z / 2, py - z / 2, z, z);
      }
      const ahead = until ? Math.floor((end - hx - 14) / 13) : 0;
      for (let i = 1; i <= ahead; i++) {
        // A light runs up the way again and again, eased by the sine.
        const k = i / (ahead + 1), x = hx + 4 + k * (end - hx), up = Math.max(0, Math.sin(t * 1.7 - k * 6)) ** 3, z = 7 + 6 * up + (live ? 0 : 2), py = part(x, Y(x));
        ctx.globalAlpha = (0.55 + 0.45 * up + (live ? 0 : 0.2)) * Math.max(0, Math.min(1, grown * (ahead + 1) - i + 1));
        ctx.drawImage(tight && k > 0.6 ? red! : lit(all, (x / w) * 0.95), x - z / 2, py - z / 2, z, z);
      }
      const heads: [number, number, number, number, HTMLCanvasElement][] = [[hx * grown, 46, 0.5, 1, lit(all, head)], [hx * grown, 19, 0.95, 1, lit(all, head)]];
      if (until) heads.push([end, 34, 0.5 * grown, 0, tight ? red! : lit(all, 0.95)]);
      for (const [x, z, al, beat, img] of heads) {
        const s = z * (1 + 0.07 * Math.sin(t * 2.6 + beat));
        ctx.globalAlpha = al;
        ctx.drawImage(img, x - s / 2, Y(x) - s / 2, s, s);
      }
      ctx.globalCompositeOperation = "source-over";
      ctx.globalAlpha = 1;
      ctx.fillStyle = `rgb(${c.ink.map(Math.round).join()})`;
      ctx.beginPath();
      ctx.arc(hx * grown, Y(hx * grown), 4, 0, 7);
      ctx.fill();
      if (until) {
        ctx.fillStyle = `rgb(${c.surface.map(Math.round).join()})`;
        ctx.strokeStyle = `rgb(${(tight ? c.bad : c.ink).map(Math.round).join()})`;
        ctx.lineWidth = 2;
        ctx.globalAlpha = grown;
        ctx.beginPath();
        ctx.arc(end, TOP, 4.5, 0, 7);
        ctx.fill();
        ctx.stroke();
      }
    }, 30);
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void y, void head, void tight, drawn?.kick()));
</script>

<div class="fc" class:tight role="img" aria-label={label} style:height="{H}px">
  <canvas bind:this={cv} aria-hidden="true"></canvas>
  <span class="a" style:left="{head * 100}%" style:top="{y + 14}px"><b>{Math.round(pct)} %</b> today</span>
  {#if until}<span class="z"><b>full</b> {until}</span>{/if}
</div>

<style>
  .fc {
    position: relative;
    margin: var(--s3) 0;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  span {
    position: absolute;
    font-size: var(--t-cap);
    line-height: 1.35;
    white-space: nowrap;
    color: var(--mute);
  }
  .a {
    translate: -50% 0;
  }
  .z {
    top: 0;
    right: 12px;
  }
  b {
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .tight .z b {
    color: var(--bad);
  }
</style>
