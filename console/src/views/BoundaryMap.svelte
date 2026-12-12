<script lang="ts">
  // The picture of who gets in and what leaves (E-511): the cell in the
  // middle with its apps, who reaches them on the left, what leaves on the
  // right. Without a choice, each item's line stops at the cell's edge: what
  // crosses it. An item pressed, hovered or focused draws its own lines to
  // the apps it joins; the drawer says the rest.
  import { tick } from "svelte";
  import { linesOf, type Item, type Line } from "../lib/boundary";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";

  let {
    items,
    lines,
    place,
    selected,
    logo,
    onpick,
  }: {
    items: Item[];
    lines: Line[];
    place: string;
    selected: string;
    logo: (id: string) => { name: string; spec?: unknown } | undefined;
    onpick: (id: string) => void;
  } = $props();

  let wrap = $state<HTMLElement>();
  let hover = $state("");
  const active = $derived(hover || selected);
  const ins = $derived(items.filter((i) => i.side === "in"));
  const outs = $derived(items.filter((i) => i.side === "out"));
  const apps = $derived(items.filter((i) => i.side === "cell" && i.id.startsWith("app:")));
  const core = $derived(items.filter((i) => i.side === "cell" && !i.id.startsWith("app:") && lines.some((l) => l.from === i.id || l.to === i.id)));
  const joined = $derived(new Set(active ? linesOf(lines, active).flatMap((l) => [l.from, l.to]) : []));

  type Path = { key: string; d: string; on: boolean; warn: boolean };
  let paths = $state<Path[]>([]);
  let box = $state({ w: 0, h: 0 });

  function curve(x1: number, y1: number, x2: number, y2: number) {
    const dx = Math.max(24, (x2 - x1) / 2);
    return `M${x1.toFixed(1)} ${y1.toFixed(1)} C${(x1 + dx).toFixed(1)} ${y1.toFixed(1)} ${(x2 - dx).toFixed(1)} ${y2.toFixed(1)} ${x2.toFixed(1)} ${y2.toFixed(1)}`;
  }

  function draw() {
    if (!wrap) return;
    const o = wrap.getBoundingClientRect();
    box = { w: o.width, h: o.height };
    const rect = (id: string) => {
      const el = wrap?.querySelector(`[data-id="${CSS.escape(id)}"]`);
      if (!el) return null;
      const r = el.getBoundingClientRect();
      return { l: r.left - o.left, r: r.right - o.left, t: r.top - o.top, b: r.bottom - o.top, y: (r.top + r.bottom) / 2 - o.top };
    };
    const cell = rect("cell");
    if (!cell) return;
    const inside = (y: number) => Math.min(Math.max(y, cell.t + 24), cell.b - 24);
    const out: Path[] = [];
    if (!active) {
      // One line per item, to the cell's edge.
      const seen = new Set<string>();
      for (const l of lines) {
        const id = l.from.startsWith("in:") ? l.from : l.to;
        if (seen.has(id)) continue;
        seen.add(id);
        const r = rect(id);
        if (!r) continue;
        const warn = lines.some((x) => (x.from === id || x.to === id) && x.warn);
        out.push(id.startsWith("in:") ? { key: id, d: curve(r.r, r.y, cell.l, inside(r.y)), on: false, warn } : { key: id, d: curve(cell.r, inside(r.y), r.l, r.y), on: false, warn });
      }
    } else {
      for (const l of linesOf(lines, active)) {
        const a = rect(l.from);
        const b = rect(l.to);
        if (!a || !b) continue;
        const toCell = l.to === "cell";
        const fromCell = l.from === "cell";
        const x1 = fromCell ? cell.r : a.r;
        const y1 = fromCell ? inside(b.y) : a.y;
        const x2 = toCell ? cell.l : b.l;
        const y2 = toCell ? inside(a.y) : b.y;
        out.push({ key: `${l.from}>${l.to}`, d: curve(x1, y1, x2, y2), on: true, warn: !!l.warn });
      }
    }
    paths = out;
  }

  $effect(() => {
    void active;
    void items;
    void lines;
    tick().then(draw);
  });
  $effect(() => {
    if (!wrap) return;
    const ro = new ResizeObserver(() => draw());
    ro.observe(wrap);
    return () => ro.disconnect();
  });

  const pressed = (id: string) => selected === id;
  const dim = (id: string) => !!active && !joined.has(id) && active !== id;
</script>

