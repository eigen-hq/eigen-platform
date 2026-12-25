<script lang="ts">
  // Many things that were looked at, a point of light each (E-587), and the
  // ones that are not as they should be large and red among them. The check
  // passes over them as a slow wave, and the pointer lights them up. From
  // 1,200 on a point stands for several.
  import { onMount } from "svelte";
  import { fit, hand, lights, lit, loop, palette, spark } from "../motion";

  let { n, bad = 0, label }: { n: number; bad?: number; label: string } = $props();
  const P = 9;
  let w = $state(0), cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  const all = $derived(Math.ceil(n / Math.max(1, Math.ceil(n / 1200))));
  const cols = $derived(Math.max(1, Math.floor(w / P)));
  const rows = $derived(Math.ceil(all / cols));
  // Where the bad ones lie says nothing; they are spread so each is seen.
  const hit = $derived(new Set(Array.from({ length: Math.min(bad, all) }, (_, i) => Math.floor(((i + 0.62) / Math.max(1, Math.min(bad, all))) * all))));

  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(el), at = hand(el), glow = lights();
    let red: HTMLCanvasElement | undefined, of: unknown, age = 0;
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look(), sparks = glow(c);
      if (!w) return;
      if (of !== c) (of = c), (red = spark(c.bad, 0.3));
      at.ease(dt);
      age += dt;
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      const gap = w / cols;
      for (let i = 0; i < all; i++) {
        const x = ((i % cols) + 0.5) * gap, y = (Math.floor(i / cols) + 0.5) * P, k = x / w, is = hit.has(i);
        const wave = live ? Math.max(0, Math.sin(k * 5 + y * 0.012 - t * 0.8)) ** 6 : 0, near = at.on * Math.max(0, 1 - Math.hypot(x - at.x, y - at.y) / 60);
        const here = live ? Math.min(1, Math.max(0, age * 2.6 - k * 2.2)) : 1, z = is ? 24 : 7.5 + 2.5 * wave + 5 * near;
        ctx.globalAlpha = here * (is ? 1 : Math.min(1, 0.5 + 0.45 * wave + 0.5 * near));
        // The green and blue of the gradient; the rest is close to red.
        ctx.drawImage(is ? red! : lit(sparks, 0.03 + k * 0.3), x - z / 2, y - z / 2, z, z);
      }
      ctx.globalAlpha = 1;
    }, 20);
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void all, void cols, void hit, drawn?.kick()));
</script>

<div bind:clientWidth={w} role="img" aria-label={label} style:height="{Math.max(1, rows) * P}px"><canvas bind:this={cv} aria-hidden="true"></canvas></div>

<style>
  div {
    position: relative;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
</style>
