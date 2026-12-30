<script lang="ts">
  // The disks as they are (E-552, E-564, E-1770): each machine's disk to look
  // into, all to one scale. From the left lie the system and the apps, each as
  // large as what it takes, up to one edge: the rest is free. Under it the
  // same parts as a list. Everything opens.
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { lasts, sizeOf as big } from "../../lib/room";
  import { machineName } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Num from "../../ds/Num.svelte";
  import type { Fill } from "./disks";
  import { onDisks } from "./disklay";
  import Drive, { type Face } from "./Drive.svelte";
  import { phone } from "../../ds/phone.svelte";
  import { CASE, grounds, plan, RIM, seen, type Plan } from "./driveplan";

  type S = components["schemas"];
  let { fill, nodes, apps, use, taking, onroom, onopen }: { fill: Fill; nodes: S["Node"][]; apps: S["App"][]; use?: S["Storage"]; /** What each app takes, every copy counted. */ taking: S["Storage"]["apps"]; /** What to do about a disk that runs short; left out where the person may not. */ onroom?: () => void; onopen: (key: string, of?: string[]) => void } = $props();

  const of = (name: string) => apps.find((a) => a.name === name);
  const nameOf = (key: string) => key.slice(key.indexOf(":") + 1);
  const isShort = (n: S["Node"]) => !!n.diskShort || (n.diskUsed ?? 0) >= n.disk * 0.85;
  let w = $state(0);
  const GAP = 24;
  const all = $derived(nodes.filter((n) => n.disk > 0));
  // On a phone the fullest one is shown, the others are lines.
  const there = $derived(phone.current ? all.toSorted((a, b) => (b.diskUsed ?? 0) / b.disk - (a.diskUsed ?? 0) / a.disk).slice(0, 1) : all);
  const others = $derived(all.filter((n) => !there.includes(n)));
  // One alone has its list beside it, several stand side by side.
  const beside = $derived(there.length === 1 && w >= 760);
  const cols = $derived(there.length === 1 ? 1 : Math.max(1, Math.min(there.length, there.length > 4 && there.length < 7 ? 3 : 4, Math.floor((w + GAP) / (250 + GAP)))));
  const ground = $derived(w ? grounds(there.map((n) => n.disk), beside ? w * 0.58 : (w - GAP * (cols - 1)) / cols, beside ? 560 : 460) : []);
  const highs = $derived(ground.map((_, i) => {
    const row = ground.slice(i - (i % cols), i - (i % cols) + cols);
    return Math.ceil(Math.max(...row.map((g) => seen(g.a + 2 * RIM, g.b + 2 * RIM, CASE).h)) + 56);
  }));
  const lies = $derived(use?.measured ? onDisks(all, apps, use, taking) : new Map<string, { key: string; value: number }[]>());
  const face = (key: string): Face => {
    if (key === "assistants") return { title: "Personal assistants", icon: "chat" };
    const a = of(nameOf(key));
    const title = a?.title || nameOf(key), twice = apps.some((x) => x !== a && x.title === title);
    return { title: twice ? `${title} (${nameOf(key)})` : title, mark: mark(a ? logoKeys(a) : [nameOf(key)]), gone: key.startsWith("left:") };
  };
  // What the picture shows by itself has a line, what stands together there has one too.
  const plans = $derived(ground.map((g, i) => plan(g.a, g.b, there[i]!.disk, there[i]!.diskUsed ?? 0, lies.get(there[i]!.name) ?? [], beside ? 7 : 4)));
  const restOf = (n: S["Node"]) => Math.max(0, (n.diskUsed ?? 0) - sum(lies.get(n.name) ?? []));
  const listed = (n: S["Node"], p: Plan): { key: string; value: number; of?: string[] }[] => (p.tiles.length ? p.tiles.toSorted((a, b) => +!!a.of - +!!b.of || b.value - a.value) : (lies.get(n.name) ?? []).slice(0, 5));
  /** It runs elsewhere, and only a copy of it lies here. */
  const isCopy = (n: S["Node"], key: string) => !n.apps.includes(nameOf(key)) && all.some((x) => x.apps.includes(nameOf(key)));
  const freeOn = (n: S["Node"]) => (n.diskUsed === undefined ? (n.ready ? "not measured" : "does not answer") : `${big(Math.max(0, n.disk - n.diskUsed))} of ${big(n.disk)} free`);
  const sum = (l: { value: number }[]) => l.reduce((n, x) => n + x.value, 0);
  let hot = $state<Record<string, string>>({});
  const free = $derived(Math.max(0, fill.size - fill.used));
</script>

