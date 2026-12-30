<script lang="ts">
  // The servers as servers (E-552, E-1760, E-1821): one looks into each, sees
  // its cores, its memory and its disk, lit as far as they are used and to one
  // scale for all, and under it the same in words and the apps that run
  // there. "What if one fails" plays on the picture: it goes dark and its
  // apps show where they end up.
  import type { Snippet } from "svelte";
  import type { components } from "../../lib/api/schema";
  import { plannedTag } from "../../lib/health";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { decimal, machineName, plural } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Folded from "../../ds/page/Folded.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import Lines, { type Line } from "../../ds/viz/Lines.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { seen } from "../../ds/viz/view";
  import { CASE, insides, type Made } from "./boardplan";
  import { down, fates, ifFails, pct, siteOf, stands } from "./machines";

  type S = components["schemas"];
  type Node = S["Node"];
  let { nodes, apps, cap, filling = [], onopen, add }: { nodes: Node[]; apps: S["App"][]; cap?: S["Capacity"]; /** The machines whose disk runs short (E-1333). */ filling?: string[]; onopen: (name: string) => void; /** The free place for one more. */ add?: Snippet } = $props();

  const app = (name: string) => apps.find((a) => a.name === name);
  const title = (name: string) => app(name)?.title || name;
  const logo = (name: string) => mark(app(name) ? logoKeys(app(name)!) : [name]);

  // Those of one place stand beside each other.
  const order = $derived(nodes.toSorted((a, b) => (a.site ? 0 : 1) - (b.site ? 0 : 1) || (a.site ?? "").localeCompare(b.site ?? "")));
  const GAP = 32;
  const MOST = $derived(nodes.length === 1 ? 24 : 7);
  let wide = $state(0), hot = $state<Record<string, string>>({});
  const cols = $derived(Math.max(1, Math.min(order.length + (add ? 1 : 0), 4, Math.floor((wide + GAP) / (270 + GAP)))));
  const inside = $derived.by(() => {
    if (!wide) return [];
    const room = (wide - GAP * (cols - 1)) / cols - 34, one = insides([made(order[0]!)], 100)[0]!;
    return insides(order.map(made), Math.min(300, room / (seen(one.a, one.b, 0).w / 100)));
  });
  const high = $derived(inside.length ? Math.ceil(seen(inside[0]!.a, inside[0]!.b, CASE + 14).h) + 36 : 0);

  // The machine somebody lets fail, to see what would happen.
  let failing = $state("");
  const lost = $derived(nodes.find((n) => n.name === failing));
  const gone = $derived(lost ? fates(lost, nodes, apps, cap) : []);

  const made = (n: Node): Made => ({ cores: n.cpu, coresUsed: n.cpuUsed, memory: n.memory, memoryUsed: n.memoryUsed, disk: n.disk, diskUsed: n.diskUsed });
  /** "202 of 480 GB": the unit once where it is the same. */
  const part = (used: number, size: number) => (big(used).split(" ")[1] === big(size).split(" ")[1] ? big(used).split(" ")[0]! : big(used));
  const parts = (n: Node): Line[] => {
    const p = [pct(n.cpuUsed, n.cpu), pct(n.memoryUsed, n.memory), pct(n.diskUsed, n.disk)];
    const line = (i: number) => ({ share: failing === n.name ? 0 : (p[i] ?? 0) / 100, warn: (p[i] ?? 0) >= 85 });
    return [
      { key: "cpu", title: "Processor", ...line(0), value: n.cpuUsed === undefined ? plural(n.cpu, "core") : `${decimal(n.cpuUsed)} of ${plural(n.cpu, "core")}` },
      { key: "memory", title: "Memory", ...line(1), value: n.memoryUsed === undefined ? big(n.memory) : `${part(n.memoryUsed, n.memory)} of ${big(n.memory)}` },
      { key: "disk", title: "Disk", ...line(2), value: n.diskUsed === undefined ? big(n.disk) : `${part(n.diskUsed, n.disk)} of ${big(n.disk)}` },
    ];
  };
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && (failing = "")} />

