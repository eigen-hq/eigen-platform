<script lang="ts">
  // What fills a disk, as one vessel (E-587): the liquid stands as high as
  // the disk is full, and each thing floats in it as a bubble, as large as
  // its share of the liquid. What no bubble holds is the rest. What nobody
  // uses any more lies on the ground as an empty shell. The one nearest to
  // the pointer leans toward it, the others make room.
  import { onMount, type Snippet } from "svelte";
  import { drift, hand, loop } from "../motion";
  import { float } from "./float";
  import Tank from "./Tank.svelte";

  type Item = { key: string; title: string; size: number; /** Its size in words. */ text: string; /** More about it, on hover and for screen readers. */ more?: string; /** Nobody uses it any more. */ spare?: boolean };
  let { pct, bad = false, used, items, rest, height, label, lead, onopen, children }: {
    /** How full it is, 0 to 100. */ pct: number;
    bad?: boolean;
    /** All that is in it, in the items' unit. */ used: number;
    items: Item[];
    /** What no bubble holds. */ rest?: { key: string; title: string; text: string };
    height: number;
    label: string;
    lead: Snippet<[string, number]>;
    onopen?: (key: string) => void;
    /** What stands in the air above it. */ children?: Snippet;
  } = $props();

  let host = $state<HTMLElement>(), w = $state(0), /** Ten rem: larger once the person's letters are. */ ten = $state(160), air = $state({ w: 0, h: 0 }), ground = $state({ w: 0, h: 0 });
  const level = $derived((Math.min(100, Math.max(0, pct)) / 100) * (height - 8));
  // The words stand in the air, or under the surface where the air is too low for them.
  const high = $derived(height - level < air.h ? height - level + 6 : 0);
  const places = $derived(
    w ? float(items.map((i) => ({ key: i.key, size: i.size, sunk: i.spare })), used, w, height, level, [
      ...(children ? [{ x0: 0, y0: high, x1: air.w + 12, y1: high + air.h }] : []),
      ...(rest ? [{ x0: 0, y0: height - ground.h - 6, x1: ground.w + 12, y1: height }] : []),
    ], ten / 160) : [],
  );
  const shown = $derived(places.map((p) => ({ ...p, item: items.find((i) => i.key === p.key)! })));
  const els: Record<string, HTMLElement | undefined> = $state({});

  let drawn: ReturnType<typeof loop> | undefined;
  onMount(() => {
    const at = hand(host!), now = new Map<string, { x: number; y: number; vx: number; vy: number }>();
    drawn = loop(host!, (dt, t, live) => {
      at.ease(dt);
      // How far the pointer is from each one's rim.
      const far = (p: { x: number; y: number; r: number }) => Math.hypot(p.x - at.x, p.y - at.y) - p.r;
      const near = at.on > 0.1 && places.length ? places.reduce((a, b) => (far(b) < far(a) ? b : a)) : undefined;
      places.forEach((p, i) => {
        const el = els[p.key];
        if (!el) return;
        // Each rises from the ground the first time.
        let b = now.get(p.key);
        if (!b) now.set(p.key, (b = live ? { x: p.x, y: height + p.hh + i * 26, vx: 0, vy: 0 } : { x: p.x, y: p.y, vx: 0, vy: 0 }));
        if (live) {
          const calm = items.find((x) => x.key === p.key)?.spare ? 0.25 : 1;
          let tx = p.x + drift(i * 3.1, 1, t * 0.7) * 7 * calm, ty = p.y + drift(i * 1.7, 4, t * 0.9) * 6 * calm;
          const dx = p.x - at.x, dy = p.y - at.y, d = Math.hypot(dx, dy) || 1, edge = d - p.r;
          if (p === near && edge < 50) {
            const lean = edge > 0 ? -10 : 0;
            (tx = p.x + (dx / d) * lean), (ty = p.y + (dy / d) * lean);
          } else {
            const push = 30 * at.on * Math.max(0, 1 - Math.max(0, edge) / 110) ** 2;
            (tx += (dx / d) * push), (ty += (dy / d) * push);
          }
          b.vx = (b.vx + (tx - b.x) * 22 * dt) * Math.exp(-dt * 4.4);
          b.vy = (b.vy + (ty - b.y) * 22 * dt) * Math.exp(-dt * 4.4);
          (b.x += b.vx * dt), (b.y += b.vy * dt);
        } else (b.x = p.x), (b.y = p.y);
        el.style.transform = `translate(${(b.x - p.hw).toFixed(2)}px, ${(b.y - p.hh).toFixed(2)}px)`;
      });
    }, 30);
    return () => (drawn?.stop(), at.stop());
  });
  $effect(() => (void places, void shown.map((p) => els[p.key]), drawn?.kick()));
  // Its color is the gradient's at its place.
  const hue = (x: number) => {
    const k = Math.max(0, Math.min(2.999, (x / (w || 1)) * 3)), i = Math.floor(k);
    return `color-mix(in oklch, var(--g${i + 2}) ${Math.round((k - i) * 100)}%, var(--g${i + 1}))`;
  };
</script>