{#snippet total()}
  <p class="sum"><b class="free"><Num text={big(free)} /></b><span>free of {big(fill.size)}{Number.isFinite(fill.days) && !all.some(isShort) ? (fill.days >= 730 ? ", enough for years" : `, enough for ${lasts(fill.days)}`) : ""}</span></p>
{/snippet}
{#snippet name(n: S["Node"])}
  <a class="nm" href={itemPath("/machines", n.name)}><b>{machineName(n.name)}</b>{#if !beside || n.diskUsed === undefined}<small class:short={isShort(n)}>{freeOn(n)}</small>{/if}</a>
{/snippet}

{#if !beside}{@render total()}{/if}
<div class="ds" class:beside bind:clientWidth={w} style:--n={cols} style:--gap="{GAP}px">
  {#each ground as g, i (there[i]!.name)}
    {@const n = there[i]!}
    {@const p = plans[i]!}
    {@const rest = restOf(n)}
    <div class="d">
      <Drive label="{machineName(n.name)}: {freeOn(n)}" a={g.a} b={g.b} plan={p} high={highs[i]!} dead={n.diskUsed === undefined} {face} short={isShort(n)} bind:hot={() => hot[n.name] ?? "", (k) => (hot[n.name] = k)} onpick={onopen} />
      <div class="say">
        {#if beside}{@render total()}{/if}
        {@render name(n)}
        {#if n.diskUsed === undefined}
          <a class="b s" href={itemPath("/machines", n.name)}>See why</a>
        {:else}
          <ul>
            {#if rest > n.disk / 1000}<li><button type="button" onclick={() => onopen("rest")}><i class="sys"><Icon name="server" size={14} /></i><span>{use?.measured ? "System and programs" : "In use"}</span><b>{big(rest)}</b></button></li>{/if}
            {#each listed(n, p) as x (x.key)}
              {#if x.of}
                <li><button type="button" onpointerenter={() => (hot[n.name] = x.key)} onpointerleave={() => (hot[n.name] = "")} onclick={() => onopen("small", x.of)}><i class="few" data-i="+{x.of.length}"></i><span>{x.of.length} smaller ones</span><b>{big(x.value)}</b></button></li>
              {:else}
                {@const f = face(x.key)}
                <li><button type="button" onpointerenter={() => (hot[n.name] = x.key)} onpointerleave={() => (hot[n.name] = "")} onfocus={() => (hot[n.name] = x.key)} onblur={() => (hot[n.name] = "")} onclick={() => onopen(x.key)}>{#if f.icon}<i class="sys"><Icon name={f.icon} size={14} /></i>{:else}<AppIcon title={f.title} mark={f.mark} state={f.gone ? "sleep" : undefined} size={24} />{/if}<span>{f.title}{#if x.key !== "assistants" && isCopy(n, x.key)}<small>Second copy</small>{/if}</span><b>{big(x.value)}</b></button></li>
              {/if}
            {/each}
          </ul>
          {#if isShort(n) && onroom}<button type="button" class="b s" onclick={onroom}>Make room</button>{/if}
        {/if}
      </div>
    </div>
  {/each}
</div>
{#each others as n (n.name)}<div class="other">{@render name(n)}</div>{/each}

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
  .ds {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: var(--s6) var(--gap);
  }
  .d {
    min-width: 0;
  }
  .beside .d {
    display: grid;
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    align-items: center;
    gap: var(--s6);
  }
  .nm {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0 12px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  .nm b {
    font-size: var(--t-body);
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nm small.short {
    color: var(--warn-ink);
    font-weight: 500;
  }
  .nm:hover b {
    text-decoration: underline;
  }
  ul {
    list-style: none;
    margin: 6px -8px 0;
    padding: 0;
  }
  li button {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 36px;
    padding: 6px 8px;
    border-radius: var(--r-sm, 8px);
    background: none;
    text-align: left;
    font-size: var(--t-sm);
    transition: background var(--d1) var(--ease);
  }
  li button:hover {
    background: var(--tint-ink);
  }
  li span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  li b {
    font-weight: 500;
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  li i {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 5.4px;
    font-size: 9px;
    font-style: normal;
    font-weight: 700;
  }
  li span small {
    margin-left: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .say > .b {
    margin-top: 10px;
  }
  .ds + .other {
    margin-top: var(--s6);
  }
  .other {
    margin-top: 14px;
  }
  .beside .sum {
    margin-bottom: var(--s5);
  }
  .few {
    background: var(--app-mono);
    color: var(--white);
  }
  .sys {
    background: linear-gradient(120deg, var(--g1), var(--g2));
    color: var(--white);
  }
</style>
