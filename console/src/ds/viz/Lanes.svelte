<script lang="ts">
  // What happened lately, a lane for each kind (E-1690): the apps as the bars
  // people know from status pages, a gap in them with the app's own logo; what
  // the agents and the people changed as the logo of the app they changed, at
  // its hour, with how often where they stand too close; each backup as its check at its hour. Every lane says its name and its sum, so
  // nothing here has to be guessed.
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import type { Mark } from "../../lib/logos";
  import { clock24, day } from "../../lib/time";
  import AppIcon from "../AppIcon.svelte";
  import DayMark from "./DayMark.svelte";

  type Shown = { title: string; mark?: Mark; /** Someone's own assistant. */ face?: boolean };
  type Hole = { from: number; to?: number; name: string; says: string; app?: Shown };
  type Lane = { key: string; icon: IconName; name: string; is: string; tone?: "warn"; href?: string } & (
    | { kind: "up"; holes: Hole[] }
    | { kind: "count"; at: { at: number; label: string; app: Shown }[] }
    | { kind: "marks"; marks: { at: number; state: "ok" | "late" | "part"; label: string }[] }
  );
  let { from, now = Date.now(), lanes, label }: { from: number; now?: number; lanes: Lane[]; label: string } = $props();

  let wide = $state(0);
  // As many bars as stand apart well; each is a stretch of time.
  const n = $derived(Math.max(16, Math.min(96, Math.floor(wide / 11))));
  const at = (t: number) => Math.min(1, Math.max(0, (t - from) / Math.max(1, now - from)));
  const col = (t: number) => Math.min(n - 1, Math.floor(at(t) * n));
  const down = (holes: Hole[], i: number) => holes.find((h) => i >= col(h.from) && i <= col(h.to ?? now));
  // Logos that would lie on each other become one, with how many it stands for.
  type Stop = { x: number; app: Shown; n: number; says: string };
  function stops(list: { at: number; label: string; app: Shown }[]): Stop[] {
    const out: Stop[] = [];
    for (const c of [...list].sort((a, b) => a.at - b.at)) {
      const x = Math.min(wide - 12, Math.max(12, at(c.at) * wide)), last = out.findLast((o) => x - o.x < 34);
      if (last) ((last.n += 1), (last.says += `\n${c.label}`));
      else out.push({ x, app: c.app, n: 1, says: c.label });
    }
    return out;
  }
  // The days or hours under the lanes, as many as there is room for.
  const ticks = $derived.by(() => {
    if (!wide) return [];
    const out: { x: number; says: string }[] = [], step = (now - from) / 864e5 > 1.6 ? 24 : 6, t = new Date(from);
    t.setMinutes(0, 0, 0);
    for (t.setHours(step === 24 ? 24 : (Math.floor(t.getHours() / step) + 1) * step); t.getTime() < now; t.setHours(t.getHours() + step)) {
      const x = at(t.getTime()) * wide;
      if (x > 18 && x < wide - 48 && x - (out.at(-1)?.x ?? -99) > 58) out.push({ x, says: step === 24 ? day(t.toISOString(), now).split(",")[0]! : clock24(t.toISOString()) });
    }
    return out;
  });
</script>

