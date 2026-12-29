<script lang="ts">
  // The disks as they are (E-552, E-564, E-1770): each machine's disk to look
  // into, all to one scale. The lit part is what is used, and in its front
  // corner stand the apps, each as large as what it takes there. Under it the
  // same as a list. Everything opens.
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
  import { CASE, grounds, RIM, seen } from "./driveplan";

  type S = components["schemas"];
  let { fill, nodes, apps, use, taking, onopen }: { fill: Fill; nodes: S["Node"][]; apps: S["App"][]; use?: S["Storage"]; /** What each app takes, every copy counted. */ taking: S["Storage"]["apps"]; onopen: (key: string, of?: string[]) => void } = $props();

  const of = (name: string) => apps.find((a) => a.name === name);
  const nameOf = (key: string) => key.slice(key.indexOf(":") + 1);
  const isShort = (n: S["Node"]) => !!n.diskShort || (n.diskUsed ?? 0) >= n.disk * 0.85;
  let w = $state(0);
  const GAP = 24;
  const there = $derived(nodes.filter((n) => n.disk > 0));
  // One alone has its list beside it, several stand side by side.
  const beside = $derived(there.length === 1 && w >= 760);
  const cols = $derived(there.length === 1 ? 1 : Math.max(1, Math.min(there.length, there.length > 4 && there.length < 7 ? 3 : 4, Math.floor((w + GAP) / (250 + GAP)))));
  const ground = $derived(w ? grounds(there.map((n) => n.disk), beside ? w * 0.6 : (w - GAP * (cols - 1)) / cols) : []);
  const highs = $derived(ground.map((_, i) => {
    const row = ground.slice(i - (i % cols), i - (i % cols) + cols);
    return Math.ceil(Math.max(...row.map((g) => seen(g.a + 2 * RIM, g.b + 2 * RIM, CASE).h)) + 56);
  }));
  // All disks have words on them or none.
  const words = $derived(Math.max(0, ...ground.map((g) => g.a)) >= 230);
  const lies = $derived(use?.measured ? onDisks(there, apps, use, taking) : new Map<string, { key: string; value: number }[]>());
  const face = (key: string): Face => {
    const a = of(nameOf(key));
    return { title: a?.title || nameOf(key), mark: mark(a ? logoKeys(a) : [nameOf(key)]), gone: key.startsWith("left:") };
  };
  // The list names the largest; a few small ones share a line.
  const LINES = 4;
  function lines(node: S["Node"]) {
    const all = lies.get(node.name) ?? [], cut = all.length > LINES + 1 ? LINES : all.length;
    return { own: all.slice(0, cut), few: all.slice(cut), rest: Math.max(0, (node.diskUsed ?? 0) - all.reduce((n, l) => n + l.value, 0)) };
  }
  const sum = (l: { value: number }[]) => l.reduce((n, x) => n + x.value, 0);
  let hot = $state<Record<string, string>>({});
  const free = $derived(Math.max(0, fill.size - fill.used));
</script>

<p class="sum"><b class="free"><Num text={big(free)} /></b><span>free{Number.isFinite(fill.days) ? (fill.days >= 730 ? ", enough for years" : `, enough for ${lasts(fill.days)}`) : ""}</span></p>
<div class="ds" class:beside bind:clientWidth={w} style:--n={cols} style:--gap="{GAP}px">
  {#each ground as g, i (there[i]!.name)}
    {@const n = there[i]!}
    {@const used = n.diskUsed}
    {@const l = lines(n)}
    <div class="d">
      <Drive a={g.a} b={g.b} size={n.disk} {used} lies={lies.get(n.name) ?? []} high={highs[i]!} {words} {face} bad={isShort(n)} bind:hot={() => hot[n.name] ?? "", (k) => (hot[n.name] = k)} onpick={onopen} />
      <div class="say">
        <a class="nm" href={itemPath("/machines", n.name)}><b>{machineName(n.name)}</b><small class:bad={isShort(n)}>{used === undefined ? (n.ready ? "not measured" : "does not answer") : `${big(Math.max(0, n.disk - used))} of ${big(n.disk)} free`}</small></a>
        {#if used !== undefined}
          <ul>
            {#each l.own as x (x.key)}
              {@const f = face(x.key)}
              <li><button type="button" onpointerenter={() => (hot[n.name] = x.key)} onpointerleave={() => (hot[n.name] = "")} onfocus={() => (hot[n.name] = x.key)} onblur={() => (hot[n.name] = "")} onclick={() => onopen(x.key)}><AppIcon title={f.title} mark={f.mark} state={f.gone ? "sleep" : undefined} size={24} /><span>{f.title}</span><b>{big(x.value)}</b></button></li>
            {/each}
            {#if l.few.length}<li><button type="button" onclick={() => onopen("small", l.few.map((x) => nameOf(x.key)))}><i class="few" data-i="+{l.few.length}"></i><span>{l.few.length} smaller ones</span><b>{big(sum(l.few))}</b></button></li>{/if}
            {#if l.rest > n.disk / 1000}<li><button type="button" onclick={() => onopen("rest")}><i class="sys"></i><span>{use?.measured ? "System and programs" : "In use"}</span><b>{big(l.rest)}</b></button></li>{/if}
          </ul>
        {/if}
      </div>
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
  .nm small.bad {
    color: var(--bad);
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
  .few {
    background: var(--app-mono);
    color: var(--white);
  }
  .sys {
    background: linear-gradient(120deg, var(--g1), color-mix(in oklch, var(--g1), var(--g2)), var(--g2));
    opacity: 0.8;
  }
</style>
