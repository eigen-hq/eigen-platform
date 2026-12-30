<script lang="ts">
  // The servers as servers (E-552, E-1760, E-1821): one looks into each, sees
  // its cores, its memory and its disk, lit as far as they are used and to one
  // scale for all, and under it the same in words and the apps that run
  // there. "What if one fails" plays on the picture: it goes dark and its
  // apps show where they end up.
  import type { components } from "../../lib/api/schema";
  import { plannedTag } from "../../lib/health";
  import { logoKeys, mark } from "../../lib/logos";
  import { sizeOf as big } from "../../lib/room";
  import { decimal, machineName, plural } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Diorama from "../../ds/viz/Diorama.svelte";
  import Lines, { type Line } from "../../ds/viz/Lines.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { seen } from "../../ds/viz/view";
  import { CASE, insides, type Made } from "./boardplan";
  import { phone } from "../../ds/phone.svelte";
  import { down, pct, siteOf } from "./machines";

  type S = components["schemas"];
  type Node = S["Node"];
  let { nodes, apps, filling = [], failing = "", onopen, onease }: { nodes: Node[]; apps: S["App"][]; /** The machines whose disk runs short (E-1333). */ filling?: string[]; /** The one somebody lets fail, to see what would happen. */ failing?: string; onopen: (name: string) => void; /** Makes room in the memory of one. */ onease?: (name: string) => void } = $props();

  const app = (name: string) => apps.find((a) => a.name === name);
  const title = (name: string) => app(name)?.title || name;
  const logo = (name: string) => mark(app(name) ? logoKeys(app(name)!) : [name]);

  // Those of one place stand beside each other.
  const every = $derived(nodes.toSorted((a, b) => (a.site ? 0 : 1) - (b.site ? 0 : 1) || (a.site ?? "").localeCompare(b.site ?? "")));
  // On a phone the one closest to its limit stands there, the others are lines.
  const near = (n: Node) => (down(n) ? 0 : Math.max(filling.includes(n.name) ? 100 : 0, pct(n.memoryUsed, n.memory) ?? 0, pct(n.diskUsed, n.disk) ?? 0));
  const order = $derived(phone.current ? every.toSorted((a, b) => near(b) - near(a)).slice(0, 1) : every);
  const others = $derived(every.filter((n) => !order.includes(n)).toSorted((a, b) => Number(down(b)) - Number(down(a)) || near(b) - near(a)));
  const tight = (n: Node) => (pct(n.memoryUsed, n.memory) ?? 0) >= 85;
  const GAP = 32;
  const MOST = $derived(nodes.length === 1 ? 24 : 7);
  let wide = $state(0), hot = $state<Record<string, string>>({});
  const cols = $derived(Math.max(1, Math.min(order.length, 4, Math.floor((wide + GAP) / (270 + GAP)))));
  const inside = $derived.by(() => {
    if (!wide) return [];
    const room = (wide - GAP * (cols - 1)) / cols - 34, one = insides([made(order[0]!)], 100)[0]!;
    return insides(order.map(made), Math.min(300, room / (seen(one.a, one.b, 0).w / 100)));
  });
  const high = $derived(inside.length ? Math.ceil(seen(inside[0]!.a, inside[0]!.b, CASE + 14).h) + 36 : 0);

  const made = (n: Node): Made => ({ cores: n.cpu, coresUsed: n.cpuUsed, memory: n.memory, memoryUsed: n.memoryUsed, disk: n.disk, diskUsed: n.diskUsed });
  /** "202 of 480 GB": the unit once where it is the same. */
  const part = (used: number, size: number) => (big(used).split(" ")[1] === big(size).split(" ")[1] ? big(used).split(" ")[0]! : big(used));
  const parts = (n: Node): Line[] => {
    const p = [pct(n.cpuUsed, n.cpu), pct(n.memoryUsed, n.memory), pct(n.diskUsed, n.disk)];
    const line = (i: number) => ({ share: failing === n.name ? 0 : (p[i] ?? 0) / 100, unknown: p[i] === undefined, warn: (p[i] ?? 0) >= 85 });
    return [
      { key: "cpu", title: "Processor", ...line(0), value: n.cpuUsed === undefined ? plural(n.cpu, "core") : `${decimal(n.cpuUsed)} of ${plural(n.cpu, "core")}` },
      { key: "memory", title: "Memory", ...line(1), value: n.memoryUsed === undefined ? big(n.memory) : `${part(n.memoryUsed, n.memory)} of ${big(n.memory)}` },
      { key: "disk", title: "Disk", ...line(2), value: n.diskUsed === undefined ? big(n.disk) : `${part(n.diskUsed, n.disk)} of ${big(n.disk)}` },
    ];
  };
  /** What fills up first there: its memory or its disk. */
  const fullest = (n: Node) => parts(n).slice(1).reduce((a, b) => ((b.share ?? 0) > (a.share ?? 0) ? b : a));