{#snippet head(l: Lane)}<Icon name={l.icon} size={16} /><b>{l.name}</b>{/snippet}

<div class="lanes" role="group" aria-label={label}>
  {#each lanes as l, k (l.key)}
    {#if l.href}<a class="n" href={l.href}>{@render head(l)}</a>{:else}<span class="n">{@render head(l)}</span>{/if}
    <div class="t" aria-hidden="true">
      {#if l.kind === "up"}
        {#each { length: n } as _, i (i)}{@const h = down(l.holes, i)}<i class="up" class:off={h} style:--k={i / n} title={h ? `${h.name} ${h.says}` : undefined}></i>{/each}
        {#each l.holes.slice(0, 4) as h (h.from + h.name)}{#if h.app}<span class="lo" style:left="{((col(h.from) + col(h.to ?? now) + 1) / 2 / n) * 100}%" title="{h.name} {h.says}"><AppIcon title={h.app.title} mark={h.app.mark} face={h.app.face} size={22} /></span>{/if}{/each}
      {:else if l.kind === "count"}
        {#each { length: n } as _, i (i)}<i class="c no"></i>{/each}
        {#each stops(l.at) as o, i (i)}<span class="lo" style:left="{o.x}px" title={o.says}><AppIcon title={o.app.title} mark={o.app.mark} face={o.app.face} size={24} />{#if o.n > 1}<em>{o.n}</em>{/if}</span>{/each}
      {:else}
        {#each { length: n } as _, i (i)}<i class="c no"></i>{/each}
        {#each l.marks as m (m.at)}<span class="lo" style:left="{at(m.at) * 100}%"><DayMark state={m.state} p={at(m.at)} size={22} title={m.label} /></span>{/each}
      {/if}
      {#if !k}<span class="w" bind:clientWidth={wide}></span>{/if}
    </div>
    <span class="v {l.tone ?? ''}">{l.is}</span>
  {/each}
  <div class="x" aria-hidden="true">{#each ticks as t (t.x)}<span style:left="{t.x}px">{t.says}</span>{/each}<span class="now">now</span></div>
</div>

<style>
  .lanes {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr) max-content;
    align-items: center;
    column-gap: var(--s5);
    row-gap: 6px;
  }
  .n {
    display: flex;
    align-items: center;
    gap: 8px;
    color: inherit;
    text-decoration: none;
  }
  a.n:hover b {
    color: var(--link);
  }
  .n > :global(svg) {
    color: var(--mute);
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .v {
    font-size: var(--t-sm);
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  .v.warn {
    color: var(--ink);
    font-weight: 600;
  }
  .t {
    position: relative;
    display: flex;
    align-items: center;
    height: 36px;
  }
  .w {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
  i {
    flex: 1 1 0;
    display: grid;
    place-items: center;
    height: 100%;
  }
  i::before {
    content: "";
    width: 5px;
    height: 24px;
    border-radius: 3px;
    background: var(--ink);
    animation: grow 0.5s calc(var(--k, 0) * 0.5s) var(--ease) both;
  }
  :global(:root[data-lv]) i::before {
    background: color-mix(in oklch, var(--g2) calc(var(--k, 0) * 100%), var(--g1));
  }
  :global(:root[data-lv]) .off::before,
  .off::before {
    height: 10px;
    background: var(--warn);
  }
  em {
    position: absolute;
    right: -7px;
    bottom: -5px;
    min-width: 15px;
    height: 15px;
    padding: 0 3px;
    border-radius: 8px;
    background: var(--ink);
    color: var(--bg-page);
    font-size: 10px;
    font-style: normal;
    font-weight: 700;
    line-height: 15px;
    text-align: center;
    font-variant-numeric: tabular-nums;
  }
  :global(:root[data-lv]) .no::before,
  .no::before {
    width: 3px;
    height: 3px;
    background: var(--hl3);
  }
  .lo {
    position: absolute;
    top: 50%;
    translate: -50% -50%;
    border-radius: 8px;
    box-shadow: 0 0 0 3px var(--ground, var(--surface));
    background: var(--ground, var(--surface));
  }
  .lo:has(> :global(i)) {
    border-radius: 50%;
  }
  .lo :global(i::before) {
    content: none;
  }
  .x {
    grid-column: 2;
    position: relative;
    height: 14px;
    font-size: var(--t-micro);
    line-height: 1;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .x span {
    position: absolute;
    translate: -50% 0;
    white-space: nowrap;
  }
  .x .now {
    right: 0;
    translate: none;
    color: var(--ink);
    font-weight: 600;
  }
  @keyframes grow {
    from {
      scale: 1 0;
    }
  }
  @container lanes (max-width: 620px) {
    .lanes {
      grid-template-columns: minmax(0, 1fr) max-content;
      row-gap: 2px;
      grid-auto-flow: row dense;
    }
    .t {
      grid-column: 1 / -1;
      margin-bottom: 8px;
    }
    .n {
      grid-column: 1;
    }
    .v {
      grid-column: 2;
    }
    .x {
      grid-column: 1 / -1;
    }
  }
</style>