{#snippet node(it: Item)}
  <button
    type="button"
    class="node"
    class:warn={it.tone === "warn"}
    class:on={pressed(it.id)}
    class:dim={dim(it.id)}
    data-id={it.id}
    aria-pressed={pressed(it.id)}
    onclick={() => onpick(it.id)}
    onmouseenter={() => (hover = it.id)}
    onmouseleave={() => (hover = "")}
    onfocus={() => (hover = it.id)}
    onblur={() => (hover = "")}
  >
    <Logo keys={it.logo ?? []} icon={it.icon} title={it.label} size={32} />
    <span class="words"><strong>{it.label}</strong>{#if it.sub}<small>{it.sub}</small>{/if}</span>
  </button>
{/snippet}

<div class="map" bind:this={wrap}>
  <svg class="lines" width={box.w} height={box.h} aria-hidden="true">
    {#each paths as p (p.key)}
      <path d={p.d} class:on={p.on} class:warn={p.warn} vector-effect="non-scaling-stroke" />
    {/each}
  </svg>
  <section class="col" aria-labelledby="h-in">
    <h2 id="h-in" class="cap">Who gets in</h2>
    {#each ins as it (it.id)}{@render node(it)}{:else}<p class="none">Nobody from outside: no app has a way in yet.</p>{/each}
  </section>
  <section class="cell" data-id="cell" aria-labelledby="h-cell">
    <h2 id="h-cell" class="cap">Your cell<small>reached {place}</small></h2>
    <div class="apps">
      {#each apps as it (it.id)}
        {@const app = logo(it.id)}
        <button
          type="button"
          class="tile"
          class:on={pressed(it.id)}
          class:dim={dim(it.id)}
          data-id={it.id}
          aria-pressed={pressed(it.id)}
          aria-label="{it.label}: who gets in, where it goes"
          onclick={() => onpick(it.id)}
          onmouseenter={() => (hover = it.id)}
          onmouseleave={() => (hover = "")}
          onfocus={() => (hover = it.id)}
          onblur={() => (hover = "")}
        >
          <span class="face"><Logo app={app ?? { name: it.label }} title={it.label} size={40} /><span class="mark" class:open={it.icon === "globe"}><Icon name={it.icon} size={11} stroke={2.2} /></span></span>
          <span class="name">{it.label}</span>
        </button>
      {:else}
        <p class="none">No apps yet.</p>
      {/each}
    </div>
    {#if core.length}
      <div class="core">
        {#each core as it (it.id)}{@render node(it)}{/each}
      </div>
    {/if}
  </section>
  <section class="col" aria-labelledby="h-out">
    <h2 id="h-out" class="cap">What leaves</h2>
    {#each outs as it (it.id)}{@render node(it)}{:else}<p class="none">Nothing leaves the cell that it records.</p>{/each}
  </section>
</div>

<style>
  .map {
    position: relative;
    display: grid;
    grid-template-columns: minmax(200px, 260px) minmax(0, 1fr) minmax(200px, 280px);
    gap: 56px;
    align-items: start;
  }
  .lines {
    position: absolute;
    inset: 0;
    z-index: 1;
    overflow: visible;
    pointer-events: none;
  }
  path {
    fill: none;
    stroke: var(--color-line-strong);
    stroke-width: 1.25;
    transition: stroke 0.15s;
  }
  path.warn {
    stroke: var(--color-warn-edge);
  }
  path.on {
    stroke: var(--color-ink);
    stroke-width: 1.75;
  }
  path.on.warn {
    stroke: var(--color-warn);
  }
  .col {
    display: grid;
    gap: 8px;
  }
  .cap {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
    margin: 0 0 6px;
    font-size: 12px;
    font-weight: 500;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--color-muted);
  }
  .cap small {
    font-size: 12.5px;
    letter-spacing: 0;
    text-transform: none;
  }
  .node {
    position: relative;
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 9px 12px 9px 9px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    background: var(--color-surface);
    color: var(--color-ink);
    text-align: left;
    transition:
      border-color 0.15s,
      opacity 0.15s;
  }
  .node:hover {
    border-color: var(--color-line-strong);
  }
  .node.warn {
    border-color: var(--color-warn-edge);
    background: var(--color-warn-bg);
  }
  .node.on,
  .tile.on .face {
    outline: 2px solid var(--color-ink);
    outline-offset: 2px;
  }
  .dim {
    opacity: 0.45;
  }
  .words {
    display: grid;
    min-width: 0;
  }
  .words strong {
    overflow: hidden;
    font-size: 14px;
    font-weight: 500;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .words small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .node.warn small {
    color: var(--color-warn-text);
  }
  .cell {
    padding: 18px 18px 20px;
    border: 1.5px solid var(--color-line-strong);
    border-radius: var(--radius-hero);
    background: var(--color-surface-2);
  }
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(84px, 1fr));
    gap: 14px 8px;
  }
  .tile {
    position: relative;
    z-index: 2;
    display: grid;
    justify-items: center;
    gap: 6px;
    padding: 6px 2px;
    border: 0;
    border-radius: var(--radius-box);
    background: none;
    color: var(--color-ink);
    transition: opacity 0.15s;
  }
  .tile:hover .name {
    color: var(--color-ink);
  }
  .face {
    position: relative;
    display: inline-flex;
    border-radius: var(--radius-tile);
  }
  .mark {
    position: absolute;
    right: -5px;
    bottom: -5px;
    display: grid;
    place-items: center;
    width: 19px;
    height: 19px;
    border: 2px solid var(--color-surface-2);
    border-radius: 50%;
    background: var(--color-ink);
    color: var(--color-on-ink);
  }
  .mark.open {
    background: var(--color-warn);
  }
  .name {
    overflow: hidden;
    max-width: 100%;
    font-size: 12.5px;
    color: var(--color-text);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .core {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(170px, 1fr));
    gap: 8px;
    margin-top: 18px;
    padding-top: 16px;
    border-top: 1px dashed var(--color-line-strong);
  }
  .none {
    margin: 0;
    font-size: 13.5px;
    color: var(--color-muted);
  }
  @media (max-width: 960px) {
    .map {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
    .lines {
      display: none;
    }
    .col {
      grid-template-columns: repeat(auto-fill, minmax(160px, 1fr));
    }
    .col .cap,
    .col .none {
      grid-column: 1 / -1;
    }
    .node {
      align-items: flex-start;
    }
  }
</style>
