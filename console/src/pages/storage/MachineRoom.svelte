<script lang="ts">
  // The machines as machines (E-552): each a box with its apps sitting in
  // it and three rows of lights for how full it is, side by side at the
  // site they stand in. "What if one fails" plays on the picture: the box
  // goes dark and its apps show where they end up.
  import type { Snippet } from "svelte";
  import type { components } from "../../lib/api/schema";
  import { plannedTag } from "../../lib/health";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { machineName } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import { down, fates, ifFails, pct, siteOf, stands } from "./machines";

  type S = components["schemas"];
  type Node = S["Node"];
  let { nodes, apps, cap, onopen, add }: { nodes: Node[]; apps: S["App"][]; cap?: S["Capacity"]; onopen: (name: string) => void; /** The free place for one more. */ add?: Snippet } = $props();

  const app = (name: string) => apps.find((a) => a.name === name);
  const title = (name: string) => app(name)?.title || name;
  const logo = (name: string) => mark(app(name) ? logoKeys(app(name)!) : [name]);

  const sites = $derived(
    [...new Set(nodes.map((n) => n.site ?? ""))]
      .sort((a, b) => (a === "" ? 1 : b === "" ? -1 : a.localeCompare(b)))
      .map((site) => ({ site, kept: site ? apps.filter((a) => siteOf(a) === site).map((a) => a.name) : [], nodes: nodes.filter((n) => (n.site ?? "") === site) })),
  );
  const named = $derived(sites.some((s) => s.site));

  // The machine somebody lets fail, to see what would happen.
  let failing = $state("");
  const lost = $derived(nodes.find((n) => n.name === failing));
  const gone = $derived(lost ? fates(lost, nodes, apps, cap) : []);

  const lights = (n: Node) => [
    { label: "Processor", p: pct(n.cpuUsed, n.cpu), text: n.cpuUsed === undefined ? "not measured" : `${+n.cpuUsed.toFixed(1)} of ${n.cpu} cores` },
    { label: "Memory", p: pct(n.memoryUsed, n.memory), text: n.memoryUsed === undefined ? "not measured" : `${big(n.memoryUsed)} of ${big(n.memory)}` },
    { label: "Disk", p: pct(n.diskUsed, n.disk), text: n.diskUsed === undefined ? "not measured" : `${big(n.diskUsed)} of ${big(n.disk)}` },
  ];
  const full = (n: Node) => (pct(n.diskUsed, n.disk) ?? 0) >= 85;
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && (failing = "")} />