<div class="room" bind:clientWidth={wide} style:--n={cols} style:--gap="{GAP}px">
  {#each order as n, i (n.name)}
    {@const p = inside[i]}
    {@const off = failing === n.name}
    {@const kept = apps.filter((a) => n.site && siteOf(a) === n.site).map((a) => a.name)}
    <section class="m" class:off class:leaving={n.leaving} aria-label={machineName(n.name)}>
      {#if p}<Diorama label="{machineName(n.name)}: {down(n) ? 'does not answer' : parts(n).map((l) => `${l.title} ${l.value}`).join(', ')}" {high} data={{ inside: p, dead: down(n), off }} load={() => import("./board")} tops={[]} bind:hot={() => hot[n.name] ?? "", (k) => (hot[n.name] = k)} />{/if}
      <div class="say">
        <button type="button" class="nm" onclick={() => onopen(n.name)}>
          <span><b>{machineName(n.name)}</b>{#if n.site}<small>{n.site}</small>{/if}{#if n.trusted}<span class="tr" title="Trusted with sensitive data"><Icon name="lock" size={13} /><span class="vh">trusted with sensitive data</span></span>{/if}</span>
          {#if off}<span class="cflag bad"><i></i>failed</span>
          {:else if n.gone}<span class="cflag bad"><i></i>gone</span>
          {:else if down(n)}<span class="cflag bad"><i></i>does not answer</span>
          {:else if n.leaving}<span class="cflag warn"><i></i>leaving</span>
          {:else if filling.includes(n.name)}<span class="cflag warn"><i></i>disk filling up</span>
          {:else if n.planned}<span class="cflag warn"><i></i>{plannedTag(n.planned)}</span>
          {:else}<small>{n.role === "server" ? "the cell itself" : n.calls.length ? "and calls" : ""}</small>{/if}
        </button>
        {#if n.leaving}
          <div class="out"><span><Thread /></span><span>{n.leaving.data ? `${big(n.leaving.data)} still to move to the others` : "Almost empty"}</span></div>
        {:else}
          <Lines items={parts(n)} bind:hot={() => hot[n.name] ?? "", (k) => (hot[n.name] = k)} onpick={() => onopen(n.name)} />
        {/if}
        <div class="seat">
          {#each n.apps.slice(0, MOST) as a, k (a)}<a href="/apps/{encodeURIComponent(a)}" aria-label={title(a)} title={kept.includes(a) ? `${title(a)} runs only here` : title(a)} style:--k={k}><AppIcon title={title(a)} mark={logo(a)} size={32} /></a>{/each}
          {#if n.apps.length > MOST}<button type="button" class="more" onclick={() => onopen(n.name)}>+{n.apps.length - MOST}</button>{/if}
          {#if !n.apps.length}<span class="empty">{n.gone ? "Its apps run on the others" : down(n) ? "Nothing runs here while it is away" : n.role === "server" ? "Only the cell itself" : "Free for new apps"}</span>{/if}
        </div>
      </div>
    </section>
  {/each}
  {#if add}<div class="m" style:grid-column={order.length % cols ? undefined : "1 / -1"}>{@render add()}</div>{/if}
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
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: var(--s6) var(--gap);
  }
  .m {
    display: grid;
    align-content: end;
    min-width: 0;
  }
  .nm {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    width: 100%;
    padding: 0 0 10px;
    border-radius: 0;
    border-bottom: 1px solid var(--hl);
    background: none;
    color: inherit;
    text-align: left;
  }
  .nm > span:first-child {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .nm b {
    font-size: var(--t-body);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .nm:hover b {
    text-decoration: underline;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tr {
    align-self: center;
    display: inline-flex;
    color: var(--mute);
  }
  .seat {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    margin-top: 8px;
  }
  .seat a,
  .more {
    display: inline-flex;
    border-radius: 9px;
    transition: transform var(--d2) var(--ease), opacity var(--d2) var(--ease);
  }
  .seat a:hover {
    transform: translateY(-3px);
  }
  .more {
    height: 32px;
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
  .off .seat a {
    opacity: 0.18;
    filter: grayscale(1);
    transform: scale(0.86);
    transition-delay: calc(var(--k) * 40ms);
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
      animation: pop 0.4s calc(0.3s + var(--k) * 45ms) var(--ease) backwards;
    }
    .fate {
      animation: popin 0.35s calc(var(--i) * 70ms) var(--ease) backwards;
    }
    .fi span {
      animation: pop 0.4s calc(0.12s + var(--i) * 70ms + var(--k) * 50ms) var(--ease) backwards;
    }
  }
  @media (max-width: 720px) {
    :global(.taplist) {
      margin-top: var(--s3);
    }
  }
</style>