</script>

{#snippet name(n: Node)}
  <button type="button" class="nm" onclick={() => onopen(n.name)}>
        <span><b>{machineName(n.name)}</b>{#if n.site}<small>{n.site}</small>{/if}{#if n.trusted}<span class="tr" title="Trusted with sensitive data"><Icon name="lock" size={13} /><span class="vh">trusted with sensitive data</span></span>{/if}</span>
        {#if failing === n.name}<span class="cflag bad"><i></i>failed</span>
        {:else if n.gone}<span class="cflag bad"><i></i>gone</span>
        {:else if down(n)}<span class="cflag bad"><i></i>does not answer</span>
        {:else if n.leaving}<span class="cflag warn"><i></i>leaving</span>
        {:else if filling.includes(n.name)}<span class="cflag warn"><i></i>disk filling up</span>
        {:else if tight(n)}<span class="cflag warn"><i></i>memory filling up</span>
        {:else if n.planned}<span class="cflag warn"><i></i>{plannedTag(n.planned)}</span>
        {:else}<small>{n.role === "server" ? "the cell itself" : n.calls.length ? "and calls" : ""}</small>{/if}
      </button>
{/snippet}

<div class="room" bind:clientWidth={wide} style:--n={cols} style:--gap="{GAP}px">
  {#each order as n, i (n.name)}
    {@const p = inside[i]}
    {@const off = failing === n.name}
    {@const kept = apps.filter((a) => n.site && siteOf(a) === n.site).map((a) => a.name)}
    <section class="m" class:off class:leaving={n.leaving} aria-label={machineName(n.name)}>
      {#if p}<Diorama label="{machineName(n.name)}: {down(n) ? 'does not answer' : parts(n).map((l) => `${l.title} ${l.value}`).join(', ')}" {high} data={{ inside: p, dead: down(n), off }} load={() => import("./board")} tops={[]} bind:hot={() => hot[n.name] ?? "", (k) => (hot[n.name] = k)} />{/if}
      <div class="say">
        {@render name(n)}
        {#if n.leaving}
          <div class="out"><span><Thread /></span><span>{n.leaving.data ? `${big(n.leaving.data)} still to move to the others` : "Almost empty"}</span></div>
        {:else}
          <Lines items={parts(n)} bind:hot={() => hot[n.name] ?? "", (k) => (hot[n.name] = k)} onpick={() => onopen(n.name)} />
        {/if}
        <div class="seat">
          {#each n.apps.slice(0, MOST) as a, k (a)}<a href="/apps/{encodeURIComponent(a)}" aria-label={title(a)} title={kept.includes(a) ? `${title(a)} runs only here` : title(a)} style:--k={k}><AppIcon title={title(a)} mark={logo(a)} size={32} /></a>{/each}
          {#if n.apps.length > MOST}<button type="button" class="more" onclick={() => onopen(n.name)}>+{n.apps.length - MOST}</button>{/if}
          {#if !n.apps.length}<span class="empty">{n.gone ? "Its apps run on the others" : down(n) ? "Nothing runs here while it is away" : n.role === "server" ? "Only the cell itself" : "Free for new apps"}</span>{/if}
          {#if onease && !failing && tight(n)}<button type="button" class="b s ease" onclick={() => onease(n.name)}>Free up memory</button>{/if}
        </div>
      </div>
    </section>
  {/each}
</div>

{#each others as n (n.name)}
  <div class="other">
    {@render name(n)}
    {#if !down(n) && failing !== n.name}<Lines items={[fullest(n)]} onpick={() => onopen(n.name)} />{/if}
  </div>
{/each}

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
  .ease {
    margin-left: auto;
  }
  .other {
    margin-top: var(--s5);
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

  @media (prefers-reduced-motion: no-preference) {
    .seat a {
      animation: pop 0.4s calc(0.3s + var(--k) * 45ms) var(--ease) backwards;
    }
  }
</style>
