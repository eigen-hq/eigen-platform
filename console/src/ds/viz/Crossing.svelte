<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { Tile } from "./Tiles.svelte";
  /** An app in the house: who gets to it and where it goes, by the ids on both sides. */
  export type Inside = { id: string; title: string; mark?: Mark; warn?: boolean; from: string[]; to: string[] };
</script>

<script lang="ts">
  // The house (E-511, E-587): the apps live inside, who gets in stands on
  // the left, the places outside on the right, and living threads lead
  // through its walls. Point at anything and what it is connected to stays
  // lit; an app stays lit once it is pressed.
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue } from "./Wires.svelte";
  import Tiles from "./Tiles.svelte";

  let { inn, apps, out, picked = "", label, sub, onapp, onopen }: { inn: Tile[]; apps: Inside[]; out: Tile[]; picked?: string; label: string; sub: string; onapp: (id: string) => void; onopen: (id: string) => void } = $props();

  let over = $state("");
  const at = $derived(over || picked);
  const lit = (id: string) => {
    if (!at || id === at) return true;
    const a = apps.find((x) => x.id === at);
    if (a) return a.from.includes(id) || a.to.includes(id);
    const x = apps.find((y) => y.id === id);
    return !!x && (x.from.includes(at) || x.to.includes(at));
  };
  // Threads from each name on the left to the house, and from it to each row on the right.
  const COLS = 3, id = $props.id();
  const rows = $derived(Array.from({ length: Math.ceil(out.length / COLS) }, (_, i) => out.slice(i * COLS, (i + 1) * COLS)));
  let host = $state<HTMLElement>(), w = $state(0), h = $state(0);
  let ways = $state.raw<{ inn: string[]; out: string[] }>({ inn: [], out: [] });
  $effect(() => {
    void [inn, out, h];
    if (!host || w < 680) return void (ways = { inn: [], out: [] });
    const o = host.getBoundingClientRect(), box = (e: Element) => e.getBoundingClientRect();
    const b = box(host.querySelector(".house")!), y = b.top - o.top + b.height * 0.6;
    // They turn close to the house, so they cross no name.
    const way = (x0: number, y0: number, x1: number, y1: number, a: number, z: number) => `M${x0} ${y0}C${x0 + (x1 - x0) * a} ${y0} ${x0 + (x1 - x0) * z} ${y1} ${x1} ${y1}`;
    ways = {
      inn: [...host.querySelectorAll(".inn .nm")].map(box).map((r) => way(r.right - o.left + 12, r.top - o.top + r.height / 2, b.left - o.left + b.width * 0.01, y, 0.9, 0.7)),
      out: [...host.querySelectorAll(".out .o")].filter((_, i) => i % COLS === 0).map(box).map((r) => way(b.right - o.left - b.width * 0.01, y, r.left - o.left - 8, r.top - o.top + r.height / 2, 0.3, 0.1)),
    };
  });
  const look = (here: boolean) => (!here ? "dim" : at ? "lit" : undefined);
  const strands = $derived<Strand[]>([
    ...ways.inn.flatMap((d, i) => (inn[i] ? [{ id: `in${i}`, d, both: true, flow: 0.4, color: inn[i].warn ? "var(--warn)" : hue(i / inn.length), look: look(lit(inn[i].id)) } as Strand] : [])),
    ...ways.out.flatMap((d, i) => (rows[i] ? [{ id: `out${i}`, d, dashed: true, flow: 0.4, color: rows[i].some((x) => x.warn) ? "var(--warn)" : hue(i / rows.length), look: look(rows[i].some((x) => lit(x.id))) } as Strand] : [])),
  ]);
</script>