<div class="vs" class:bad bind:this={host} bind:clientWidth={w} style:height="{height}px">
  <i class="ten" bind:offsetWidth={ten}></i>
  {#if host}<Tank {pct} {bad} {label} {height} area={host} />{/if}
  {#if children}<div class="air" style:top="{high}px" bind:clientWidth={air.w} bind:clientHeight={air.h}>{@render children()}</div>{/if}
  <div class="all" role={onopen ? "group" : undefined} aria-label={onopen ? label : undefined} aria-hidden={onopen ? undefined : "true"}>
    {#if rest}
      <svelte:element this={onopen ? "button" : "div"} class="rest" role={onopen ? undefined : "presentation"} type={onopen ? "button" : undefined} aria-label={onopen ? `${rest.title}, ${rest.text}: open` : undefined} onclick={onopen && (() => onopen(rest.key))} bind:clientWidth={ground.w} bind:clientHeight={ground.h}>{@render lead(rest.key, 24)}<span><b>{rest.title}</b>{" "}<small>{rest.text}</small></span></svelte:element>
    {/if}
    {#each shown as p (p.key)}
      <svelte:element
        this={onopen ? "button" : "div"}
        bind:this={els[p.key]}
        class="bub {p.name && `n-${p.name}`}"
        class:spare={p.item.spare}
        role={onopen ? undefined : "presentation"}
        type={onopen ? "button" : undefined}
        style:width="{2 * p.hw}px"
        style:height="{2 * p.hh}px"
        style:--r="{p.r}px"
        style:--c={hue(p.x)}
        title="{p.item.title}: {p.item.text}{p.item.more ? `, ${p.item.more}` : ''}"
        aria-label={onopen ? `${p.item.title}, ${p.item.text}${p.item.more ? `, ${p.item.more}` : ""}: open` : undefined}
        onclick={onopen && (() => onopen(p.key))}
      >
        <span class="o">{@render lead(p.key, Math.round(Math.min(p.name === "in" ? 32 : 28, p.r * 1.05)))}{#if p.name === "in"}<b>{p.item.title}</b>{" "}<small>{p.item.text}</small>{/if}</span>
        {#if p.name === "under"}<b>{p.item.title}</b>{" "}<small>{p.item.text}</small>{/if}
      </svelte:element>
    {/each}
  </div>
</div>

<style>
  .vs {
    position: relative;
    overflow: hidden;
    border-radius: 0 0 var(--r-md) var(--r-md);
  }
  .ten {
    position: absolute;
    width: 10rem;
    visibility: hidden;
  }
  .all {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
  .air {
    position: absolute;
    left: 0;
    z-index: 1;
    max-width: 100%;
    padding: 4px 14px;
    pointer-events: none;
    text-shadow: 0 0 4px var(--surface), 0 0 10px var(--surface);
  }
  .rest,
  .bub {
    position: absolute;
    border: 0;
    padding: 0;
    background: none;
    color: inherit;
    font: inherit;
  }
  button.rest,
  button.bub {
    pointer-events: auto;
    cursor: pointer;
  }
  .rest {
    left: 0;
    bottom: 0;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 4px 14px 10px;
    border-radius: var(--r-md);
    text-align: left;
    text-shadow: 0 0 4px var(--surface), 0 0 10px var(--surface);
  }
  .bub {
    --c: var(--ink);
    top: 0;
    left: 0;
    display: flex;
    flex-direction: column;
    align-items: center;
    outline: 0;
    text-align: center;
    text-shadow: 0 0 3px var(--surface), 0 0 8px var(--surface);
    will-change: transform;
  }
  /* A bubble: a rim of light, a shine, and its logo in it. */
  .o {
    display: flex;
    flex: none;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    width: calc(2 * var(--r));
    height: calc(2 * var(--r));
    padding: 0 8px;
    border-radius: 50%;
    background:
      radial-gradient(22% 13% at 34% 13%, color-mix(in oklch, var(--white) 42%, transparent), transparent),
      radial-gradient(circle, transparent 48%, color-mix(in oklch, var(--c) 42%, transparent)),
      color-mix(in oklch, var(--surface) 45%, transparent);
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--c) 70%, transparent), 0 0 18px -2px color-mix(in oklch, var(--c) 50%, transparent);
    transition: scale var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  .bub:not(.n-in) .o {
    padding: 0;
  }
  .bub:is(button):is(:hover, :focus-visible) .o {
    scale: 1.06;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--c) 90%, var(--ink)), 0 0 30px 0 color-mix(in oklch, var(--c) 70%, transparent);
  }
  .bub:focus-visible .o,
  .rest:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .rest:is(button):hover b {
    color: var(--link);
  }
  /* Empty: only the shell is left. */
  .spare .o {
    background: color-mix(in oklch, var(--surface) 55%, transparent);
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--ink) 28%, transparent);
  }
  .bub b {
    max-width: 100%;
    margin-top: 4px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.25;
  }
  .all small {
    font-size: var(--t-micro);
    line-height: 1.25;
    white-space: nowrap;
    color: color-mix(in oklch, var(--ink) 80%, transparent);
    font-variant-numeric: tabular-nums;
  }
  .rest b,
  .rest small {
    display: block;
  }
  .rest b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .bad .bub,
  :global(:root:not([data-lv])) .bub {
    --c: var(--ink) !important;
  }
</style>
