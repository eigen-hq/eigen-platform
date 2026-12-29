<script lang="ts">
  // The databases as they stand (E-1760): each machine a case, in it every
  // database as a drum, as large as its room and filled as far as it is full,
  // and on it whoever keeps or reads data there. All drums share one scale.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { sizeOf } from "../../lib/room";
  import { side, square, toScale } from "../../lib/scale";
  import { machineName, plural } from "../../lib/text";
  import Barrel from "../../ds/viz/Barrel.svelte";
  import { reach } from "./databases";
  import type { House, Housed } from "./housed";

  let { houses, named, onopen, lead }: { houses: House[]; named: (app: string) => string; onopen: (app: string) => void; lead: Snippet<[string]> } = $props();

  let wide = $state(1080);
  const small = $derived(wide <= 520);
  const W = $derived(small ? 92 : 104), H = $derived(Math.round(W * 0.95));
  const top = $derived(Math.max(0, ...houses.flatMap((h) => h.dbs.map((d) => d.room))));
  const unit = $derived(square(top)), cell = $derived(side(unit, top, W, H));
  const size = (d: Housed) => toScale([top, d.room], W, H, 22)[1]!;
  const full = (d: Housed) => (d.db.size === null || !d.room ? undefined : Math.min(100, (d.db.size / d.room) * 100));
  const says = (d: Housed) => (d.db.size === null ? `${sizeOf(d.room)} of room` : `${sizeOf(d.db.size)} of ${sizeOf(d.room)}`);

  // Too many on one machine: the largest, until the rest is asked for.
  let all = $state<string[]>([]);
  const MOST = $derived(small ? 6 : 12);
  const shown = (h: House) => (all.includes(h.machine) || h.dbs.length <= MOST + 1 ? h.dbs : h.dbs.slice(0, MOST));
</script>

<div class="hold" bind:clientWidth={wide}>
  <div class="hs" role="group" aria-label="Where the databases stand">
    {#each houses as h (h.machine)}
      <section class="box" style:flex-grow={Math.max(1, shown(h).length)} style:flex-basis="{Math.min(4, Math.max(2, shown(h).length)) * (small ? 116 : 132)}px" aria-label={h.machine ? machineName(h.machine) : "Your cell"}>
        <svelte:element this={h.machine ? "a" : "div"} href={h.machine ? `/machines/${h.machine}` : undefined} class="hd"><Icon name="server" size={18} /><b>{h.machine ? machineName(h.machine) : "Your cell"}</b></svelte:element>
        {#if h.dbs.length}
          <div class="ks" style:--col="{W + 4}px">
            {#each shown(h) as d (d.db.app)}
              {@const s = size(d)}{@const p = full(d)}
              <button type="button" class="k" onclick={() => onopen(d.db.app)}>
                <span class="us">
                  {#each d.users.slice(0, 3) as u (u)}<span class="u" title={named(u)}>{@render lead(u)}</span>{/each}
                  {#if d.users.length > 3}<span class="u n">+{d.users.length - 3}</span>{/if}
                  {#each d.tools as t (t.name)}<span class="u t" class:risk={t.write && t.public} title="{t.name} {reach(t)}"><Icon name={t.public ? "globe" : "lan"} size={14} />{t.name}</span>{/each}
                </span>
                <i class="stem" aria-hidden="true"></i>
                <Barrel w={s.w} h={s.h} pct={p} bad={(p ?? 0) >= 90} {cell} round label={says(d)} />
                <b>{named(d.db.app)}</b>{" "}<small>{says(d)}</small>
              </button>
            {/each}
          </div>
          {#if shown(h).length < h.dbs.length}<button class="lk" onclick={() => (all = [...all, h.machine])}>{h.dbs.length - shown(h).length} smaller ›</button>{/if}
        {/if}
        {#if h.second.length}
          <div class="two"><small>{plural(h.second.length, "second copy", "second copies")}</small>{#each h.second as u (u)}<button type="button" class="u" title={named(u)} aria-label={named(u)} onclick={() => onopen(u)}>{@render lead(u)}</button>{/each}</div>
        {/if}
      </section>
    {/each}
  </div>
  {#if cell >= 7}<small class="sc"><i style:width="{cell}px" style:height="{cell}px"></i>{sizeOf(unit)}</small>{/if}
</div>

<style>
  .hold {
    margin-top: var(--s4);
  }
  small {
    font-size: var(--t-cap);
    font-weight: 400;
    line-height: 1.35;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .hs {
    display: flex;
    flex-wrap: wrap;
    align-items: stretch;
    gap: 16px;
  }
  /* The machine: a case with its databases in it. */
  .box {
    display: flex;
    flex-direction: column;
    gap: 20px;
    min-width: 0;
    max-width: 100%;
    padding: var(--s4) var(--s4) var(--s5);
    border-radius: var(--r-lg);
    background: color-mix(in oklch, var(--bg-page) 55%, var(--surface));
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .hd {
    display: flex;
    align-items: center;
    align-self: start;
    gap: 8px;
    font-size: var(--t-sm);
    color: inherit;
    text-decoration: none;
  }
  a.hd:hover b {
    text-decoration: underline;
  }
  .hd b {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .hd > :global(svg) {
    color: var(--mute);
  }
  .ks {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, var(--col)), 1fr));
    gap: 28px 12px;
    align-items: end;
  }
  .k {
    display: grid;
    justify-items: center;
    align-content: end;
    min-width: 0;
    padding: 0;
    background: none;
    color: inherit;
    text-align: center;
  }
  .k > b {
    max-width: 100%;
    margin-top: 8px;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .k > :global(.brl) {
    transition: translate var(--d2) var(--ease);
  }
  .k:hover > :global(.brl) {
    translate: 0 -3px;
  }
  .us {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 6px;
  }
  .u {
    display: grid;
    place-items: center;
    min-width: 28px;
    height: 28px;
    padding: 0;
    background: none;
  }
  .t,
  .n {
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    font-size: var(--t-mark);
    color: var(--t2);
  }
  .t {
    display: flex;
    gap: 4px;
    height: 24px;
    padding: 0 8px;
    border-radius: var(--r-pill, 99px);
    font-size: var(--t-cap);
  }
  .t.risk {
    color: var(--bad);
    box-shadow: inset 0 0 0 1px currentColor;
  }
  .stem {
    width: 2px;
    height: 14px;
    margin: 2px 0 -4px;
    background: var(--g1);
    z-index: 1;
  }
  .two {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
  }
  .two small {
    margin-right: 4px;
  }
  .lk {
    align-self: start;
    font-size: var(--t-cap);
  }
  .sc {
    display: flex;
    align-items: center;
    justify-content: end;
    gap: 6px;
    margin-top: var(--s3);
  }
  .sc i {
    border: 1px solid var(--mute);
  }
</style>
