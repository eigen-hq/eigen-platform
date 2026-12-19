<script lang="ts">
  // A month's spend as a comet (E-587): its tail is what was spent so far,
  // its head is today, and the sparks ahead are where it flies at this pace.
  // The budget is the ceiling above it.
  import { onMount } from "svelte";
  import { dice, fit, hand, lights, lit, loop, palette } from "../motion";

  let { sofar, days, budget, label, height: H = 60 }: { sofar: number[]; days: number; budget?: number; label: string; /** As a card's main picture it stands higher. */ height?: number } = $props();
  let cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;

  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(el), at = hand(el), glow = lights(), R = dice(3);
    const ps = Array.from({ length: H > 90 ? 900 : 320 }, () => ({ k: R(), v: (R() + R() + R() - 1.5) / 1.5, s: 1.6 + R() * R() * 4, seed: R() * 40 }));
    let grown = 0;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), all = glow(c);
      if (!w || !sofar.length) return;
      at.ease(dt);
      grown += (1 - grown) * (live ? 1 - Math.exp(-dt * 2.6) : 1);
      const n = Math.max(1, sofar.length - 1), now = sofar.at(-1)!, end = (now / n) * (days - 1), top = Math.max(budget ?? 0, end, now, 1) * 1.04;
      const X = (d: number) => 4 + (d / Math.max(1, days - 1)) * (w - 12), Y = (v: number) => h - 6 - (v / top) * (h - 14);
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
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      const head = n * grown;
      for (const p of ps) {
        // Denser and brighter toward today; the light runs up the tail.
        const k = live ? (p.k + t * 0.05) % 1 : p.k, f = Math.sqrt(k), d = head * f, x = X(d), lean = p.v * (1.2 + (1 - f) * 4 + Math.sin(t * 1.4 + p.seed) * 0.6);
        let y = Y(val(d)) + lean;
        const mx = x - at.x, my = y - at.y, q = Math.hypot(mx, my) || 1;
        y += (my / q) * 14 * at.on * Math.max(0, 1 - q / 34) ** 2;
        const z = p.s * (1.2 + f * 1.1);
        ctx.globalAlpha = c.dark ? 0.1 + f * f * 0.5 : 0.2 + f * f * 0.7;
        ctx.drawImage(lit(all, 0.05 + (x / w) * 0.9), x - z / 2, y - z / 2, z, z);
      }
      // Ahead of today: where it goes at this pace.
      const ahead = days - 1 - n;
      for (let i = 1; i <= ahead; i++) {
        const x = X(n + i), y = Y(now + ((end - now) * i) / Math.max(1, ahead)), z = 5 + 1.6 * Math.sin(t * 3 - i * 0.7);
        ctx.globalAlpha = (0.25 + 0.45 * Math.max(0, Math.sin(t * 2.2 - i * 0.55)) + (live ? 0 : 0.3)) * grown;
        ctx.drawImage(lit(all, 0.05 + (x / w) * 0.9), x - z / 2, y - z / 2, z, z);
      }
      const hx = X(head), hy = Y(val(head));
      for (const [z, al] of [[38, 0.45], [16, 0.9]] as const) {
        ctx.globalAlpha = al;
        const s = z * (1 + 0.07 * Math.sin(t * 2.6));
        ctx.drawImage(lit(all, 0.05 + (hx / w) * 0.9), hx - s / 2, hy - s / 2, s, s);
      }
      ctx.globalCompositeOperation = "source-over";
      ctx.globalAlpha = 1;
      ctx.fillStyle = `rgb(${ink})`;
      ctx.beginPath();
      ctx.arc(hx, hy, 3.2, 0, 7);
      ctx.fill();
    });
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void sofar, void days, void budget, drawn?.kick()));
</script>

<div class="vs" role="img" aria-label={label} style:height="{H}px"><canvas bind:this={cv} aria-hidden="true"></canvas></div>

<style>
  .vs {
    position: relative;
    width: 100%;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
</style>