<div class="cr" bind:this={host} bind:clientWidth={w} bind:clientHeight={h}>
  {#if strands.length}<Strands {strands} width={w} area={host} />{/if}
  <span class="cap2 h1">Comes in</span>
  <div class="inn">
    {#each inn as x (x.id)}
      <button type="button" class:warn={x.warn} class:dim={!lit(x.id)} onclick={() => onopen(x.id)} onpointerenter={() => (over = x.id)} onpointerleave={() => (over = "")} onfocus={() => (over = x.id)} onblur={() => (over = "")}>
        <span class="o">{#if x.mark}<AppIcon title={x.label} mark={x.mark} size={26} />{:else}<Icon name={x.icon ?? "user"} size={18} />{/if}</span>
        <span class="nm"><b>{x.label}</b>{#if x.sub}<small>{x.sub}</small>{/if}</span>
      </button>
    {:else}<span class="none">Nobody yet</span>{/each}
  </div>
  <div class="house" role="group" aria-label={label}>
    <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><defs><linearGradient {id}>{#each [1, 2, 3, 4] as g (g)}<stop offset={(g - 1) / 3} stop-color="var(--w{g})" />{/each}</linearGradient></defs><path d="M1 99V24L50 1.5L99 24V99Z" stroke="url(#{id})" vector-effect="non-scaling-stroke" /></svg>
    <div class="in">
      <span class="hl"><b>{label}</b><small>{sub}</small></span>
      <div class="apps">
        {#each apps as a, i (a.id)}
          <button type="button" class:on={picked === a.id} class:dim={!lit(a.id)} aria-pressed={picked === a.id} aria-label={a.title} title={a.title} style:--j={i} onclick={() => onapp(picked === a.id ? "" : a.id)} onpointerenter={() => (over = a.id)} onpointerleave={() => (over = "")} onfocus={() => (over = a.id)} onblur={() => (over = "")}><AppIcon title={a.title} mark={a.mark} size={38} />{#if a.warn}<i></i>{/if}</button>
        {/each}
      </div>
    </div>
  </div>
  <span class="cap2 h3">Goes out</span>
  <div class="out">{#if out.length}<Tiles items={out} onpick={onopen} onpoint={(id) => (over = id)} {lit} min={84} />{:else}<span class="none">Nothing leaves</span>{/if}</div>
</div>

<style>
  .cr {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 0.8fr) 48px minmax(0, 1fr) 48px minmax(0, 1.15fr);
    grid-template-rows: auto 1fr;
    gap: 8px 0;
    margin-top: var(--s5);
  }
  .h3 {
    grid-column: 5;
  }
  .inn,
  .house,
  .out {
    grid-row: 2;
  }
  .inn {
    display: grid;
    align-content: stretch;
    gap: 4px;
  }
  .inn button {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    text-align: left;
    transition:
      opacity var(--d2) var(--ease),
      background var(--d1) var(--ease);
  }
  .inn button:hover,
  .inn button:focus-visible {
    background: var(--tint2);
  }
  .o {
    flex: none;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
  }
  .warn .o {
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--warn) 60%, transparent), 0 0 20px color-mix(in oklch, var(--warn) 32%, transparent);
  }
  .nm {
    display: grid;
    min-width: 0;
  }
  .nm b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .nm small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }
  .none {
    align-self: center;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .dim {
    opacity: 0.22;
  }
  .house {
    --w1: var(--hl3);
    --w2: var(--hl3);
    --w3: var(--hl3);
    --w4: var(--hl3);
    position: relative;
    grid-column: 3;
    display: grid;
    min-height: 260px;
  }
  .house svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .house path {
    fill: var(--bg-page);
    stroke-width: 1.5;
    stroke-linejoin: round;
  }
  :global(:root[data-lv]) .house {
    --w1: var(--g1);
    --w2: var(--g2);
    --w3: color-mix(in oklch, var(--g2), var(--g3));
    --w4: var(--g2);
  }
  :global(:root[data-lv]) .house svg {
    filter: drop-shadow(0 0 14px color-mix(in oklch, var(--g2) 34%, transparent));
  }
  .in {
    position: relative;
    display: grid;
    align-content: center;
    justify-items: center;
    gap: var(--s4);
    padding: 26% 14px 18px;
  }
  .hl {
    display: grid;
    justify-items: center;
    font-size: var(--t-sm);
  }
  .hl b {
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .hl small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .apps {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 2px;
  }
  .apps button {
    position: relative;
    padding: 5px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    transition:
      opacity var(--d2) var(--ease),
      translate var(--d1) var(--ease);
  }
  .apps button:hover {
    translate: 0 -2px;
  }
  .apps .on {
    box-shadow: inset 0 0 0 2px var(--viz);
  }
  .apps i {
    position: absolute;
    top: 1px;
    right: 1px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--warn);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .out {
    grid-column: 5;
    align-self: center;
  }
  .out :global(.tls) {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  @media (prefers-reduced-motion: no-preference) {
    .apps button {
      animation: pop 0.4s calc(0.1s + var(--j) * 30ms) var(--ease) both;
    }
  }
  /* Narrow: from top to bottom, and the lines go. */
  @container sec (max-width: 720px) {
    .cr {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: none;
    }
    .cr > * {
      grid-column: 1;
      grid-row: auto;
    }
    .h3,
    .house {
      margin-top: var(--s3);
    }
    .in {
      padding-top: 22%;
    }
  }
</style>
