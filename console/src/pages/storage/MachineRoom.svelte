<script lang="ts">
  // The machines as machines (E-552, E-587): each a case with its apps
  // sitting in it and what it is made of: its cores, its memory and its disk,
  // each to one scale for all machines and as full as it is (E-1760), at the
  // site they stand in. "What if one fails" plays on the picture: they
  // run out and its apps show where they end up.
  import type { Snippet } from "svelte";
  import type { components } from "../../lib/api/schema";
  import { plannedTag } from "../../lib/health";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { fitting, toScale } from "../../lib/scale";
  import { decimal, machineName, plural } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Folded from "../../ds/page/Folded.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Barrel from "../../ds/viz/Barrel.svelte";
  import Cores from "../../ds/viz/Cores.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { down, fates, ifFails, pct, siteOf, stands } from "./machines";

  type S = components["schemas"];
  type Node = S["Node"];
  let { nodes, apps, cap, filling = [], onopen, add }: { nodes: Node[]; apps: S["App"][]; cap?: S["Capacity"]; /** The machines whose disk runs short (E-1333). */ filling?: string[]; onopen: (name: string) => void; /** The free place for one more. */ add?: Snippet } = $props();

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

  // One scale for each of the three, so that a machine twice as large is drawn twice as large.
  const W = 84, H = 64;
  const core = $derived(fitting(Math.max(1, ...nodes.map((n) => Math.ceil(n.cpu || 1))), W, H));
  const sizes = $derived({ memory: toScale(nodes.map((n) => n.memory), W, H, 14), disk: toScale(nodes.map((n) => n.disk), W, H, 14) });
  /** "202 of 480 GB": the unit once where it is the same. */
  const part = (used: number, size: number) => (big(used).split(" ")[1] === big(size).split(" ")[1] ? big(used).split(" ")[0]! : big(used));
  const parts = (n: Node) => {
    const i = nodes.indexOf(n);
    return [
      { key: "memory", label: "Memory", ...sizes.memory[i]!, p: pct(n.memoryUsed, n.memory), text: n.memoryUsed === undefined ? big(n.memory) : `${part(n.memoryUsed, n.memory)} of ${big(n.memory)}` },
      { key: "disk", label: "Disk", ...sizes.disk[i]!, p: pct(n.diskUsed, n.disk), text: n.diskUsed === undefined ? big(n.disk) : `${part(n.diskUsed, n.disk)} of ${big(n.disk)}` },
    ];
  };
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && (failing = "")} />

