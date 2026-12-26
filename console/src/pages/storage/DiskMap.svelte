<script lang="ts">
  // The whole storage as one vessel (E-552, E-564, E-587): as high as it
  // is full, with each app in it by what its files and its database take,
  // what removed apps left, and the free room above with how long it
  // lasts. The liquid itself is the rest, so the system never buries the
  // apps. Everything in it opens.
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { lasts, sizeOf as big } from "../../lib/room";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Num from "../../ds/Num.svelte";
  import Vessel from "../../ds/viz/Vessel.svelte";
  import type { Fill } from "./disks";
  import { SMALL } from "./storage";

  type S = components["schemas"];
  let { fill, apps, taking, left, short, onopen }: { fill: Fill; apps: S["App"][]; /** What each app takes: files and database, in bytes. */ taking: { app: string; files: number; database: number }[]; left: S["Storage"]["leftovers"]; short: boolean; onopen: (key: string) => void } = $props();

  const of = (name: string) => apps.find((a) => a.name === name);
  // The largest by name; what is too small to see goes together.
  const items = $derived.by(() => {
    const all = taking.map((u) => ({ ...u, size: u.files + u.database })).filter((u) => u.size > 0);
    const big_ = all.filter((u) => u.size >= fill.used * SMALL);
    const small = all.filter((u) => !big_.includes(u));
    const sum = (xs: { size: number }[]) => xs.reduce((s, x) => s + x.size, 0);
    const rest = Math.max(0, fill.used - sum(all) - sum(left));
    return {
      rest,
      all: [
        ...big_.map((u) => ({ key: `app:${u.app}`, title: of(u.app)?.title || u.app, size: u.size, text: big(u.size), more: u.files && u.database ? `files ${big(u.files)}, database ${big(u.database)}` : "" })),
        ...(small.length ? [{ key: "small", title: `${small.length} small ones`, size: sum(small), text: big(sum(small)) }] : []),
        ...left.map((l) => ({ key: `left:${l.app}`, title: l.app, size: l.size, text: `${big(l.size)}, removed`, spare: true })),
      ],
    };
  });
  let w = $state(0);
  const free = $derived(Math.max(0, fill.size - fill.used));
</script>

<div bind:clientWidth={w}>
  <Vessel pct={fill.pct} bad={short} used={fill.used} items={items.all} rest={items.rest ? { key: "rest", title: "System and programs", text: big(items.rest) } : undefined} height={w && w < 620 ? 440 : 340} {onopen} label="What fills the storage: {fill.pct} % used, {big(free)} free">
    {#snippet lead(key, size)}
      {@const name = key.replace(/^(app|left):/, "")}
      {@const a = of(name)}
      {#if key.startsWith("left:")}<AppIcon title={name} mark={mark([name])} {size} state="sleep" />
      {:else if key.startsWith("app:") && a}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} {size} />
      {:else}<Icon name={key === "rest" ? "server" : key === "small" ? "apps" : "files"} size={Math.round(size * 0.7)} />{/if}
    {/snippet}
    <b class="free"><Num text={big(free)} /></b>
    <span class="for">free{Number.isFinite(fill.days) ? (fill.days >= 730 ? ", enough for years" : `, enough for ${lasts(fill.days)}`) : ""}</span>
  </Vessel>
</div>

<style>
  .free {
    display: block;
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .for {
    font-size: var(--t-sm);
    color: var(--t2);
  }
</style>
