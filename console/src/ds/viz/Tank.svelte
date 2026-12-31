<script lang="ts">
  // How full something is, as a liquid of light (E-587): its level is the
  // amount, and it sloshes when the pointer goes through it. Round it is an
  // orb for one of several; a mark says how high it stood at most. Empty it
  // stands still, and what empties runs out.
  import { onMount, type Snippet } from "svelte";
  import { theme } from "@cell/ui/theme";
  import { along, dice, fit, hand, lights, lit, loop, palette, spark, type RGB } from "../motion";
  import { stamps, type Spark } from "./stamps";

  let {
    pct,
    bad = false,
    label,
    height = 56,
    round = false,
    mark,
    said,
    area,
    children,
  }: {
    pct: number;
    bad?: boolean;
    label: string;
    height?: number;
    /** As an orb, as wide as it is high. */
    round?: boolean;
    /** How high it stood at most, 0 to 100. */
    mark?: number;
    /** What the mark says, beside it. */
    said?: string;
    /** Where the pointer moves it from, when something lies over it. */
    area?: HTMLElement;
    /** What stands in front of it, such as its number. */
    children?: Snippet;
  } = $props();

  let cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(), at = hand(el, area), glow = lights(), dots = stamps(ctx), R = dice(9), N = 64;
    const y = new Float32Array(N), v = new Float32Array(N);
    const bits = Array.from({ length: round ? 14 : 420 }, () => ({ x: R(), k: R(), s: 2 + R() * R() * 5, seed: R() * 40 }));
    let level = 0, red: Spark | undefined, of: unknown;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look();
      if (!w) return;
      if (pct <= 0 && (level < 1 || !live)) return (level = 0), ctx.clearRect(0, 0, el.width, el.height);
      if (of !== c) (of = c), (red = spark(c.css("var(--warn)")));
      at.ease(dt);
      const full = Math.min(100, Math.max(0, pct)) / 100, to = full * (h - (round ? 4 : 8)), many = round ? 14 : Math.min(bits.length, Math.max(70, (w * h) / 700));
      level += (to - level) * (live ? 1 - Math.exp(-dt * 2.4) : 1);
      const all = glow(c), col = (k: number): RGB => (bad ? c.css("var(--warn)") : theme.level ? along(c.ramp, k) : c.ink);
      if (live) {
        // The surface is a row of springs that pull at their neighbors.
        // Deep down the pointer hardly stirs it.
        const hit = Math.round((at.x / w) * (N - 1)), top = h - level, stir = at.on * Math.exp(-Math.max(0, at.y - top) / 70);
        if (at.on > 0.1 && at.y > top - 12) for (let i = Math.max(0, hit - 3); i <= Math.min(N - 1, hit + 3); i++) v[i]! += (Math.max(-500, Math.min(500, at.vy + Math.abs(at.vx) * 0.5)) * dt * 5 * stir) / (1 + Math.abs(i - hit));
        for (let s = 0; s < 3; s++) {
          for (let i = 0; i < N; i++) v[i]! += (((y[i - 1] ?? y[i]!) + (y[i + 1] ?? y[i]!) - 2 * y[i]!) * 0.24 - y[i]! * 0.012) * 60 * dt;
          for (let i = 0; i < N; i++) (v[i]! *= Math.exp(-dt * 0.7)), (y[i]! += v[i]! * dt * 12);
        }
        // However wildly it is stirred, the whole wave stays low and keeps its shape.
        const peak = y.reduce((m, q) => Math.max(m, Math.abs(q)), 12);
        if (peak > 12) for (let i = 0; i < N; i++) (y[i]! *= 12 / peak), (v[i]! *= 12 / peak);
      }
      const surface = (k: number) => {
        const i = k * (N - 1), a = Math.floor(i), b = Math.min(N - 1, a + 1);
        return h - level + y[a]! + (y[b]! - y[a]!) * (i - a) + Math.sin(k * (round ? 4 : 11) + t * 1.5) * 1.5 + Math.sin(k * (round ? 2.5 : 5) - t * 1.1) * 1.8;
      };
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      const body = (al: number) => {
        const g = ctx.createLinearGradient(0, 0, w, 0);
        for (let i = 0; i <= 6; i++) g.addColorStop(i / 6, `rgba(${col(0.06 + (i / 6) * (round ? 0.5 : 0.88)).map(Math.round).join()},${al})`);
        return g;
      };
      const line = () => {
        for (let x = 0; x <= w; x += 4) ctx.lineTo(x, surface(x / w));
        ctx.lineTo(w, surface(1));
      };
      ctx.beginPath();
      ctx.moveTo(0, h);
      line();
      ctx.lineTo(w, h);
      ctx.fillStyle = body(c.dark ? 0.26 : 0.2);
      ctx.fill();
      ctx.save();
      ctx.clip();
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      for (let i = 0; i < many; i++) {
        const b = bits[i]!;
        // Small lights rise through it and go out at the surface.
        const f = (b.k + (live ? t * (0.05 + b.s * 0.012) : 0)) % 1, x = (b.x + Math.sin(t * 0.5 + b.seed) * 0.012) * w, yy = h - f * level, z = b.s * 2;
        dots.put(bad ? red! : lit(all, b.x * (round ? 0.55 : 1)), x, yy, z, Math.min(1, f * 5, (1 - f) * 4 + 0.15) * 0.9);
      }
      dots.flush(dpr);
      ctx.restore();
      ctx.globalAlpha = 1;
      ctx.beginPath();
      line();
      for (const [wide, al] of [[7, 0.16], [2, 1]] as const) {
        ctx.lineWidth = wide;
        ctx.strokeStyle = body(al);
        ctx.stroke();
      }
    }, 20);
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void pct, void bad, drawn?.kick()));
</script>

<div class="tk" class:round class:bad role="img" aria-label={label} style:height="{height}px" style:width={round ? `${height}px` : undefined}>
  <canvas bind:this={cv} aria-hidden="true"></canvas>
  {#if mark !== undefined}<i class:low={mark > 70} style:bottom="{Math.min(100, Math.max(0, mark))}%">{#if said}<small>{said}</small>{/if}</i>{/if}
  {#if children}<span>{@render children()}</span>{/if}
</div>

<style>
  .tk {
    position: relative;
    width: 100%;
    overflow: hidden;
    border-radius: 0 0 var(--r-md) var(--r-md);
    background: linear-gradient(transparent, color-mix(in oklch, var(--ink) 5%, transparent));
  }
  .round {
    flex: none;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 4%, transparent);
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 18%, transparent);
  }
  .round.bad {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  i {
    position: absolute;
    inset-inline: 0;
    z-index: 1;
    border-top: 1.5px dashed color-mix(in oklch, var(--ink) 45%, transparent);
  }
  /* Its word stands over the line, or under one close to the brim. */
  small {
    position: absolute;
    right: 10px;
    bottom: 5px;
    font-size: var(--t-cap);
    font-style: normal;
    white-space: nowrap;
    color: var(--t2);
    text-shadow: 0 0 3px var(--surface), 0 0 6px var(--surface);
  }
  .low small {
    top: 4px;
    bottom: auto;
  }
  span {
    position: absolute;
    inset: 0;
    display: grid;
    place-content: center;
    text-align: center;
    font-variant-numeric: tabular-nums;
    text-shadow: 0 0 3px var(--surface), 0 0 6px var(--surface), 0 0 9px var(--surface);
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
</style>
