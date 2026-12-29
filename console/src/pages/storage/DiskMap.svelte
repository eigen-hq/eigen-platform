<script lang="ts">
  // The disks as they are (E-552, E-564, E-1760): each machine's disk stands
  // beside the others, all to one scale, filled as high as it is full. The
  // block on its ground is what the apps take there, and under it that block
  // up close: each app as large as what it takes, on every machine that holds
  // a copy, again all to one scale. Everything opens.
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { lasts, sizeOf as big } from "../../lib/room";
  import { machineName } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Num from "../../ds/Num.svelte";
  import Tank from "../../ds/viz/Tank.svelte";
  import type { Fill } from "./disks";
  import { block, closeUp, drawnDisks, layApps, onDisks } from "./disklay";

  type S = components["schemas"];
  let { fill, nodes, apps, use, taking, onopen }: { fill: Fill; nodes: S["Node"][]; apps: S["App"][]; use?: S["Storage"]; /** What each app takes, every copy counted. */ taking: S["Storage"]["apps"]; onopen: (key: string, of?: string[]) => void } = $props();

  const of = (name: string) => apps.find((a) => a.name === name);
  const nameOf = (key: string) => key.slice(key.indexOf(":") + 1);
  const isShort = (n: S["Node"]) => !!n.diskShort || (n.diskUsed ?? 0) >= n.disk * 0.85;
  let w = $state(0);
  const GAP = 20;
  const HIGH = $derived(w && w < 520 ? 110 : 170);
  const there = $derived(nodes.filter((n) => n.disk > 0));
  const drawn = $derived(w ? drawnDisks(there.map((n) => n.disk), w, HIGH, GAP) : []);
  const lies = $derived(onDisks(there, apps, use, taking));
  const sums = $derived(there.map((n) => (lies.get(n.name) ?? []).reduce((s, l) => s + l.value, 0)));
  const highs = $derived(closeUp(sums, drawn.map((d) => d.w), w < 520 ? 140 : 190));
  const parts = $derived.by(() => {
    if (!use?.measured) return [];
    const mine = taking.reduce((s, u) => s + u.files + u.database, 0), left = use.leftovers.reduce((s, l) => s + l.size, 0);
    return [
      { key: "a", name: "Apps", bytes: mine },
      { key: "l", name: "Removed apps", bytes: left },
      { key: "o", name: "System and programs", bytes: Math.max(0, fill.used - mine - left) },
    ].filter((p) => p.bytes > 0);
  });
  const free = $derived(Math.max(0, fill.size - fill.used));
</script>

