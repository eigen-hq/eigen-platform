<script lang="ts">
  // The whole storage as one block (E-552, E-564): the used part on the
  // left in areas, an app each with its files and its database, what
  // removed apps left, and the rest; the free part beside it, and how long
  // it lasts. Every area opens.
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { lasts, sizeOf as big } from "../../lib/room";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Num from "../../ds/Num.svelte";
  import DbAreas from "../../ds/viz/DbAreas.svelte";
  import type { Fill } from "./storage";

  type S = components["schemas"];
  let { fill, apps, taking, left, short, onopen }: { fill: Fill; apps: S["App"][]; /** What each app takes: files and database, in bytes. */ taking: { app: string; files: number; database: number }[]; left: S["Storage"]["leftovers"]; short: boolean; onopen: (key: string) => void } = $props();

  const of = (name: string) => apps.find((a) => a.name === name);
  const color = (name: string) => {
    const m = of(name) && mark(logoKeys(of(name)!));
    return m && "hex" in m ? `#${m.hex}` : undefined;
  };
  // The largest by name; what is too small to see goes together.
  const items = $derived.by(() => {
    const all = taking.map((u) => ({ ...u, size: u.files + u.database })).filter((u) => u.size > 0);
    const big_ = all.filter((u) => u.size >= fill.used * 0.012);
    const small = all.filter((u) => !big_.includes(u));
    const sum = (xs: { size: number }[]) => xs.reduce((s, x) => s + x.size, 0);
    const rest = Math.max(0, fill.used - sum(all) - sum(left));
    return [
      ...big_.map((u) => ({ key: `app:${u.app}`, title: of(u.app)?.title || u.app, size: u.size, text: big(u.size), color: color(u.app), parts: u.files && u.database ? ([u.files, u.database] as [number, number]) : undefined })),
      ...(small.length ? [{ key: "small", title: `${small.length} small ones`, size: sum(small), text: big(sum(small)) }] : []),
      ...left.map((l) => ({ key: `left:${l.app}`, title: l.app, size: l.size, text: `${big(l.size)}, no longer used`, tone: "spare" as const })),
      ...(rest ? [{ key: "rest", title: "System and programs", size: rest, text: big(rest), tone: "rest" as const }] : []),
    ].sort((x, y) => y.size - x.size);
  });

  let w = $state(0);
  const narrow = $derived(w > 0 && w < 620);
  const tall = $derived(narrow ? 460 : 320);
  // The free part keeps room for its words.
  const used = $derived(Math.max(narrow ? 30 : 25, Math.min(narrow ? 80 : 82, fill.pct)));
  const free = $derived(Math.max(0, fill.size - fill.used));
</script>

<div class="dm" class:narrow bind:clientWidth={w} style:height="{tall}px">
  {#if w}
    <div class="us" style:flex="{used} 1 0">
      <DbAreas fill {items} w={narrow ? w : (w * used) / 100} h={narrow ? (tall * used) / 100 : tall} {onopen} label="What fills the storage">
        {#snippet lead(key)}
          {@const name = key.replace(/^app:/, "")}
          {@const a = key.startsWith("app:") ? of(name) : undefined}
          {#if a}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={28} />{:else}<span class="mt neu"><Icon name={key === "rest" ? "server" : key === "small" ? "apps" : "files"} /></span>{/if}
        {/snippet}
      </DbAreas>
    </div>
    <div class="fr" class:short style:flex="{100 - used} 1 0">
      <b><Num text={big(free)} /></b>
      <span>free{Number.isFinite(fill.days) ? (fill.days >= 730 ? ", enough for years" : `, enough for ${lasts(fill.days)}`) : ""}</span>
    </div>
  {/if}
</div>

<style>
  .dm {
    display: flex;
    gap: 4px;
  }
  .dm.narrow {
    flex-direction: column;
  }
  .us {
    min-width: 0;
    min-height: 0;
  }
  .fr {
    display: flex;
    flex-direction: column;
    justify-content: flex-end;
    min-width: 0;
    margin: 2px;
    padding: 14px;
    border: 1.5px dashed var(--hl3);
    border-radius: var(--r-md);
  }
  .fr.short {
    border-color: var(--bad);
  }
  .fr b {
    font-size: var(--t-num);
    font-weight: 600;
    letter-spacing: var(--tr-d);
    line-height: 1.1;
    font-variant-numeric: tabular-nums;
  }
  .fr span {
    margin-top: 4px;
    font-size: var(--t-sm);
    line-height: 1.35;
    color: var(--mute);
    text-wrap: balance;
  }
  .mt {
    width: 28px;
    height: 28px;
  }
</style>
