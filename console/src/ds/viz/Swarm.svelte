<script lang="ts">
  // Who uses which app (E-587): every person is a point of light that
  // circles around the app's logo, in its color. An app hardly anyone opens
  // sits there almost alone. Each app opens its page.
  import { onMount } from "svelte";
  import type { Mark } from "../../lib/logos";
  import { along, dice, drift, fit, hand, loop, palette, rgb, shown, spark, type RGB } from "../motion";
  import AppIcon from "../AppIcon.svelte";

  let { apps, label }: { apps: { title: string; mark?: Mark; n: number; /** Hardly anyone opens it. */ low: boolean; href: string; note: string }[]; label: string } = $props();

  const SIZE = 34;
  let host = $state<HTMLElement>(), cv = $state<HTMLCanvasElement>(), drawn: ReturnType<typeof loop> | undefined;
  type P = { i: number; ring: number; a: number; r: number; s: number; seed: number; x: number; y: number; vx: number; vy: number };

  onMount(() => {
    const el = cv!, ctx = el.getContext("2d")!, look = palette(el), at = hand(el, host!), R = dice(5);
    let spots: { x: number; y: number }[] = [], ps: P[] = [], of: unknown, paint: unknown, dots: HTMLCanvasElement[] = [];
    const measure = () => {
      const o = el.getBoundingClientRect();
      spots = [...host!.querySelectorAll(".ic")].map((n) => n.getBoundingClientRect()).map((b) => ({ x: b.left + b.width / 2 - o.left, y: b.top + b.height / 2 - o.top }));
    };
    function born() {
      of = apps;
      // Up to eighty fit around a logo; with more in an app, a point stands for several.
      const each = Math.max(1, Math.ceil(Math.max(...apps.map((a) => a.n)) / 80));
      ps = apps.flatMap((app, i) => {
        const many = Math.ceil(app.n / each);
        return Array.from({ length: many }, (_, j) => {
          let ring = 0, k = j, left = many;
          while (k >= 20 + ring * 6) (k -= 20 + ring * 6), (left -= 20 + ring * 6), ring++;
          return { i, ring, a: (k / Math.min(left, 20 + ring * 6)) * 6.283 + ring, r: SIZE * 0.83 + ring * 7 + (R() - 0.5) * 2.4, s: 8.5 + R() * 3, seed: R() * 40, x: R() * el.clientWidth, y: -20 - R() * 60, vx: 0, vy: 0 };
        });
      });
    }
    drawn = loop(el, (dt, t, live) => {
      const { w, h, dpr } = fit(el), c = look();
      if (!w || !spots.length) return;
      if (of !== apps) born();
      if (paint !== c || dots.length !== apps.length) {
        paint = c;
        dots = apps.map((a, i) => {
          const own: RGB = a.low ? c.ink : a.mark && "hex" in a.mark ? shown(rgb(`#${a.mark.hex}`), c.dark) : along(c.ramp, (i * 0.618) % 1);
          return spark(own, 0.24);
        });
      }
      at.ease(dt);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);
      ctx.globalCompositeOperation = c.dark ? "lighter" : "source-over";
      for (const p of ps) {
        const o = spots[p.i];
        if (!o) continue;
        // They turn faster around the app one points at.
        const near = at.on * Math.max(0, 1 - Math.hypot(at.x - o.x, at.y - o.y) / 70);
        if (live) p.a += (p.ring % 2 ? -1 : 1) * (0.26 - p.ring * 0.03 + near * 1.5) * dt;
        const r = p.r + drift(p.seed, p.a, t) * 1.8 + near * 3, tx = o.x + Math.cos(p.a) * r, ty = o.y + Math.sin(p.a) * r;
        if (live) {
          const damp = Math.exp(-dt * 8);
          p.vx = (p.vx + (tx - p.x) * 70 * dt) * damp;
          p.vy = (p.vy + (ty - p.y) * 70 * dt) * damp;
          p.x += p.vx * dt;
          p.y += p.vy * dt;
        } else [p.x, p.y] = [tx, ty];
        ctx.globalAlpha = (apps[p.i]!.low ? 0.8 : 1) * (0.86 + 0.14 * Math.sin(t * 2 + p.seed * 5));
        const z = p.s * (1 + near * 0.25) * (c.dark ? 1 : 1.15);
        ctx.drawImage(dots[p.i]!, p.x - z / 2, p.y - z / 2, z, z);
      }
      ctx.globalAlpha = 1;
    }, 20);
    const sized = new ResizeObserver(() => (measure(), drawn?.kick()));
    sized.observe(host!);
    return () => (drawn?.stop(), at.stop(), sized.disconnect());
  });
  $effect(() => (void apps, drawn?.kick()));
</script>

<div class="sw" role="group" aria-label={label} bind:this={host}>
  <canvas bind:this={cv} aria-hidden="true"></canvas>
  {#each apps as a (a.href)}
    <a href={a.href} class:lo={a.low} title="{a.title}: {a.note}" aria-label="{a.title}: {a.note}"><span class="ic"><AppIcon title={a.title} mark={a.mark} size={SIZE} /></span><em data-i={String(a.n)}></em></a>
  {/each}
</div>

<style>
  .sw {
    position: relative;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.25rem, 1fr));
    margin: var(--s3) calc(var(--s3) * -1) 0;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
  a {
    position: relative;
    display: grid;
    justify-items: center;
    padding: 26px 0 10px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
  }
  .ic {
    display: block;
    transition: scale var(--d2) var(--ease);
  }
  a:hover .ic {
    scale: 1.08;
  }
  .lo .ic {
    filter: saturate(0.25);
    opacity: 0.55;
  }
  em {
    margin-top: 24px;
    font-style: normal;
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .lo em {
    color: var(--mute);
  }
</style>