<div class="room" class:solo={nodes.length === 1}>
  {#each sites as z (z.site)}
    <div class="site" class:named style:--n={z.nodes.length + (add && z === sites.at(-1) ? 1 : 0)}>
      {#if named}
        <div class="sl"><Icon name={z.site ? "map" : "server"} size={14} /><b>{z.site || "No place named"}</b>{#if z.kept.length}<span>keeps</span>{#each z.kept.slice(0, 4) as a (a)}<a href="/apps/{encodeURIComponent(a)}" title="{title(a)} runs only here"><AppIcon title={title(a)} mark={logo(a)} size={18} /></a>{/each}<span>here</span>{/if}</div>
      {/if}
      <div class="boxes">
        {#each z.nodes as n, i (n.name)}
          <div class="mb hue" class:away={down(n)} class:dark={failing === n.name} class:leaving={n.leaving} style:--i={i}>
            <div class="mb-h">
              <button type="button" class="open" onclick={() => onopen(n.name)} aria-label="{machineName(n.name)}: open"><b>{machineName(n.name)}</b><small>{n.role === "server" ? "runs the cell itself" : n.calls.length ? "runs apps and calls" : "runs apps"}</small></button>
              {#if failing === n.name}<span class="cflag bad"><i></i>failed</span>
              {:else if n.gone}<span class="cflag bad"><i></i>gone</span>
              {:else if down(n)}<span class="cflag bad"><i></i>does not answer</span>
              {:else if n.leaving}<span class="cflag warn"><i></i>leaving</span>
              {:else if full(n)}<span class="cflag bad"><i></i>disk nearly full</span>
              {:else if n.planned}<span class="cflag warn"><i></i>{plannedTag(n.planned)}</span>
              {:else}<span class="led" title="Runs"><i></i></span>{/if}
              {#if n.trusted}<span class="tr" title="Trusted with sensitive data"><Icon name="lock" size={13} /><span class="vh">trusted with sensitive data</span></span>{/if}
            </div>
            <div class="seat">
              {#each n.apps.slice(0, nodes.length === 1 ? 24 : 8) as a, k (a)}<a href="/apps/{encodeURIComponent(a)}" aria-label={title(a)} style:--k={k}><AppIcon title={title(a)} mark={logo(a)} size={nodes.length === 1 ? 44 : 36} /></a>{/each}
              {#if n.apps.length > (nodes.length === 1 ? 24 : 8)}<button type="button" class="more" onclick={() => onopen(n.name)}>+{n.apps.length - (nodes.length === 1 ? 24 : 8)}</button>{/if}
              {#if !n.apps.length}<span class="empty">{down(n) || n.gone ? "Its apps run on the others" : n.role === "server" ? "Only the cell itself" : "Free for new apps"}</span>{/if}
            </div>
            {#if n.leaving}
              <div class="out"><svg viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true"><path d="M0 2H100" vector-effect="non-scaling-stroke" /></svg><span>{n.leaving.data ? `${big(n.leaving.data)} still to move to the others` : "Almost empty"}</span></div>
            {:else}
              <div class="lights">
                {#each lights(n) as l (l.label)}
                  <span class="lt" class:bad={(l.p ?? 0) >= 85} title="{l.label}: {l.text}"><small>{l.label}</small><span class="row" role="img" aria-label="{l.label}: {l.text}"><i style:width="{l.p ?? 0}%"></i></span><em>{l.p === undefined ? "–" : `${l.p} %`}</em></span>
                {/each}
              </div>
            {/if}
          </div>
        {/each}
        {#if add && z === sites.at(-1)}{@render add()}{/if}
      </div>
    </div>
  {/each}
</div>

{#if nodes.some((n) => n.ready)}
  <div class="what" aria-live="polite">
    <div class="wh">
      <span class="wt"><b>What if one fails?</b>{#if !lost}<span>{stands(nodes, apps, cap) || "Press one to see what becomes of its apps."}</span>{/if}</span>
      <span class="wb" role="group" aria-label="Let a machine fail, to see what happens">
        {#each nodes.filter((n) => n.ready && !n.gone) as n (n.name)}<button type="button" class="b" class:on={failing === n.name} aria-pressed={failing === n.name} onclick={() => (failing = failing === n.name ? "" : n.name)}>{machineName(n.name)}</button>{/each}
      </span>
    </div>
    {#if lost}
      {#key lost.name}
        <div class="fates">
          {#each gone as g, i (g.key)}
            <div class="fate {g.key}" style:--i={i}>
              <span class="fi">{#each g.apps.slice(0, 7) as a, k (a)}<span style:--k={k}><AppIcon title={title(a)} mark={logo(a)} size={28} /></span>{/each}{#if g.apps.length > 7}<em>+{g.apps.length - 7}</em>{/if}</span>
              <b>{g.label}</b>
            </div>
          {/each}
          {#if !gone.length}<p class="none">{ifFails(lost, nodes, apps, cap)}</p>{/if}
        </div>
        <p class="end">{lost.role === "server" && nodes.length > 1 ? "It runs the cell itself: nothing new starts while it is away. " : ""}{nodes.length > 1 ? "Even if all of them were lost, every app comes back from the backups. " : ""}<a class="lk" href="/backups">Backups ›</a></p>
      {/key}
    {/if}
  </div>
{/if}

<style>
  .room {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
  }
  .site {
    flex: var(--n) 1 calc(var(--n) * 240px);
    min-width: 0;
    display: grid;
    gap: var(--s3);
    align-content: start;
  }
  .site.named {
    padding: var(--s3) var(--s4) var(--s4);
    border-radius: calc(var(--r-lg) - 4px);
    background: var(--bg-page);
  }
  .sl {
    display: flex;
    align-items: center;
    gap: 6px;
    min-height: 20px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .sl b {
    font-weight: 600;
    color: var(--ink);
  }
  .sl a {
    display: inline-flex;
  }
  .boxes {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 216px), 1fr));
    gap: var(--s3);
  }
  /* A machine: a case with a lit front, a shelf of apps, and its lights. */
  .mb {
    position: relative;
    display: grid;
    grid-template-rows: auto 1fr auto;
    gap: var(--s4);
    min-width: 0;
    min-height: 208px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    transition: box-shadow var(--d2) var(--ease), background var(--d2) var(--ease), transform var(--d2) var(--ease), --vk 0.6s var(--ease);
  }
  .mb:hover {
    transform: translateY(-2px);
  }
  .mb-h {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    min-width: 0;
  }
  .open {
    flex: 1;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .open::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: var(--r-lg);
  }
  .open:focus-visible {
    outline: 0;
  }
  .open:focus-visible::after {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .open b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.2;
    overflow-wrap: anywhere;
  }
  .open small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .led {
    display: inline-flex;
    padding: 5px 2px;
  }
  .led i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok);
  }
  .tr {
    display: inline-flex;
    padding-top: 3px;
    color: var(--mute);
  }
  .seat {
    display: flex;
    flex-wrap: wrap;
    align-content: end;
    align-items: flex-end;
    gap: 8px;
    padding-bottom: 10px;
    border-bottom: 1.5px solid color-mix(in oklch, var(--ink) 22%, transparent);
  }
  .seat a,
  .more {
    position: relative;
    z-index: 1;
    display: inline-flex;
    border-radius: 9px;
    transition: transform var(--d2) var(--ease), opacity var(--d2) var(--ease);
  }
  .seat a:hover {
    transform: translateY(-3px);
  }
  .more {
    height: 36px;
    padding: 0 8px;
    border: 0;
    align-items: center;
    background: none;
    color: var(--mute);
    font: 600 var(--t-cap) var(--font);
  }
  .empty {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 36px;
  }
  .lights {
    display: grid;
    gap: 7px;
  }
  .lt {
    display: grid;
    grid-template-columns: 62px minmax(0, 1fr) 36px;
    align-items: center;
    gap: 8px;
    font-size: var(--t-micro);
  }
  .lt small {
    font-size: inherit;
    color: var(--mute);
  }
  .lt em {
    font-style: normal;
    text-align: right;
    font-variant-numeric: tabular-nums;
    color: var(--t2);
  }
  .row {
    --tick: repeating-linear-gradient(90deg, #000 0 4px, transparent 4px 7px);
    display: block;
    height: 10px;
    background: var(--tint2);
    -webkit-mask: var(--tick);
    mask: var(--tick);
  }
  .row i {
    display: block;
    height: 100%;
    background: var(--vizg);
    transform-origin: 0 50%;
  }
  .lt.bad i {
    background: var(--bad);
  }
  .lt.bad em {
    color: var(--bad);
    font-weight: 600;
  }
  .away {
    background: transparent;
    box-shadow: none;
    outline: 1.5px dashed var(--bad);
    outline-offset: -1.5px;
  }
  .leaving {
    box-shadow: none;
    outline: 1.5px dashed var(--hl3);
    outline-offset: -1.5px;
  }
  .out {
    display: grid;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .out svg {
    width: 100%;
    height: 4px;
  }
  .out path {
    stroke: var(--ink);
    stroke-width: 2;
    stroke-dasharray: 4 4;
    fill: none;
  }
  .dark {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .dark .seat a {
    opacity: 0.18;
    filter: grayscale(1);
    transform: scale(0.86);
    transition-delay: calc(var(--k) * 40ms);
  }
  .dark .lights,
  .dark .open small {
    opacity: 0.3;
  }

  .what {
    margin-top: var(--s5);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .wh {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--s3) var(--s5);
  }
  .wt {
    flex: 1 1 320px;
    min-width: 0;
  }
  .wt b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .wt span {
    display: block;
    margin-top: 4px;
    font-size: var(--t-sm);
    color: var(--mute);
    text-wrap: pretty;
  }
  .wb {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .wb .b {
    background: var(--bg-page);
  }
  .wb .b.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .fates {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
    margin-top: var(--s4);
  }
  .fate {
    flex: 1 1 200px;
    display: grid;
    gap: 12px;
    align-content: space-between;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .fate b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  .fate.none {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .fate.stay {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .fate.stay b {
    color: var(--mute);
    font-weight: 500;
  }
  .fi {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .fi span {
    display: inline-flex;
  }
  .fi em {
    font: 600 var(--t-cap) var(--font);
    color: var(--mute);
  }
  .end,
  .none {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .none {
    margin: 0;
  }
  @media (prefers-reduced-motion: no-preference) {
    .row i {
      animation: growx 0.8s calc(0.2s + var(--i, 0) * 80ms) var(--ease) both;
    }
    .seat a {
      animation: pop 0.4s calc(0.1s + var(--i, 0) * 80ms + var(--k) * 45ms) var(--ease) backwards;
    }
    .out path {
      animation: flow 1s linear infinite;
    }
    .fate {
      animation: popin 0.35s calc(var(--i) * 70ms) var(--ease) backwards;
    }
    .fi span {
      animation: pop 0.4s calc(0.12s + var(--i) * 70ms + var(--k) * 50ms) var(--ease) backwards;
    }
  }
  @media (max-width: 720px) {
    .site {
      flex-basis: 100%;
    }
    .site.named {
      padding: var(--s3);
    }
    .mb {
      min-height: 0;
    }
  }
</style>