<p class="sum"><b class="free"><Num text={big(free)} /></b><span>free{Number.isFinite(fill.days) ? (fill.days >= 730 ? ", enough for years" : `, enough for ${lasts(fill.days)}`) : ""}</span></p>
{#if parts.length}<p class="lg">{#each parts as p (p.key)}<small><i class={p.key}></i>{p.name}{" "}<b>{big(p.bytes)}</b></small>{/each}</p>{/if}
<div class="ds" bind:clientWidth={w} style:gap="{GAP + 8}px {GAP}px">
  {#each drawn as box, i (there[i]!.name)}
    {@const n = there[i]!}
    {@const used = n.diskUsed}
    {@const full = used === undefined ? 0 : Math.min(1, used / n.disk)}
    {@const part = block(sums[i]!, n.disk, box.w, box.h, full * box.h)}
    <div class="d" style:width="{box.w}px">
      <a class="nm" href={itemPath("/machines", n.name)}><Icon name="server" size={16} /><b>{machineName(n.name)}</b>{" "}<small class:bad={isShort(n)}>{used === undefined ? (n.ready ? "not measured" : "does not answer") : `${big(Math.max(0, n.disk - used))} of ${big(n.disk)} free`}</small></a>
      {#if used === undefined}
        <div class="case none" style:height="{box.h}px"></div>
      {:else}
        <button type="button" class="case" style:height="{box.h}px" onclick={() => onopen("rest")}>
          <Tank pct={full * 100} bad={isShort(n)} height={box.h} label="{machineName(n.name)}, {big(used)} of {big(n.disk)} used" />
          {#if sums[i] && use?.measured}<i style:width="{part.w}px" style:height="{part.h}px"></i>{/if}
        </button>
        {#if sums[i]}
          {#if use?.measured}<svg class="cone" viewBox="0 0 {box.w} 20" preserveAspectRatio="none" aria-hidden="true"><path d="M{(box.w - part.w) / 2} 0H{(box.w + part.w) / 2}L{box.w} 20H0Z" /></svg>{:else}<small class="aside">Set aside for apps</small>{/if}
          <div class="up" class:dash={!use?.measured} style:height="{highs[i]}px">
            {#each layApps(lies.get(n.name) ?? [], box.w - 8, highs[i]! - 8) as t (t.key)}
              {@const a = of(nameOf(t.key))}
              {@const gone = t.key.startsWith("left:")}
              {@const title = t.of ? `${t.of.length} small ones` : a?.title || nameOf(t.key)}
              {@const wide = t.h < 74 && t.w > 130}
              {@const words = wide || (t.w > 72 && t.h > 76)}
              <button type="button" class="t" class:wide class:gone style:left="{t.x + 4}px" style:top="{t.y + 4}px" style:width="{t.w}px" style:height="{t.h}px" title="{title}, {big(t.value)}" onclick={() => onopen(t.key, t.of)}>
                {#if !t.of}<AppIcon {title} mark={mark(a ? logoKeys(a) : [nameOf(t.key)])} state={gone ? "sleep" : undefined} size={Math.max(14, Math.min(36, Math.round(Math.min(t.w, t.h) * 0.6)))} />{/if}
                {#if words}<span class="tx" aria-hidden="true"><b>{title}</b><small>{big(t.value)}</small></span>{:else if t.of}<b aria-hidden="true">+{t.of.length}</b>{/if}<span class="vh">{title}, {big(t.value)}</span>
              </button>
            {/each}
          </div>
        {/if}
      {/if}
    </div>
  {/each}
</div>

<style>
  .sum {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
    margin: 0 0 var(--s2);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .free {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.1;
    color: var(--ink);
  }
  .lg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 20px;
    margin: 0 0 var(--s5);
  }
  .lg small {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lg b {
    font-weight: 600;
    color: var(--ink);
  }
  .lg i {
    width: 12px;
    height: 12px;
    border-radius: 3px;
    background: color-mix(in oklch, var(--g1) 24%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--g1) 60%, transparent);
  }
  .lg .a {
    background: var(--g1);
  }
  .lg .l {
    background: color-mix(in oklch, var(--ink) 24%, transparent);
    box-shadow: none;
  }
  .ds {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
  }
  .d {
    min-width: 0;
  }
  .case {
    position: relative;
    display: block;
    width: 100%;
    padding: 0;
    overflow: hidden;
    border-radius: 8px;
    background: var(--bg-page);
  }
  .case::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: inherit;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 34%, transparent);
    pointer-events: none;
  }
  .none::after {
    border: 1.5px dashed color-mix(in oklch, var(--ink) 34%, transparent);
    box-shadow: none;
  }
  .case > :global(.tk) {
    border-radius: 0;
    background: none;
  }
  /* The apps' part of it. */
  .case i {
    position: absolute;
    inset: auto 0 0;
    margin: 0 auto;
    border-radius: 3px 3px 0 0;
    background: color-mix(in oklch, var(--g1) 80%, transparent);
  }
  .aside {
    display: block;
    margin: 10px 0 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .cone {
    display: block;
    width: 100%;
    height: 20px;
  }
  .cone path {
    fill: color-mix(in oklch, var(--g1) 14%, transparent);
  }
  .up {
    position: relative;
    border-radius: 8px;
    background: color-mix(in oklch, var(--g1) 14%, transparent);
  }
  .dash {
    outline: 1.5px dashed color-mix(in oklch, var(--ink) 34%, transparent);
    background: none;
  }
  .t {
    position: absolute;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 4px;
    padding: 0;
    overflow: hidden;
    border-radius: 5px;
    background: var(--bg-page);
    background-clip: padding-box;
    border: 1px solid transparent !important;
    text-align: center;
    transition: box-shadow var(--d1) var(--ease);
  }
  .t:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .tx {
    display: grid;
    min-width: 0;
    max-width: 100%;
    padding: 0 4px;
  }
  .t b {
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .t small {
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .wide {
    grid-auto-flow: column;
    justify-items: start;
    align-items: center;
    gap: 10px;
    text-align: left;
  }
  .gone {
    background: color-mix(in oklch, var(--ink) 8%, var(--bg-page));
  }
  /* Larger text than the tile holds: the logo alone, the name stays for who listens. */
  .t {
    container: tile / size;
  }
  @container tile (max-height: calc(44px + 2.1rem)) or (max-width: 4.4rem) {
    .t:not(.wide) > .tx {
      display: none;
    }
  }
  @container tile (max-height: 2.3rem) or (max-width: calc(56px + 4.4rem)) {
    .wide > .tx {
      display: none;
    }
  }
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .nm {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 2px 6px;
    margin-bottom: 8px;
    font-size: var(--t-sm);
    color: inherit;
    text-decoration: none;
  }
  .nm b {
    font-weight: 600;
  }
  .nm small {
    grid-column: 1 / -1;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nm small.bad {
    color: var(--bad);
    font-weight: 500;
  }
  .nm:hover b {
    text-decoration: underline;
  }
</style>