<div class="room" class:plain={!named}>
  {#each sites as z (z.site)}
    <div class="site" class:named style:--n={z.nodes.length + (add && z === sites.at(-1) ? 1 : 0)}>
      {#if named}
        <div class="sl"><Icon name={z.site ? "map" : "server"} size={14} /><b>{z.site || "No place named"}</b>{#if z.kept.length}<span>keeps</span>{#each z.kept.slice(0, 4) as a (a)}<a href="/apps/{encodeURIComponent(a)}" title="{title(a)} runs only here"><AppIcon title={title(a)} mark={logo(a)} size={18} /></a>{/each}<span>here</span>{/if}</div>
      {/if}
      <div class="boxes">
        {#each z.nodes as n, i (n.name)}
          <div class="mb" class:away={down(n)} class:dark={failing === n.name} class:leaving={n.leaving} style:--i={i}>
            <div class="mb-h">
              <button type="button" class="open" onclick={() => onopen(n.name)}><b>{machineName(n.name)}</b>{" "}{#if n.role === "server"}<small>the cell itself</small>{:else if n.calls.length}<small>and calls</small>{/if}</button>
              {#if failing === n.name}<span class="cflag bad"><i></i>failed</span>
              {:else if n.gone}<span class="cflag bad"><i></i>gone</span>
              {:else if down(n)}<span class="cflag bad"><i></i>does not answer</span>
              {:else if n.leaving}<span class="cflag warn"><i></i>leaving</span>
              {:else if filling.includes(n.name)}<span class="cflag warn"><i></i>disk filling up</span>
              {:else if n.planned}<span class="cflag warn"><i></i>{plannedTag(n.planned)}</span>
              {:else}<span class="led" title="Runs"><i></i></span>{/if}
              {#if n.trusted}<span class="tr" title="Trusted with sensitive data"><Icon name="lock" size={13} /><span class="vh">trusted with sensitive data</span></span>{/if}
            </div>
            <div class="seat">
              {#each n.apps.slice(0, nodes.length === 1 ? 24 : 8) as a, k (a)}<a href="/apps/{encodeURIComponent(a)}" aria-label={title(a)} style:--k={k}><AppIcon title={title(a)} mark={logo(a)} size={nodes.length === 1 ? 44 : 36} /></a>{/each}
              {#if n.apps.length > (nodes.length === 1 ? 24 : 8)}<button type="button" class="more" onclick={() => onopen(n.name)}>+{n.apps.length - (nodes.length === 1 ? 24 : 8)}</button>{/if}
              {#if !n.apps.length}<span class="empty">{n.gone ? "Its apps run on the others" : down(n) ? "Nothing runs here while it is away" : n.role === "server" ? "Only the cell itself" : "Free for new apps"}</span>{/if}
            </div>
            {#if n.leaving}
              <div class="out"><span><Thread /></span><span>{n.leaving.data ? `${big(n.leaving.data)} still to move to the others` : "Almost empty"}</span></div>
            {:else}
              <div class="made">
                <span><span><Cores n={n.cpu} busy={failing === n.name ? 0 : n.cpuUsed} {...core} bad={(pct(n.cpuUsed, n.cpu) ?? 0) >= 85} label="Processor" /></span><b aria-hidden="true">Processor</b>{" "}<small>{n.cpuUsed === undefined ? plural(n.cpu, "core") : `${decimal(n.cpuUsed)} of ${plural(n.cpu, "core")}`}</small></span>
                {#each parts(n) as l (l.key)}
                  <span><span><Barrel w={l.w} h={l.h} pct={failing === n.name ? 0 : l.p} cell={0} bad={(l.p ?? 0) >= 85} label={l.label} /></span><b aria-hidden="true">{l.label}</b>{" "}<small>{l.text}</small></span>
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
  <Folded icon="warn" title="What if one fails?" is={stands(nodes, apps, cap)}>
  <div class="what" aria-live="polite">
    <div class="wh">
      <span class="wt"><b>What if one fails?</b>{#if !lost}<span>{stands(nodes, apps, cap)}</span>{/if}</span>
      <span class="wb" role="group" aria-label="Let a machine fail, to see what happens">
        {#each nodes.filter((n) => n.ready && !n.gone) as n (n.name)}<button type="button" class="b" class:on={failing === n.name} aria-pressed={failing === n.name} onclick={() => (failing = failing === n.name ? "" : n.name)}>{#if cap && failing !== n.name}<Icon name={cap.spare?.machine === n.name ? "warn" : "check"} size={13} />{/if}{machineName(n.name)}</button>{/each}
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
        <p class="end">{lost.role === "server" && nodes.length > 1 ? "Nothing new starts while it is away. " : ""}<a class="lk" href="/backups">Backups ›</a></p>
      {/key}
    {/if}
  </div>
  </Folded>
{/if}

<style>
  .room {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
  }
  .site {
    flex: var(--n) 1 calc(var(--n) * 272px);
    min-width: 0;
    display: grid;
    gap: var(--s3);
    align-content: start;
  }
  .site.named {
    grid-template-rows: auto 1fr;
    align-content: stretch;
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
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 244px), 1fr));
    gap: var(--s3);
  }
  /* A machine: a case, its apps, and its orbs. */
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
    transition: box-shadow var(--d2) var(--ease), background var(--d2) var(--ease), transform var(--d2) var(--ease);
  }
  .plain .mb {
    background: var(--bg-page);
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
  .made {
    display: grid;
    grid-template-columns: repeat(3, auto);
    gap: 8px;
    max-width: 440px;
  }
  .made > span {
    display: grid;
    justify-items: center;
    grid-template-rows: 64px auto auto;
    align-content: start;
    text-align: center;
    transition: opacity var(--d2) var(--ease);
  }
  .made > span > span {
    align-self: end;
  }
  .made b {
    margin-top: 8px;
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.35;
  }
  .made small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .away {
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--bad) 60%, transparent);
  }
  .out {
    display: grid;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .out > :first-child {
    display: flex;
    align-items: center;
    height: 24px;
  }
  .dark {
    box-shadow: inset 0 0 0 1px var(--bad);
  }
  .dark .seat a {
    opacity: 0.18;
    filter: grayscale(1);
    transform: scale(0.86);
    transition-delay: calc(var(--k) * 40ms);
  }
  .dark .made,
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
    gap: 6px;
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
    box-shadow: inset 0 0 0 1px var(--bad);
  }
  .fate.stay {
    background: color-mix(in oklch, var(--bg-page) 45%, transparent);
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
    .seat a {
      animation: pop 0.4s calc(0.1s + var(--i, 0) * 80ms + var(--k) * 45ms) var(--ease) backwards;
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
      padding: var(--s3) 0 0;
      background: none;
    }
    .seat {
      display: none;
    }
    :global(.taplist) {
      margin-top: var(--s3);
    }
    .mb {
      min-height: 0;
    }
  }
</style>
