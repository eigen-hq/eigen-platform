<script lang="ts">
  // Where everything lies twice (E-552, E-565, E-587): the cell with its
  // apps on the left, every place that holds a copy on the right, joined by
  // the way the copy takes. Light runs to every place that has its copy;
  // where one did not arrive the line is red and still.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Wires, { type Wire } from "../../ds/viz/Wires.svelte";

  export type Spot = { key: string; icon: IconName; title: string; note: string; tag: string; state: "ok" | "copying" | "behind" | "failed"; onpick?: () => void };
  let { apps, places, onadd, onapp }: { apps: { name: string; title: string; mark?: Mark; need?: boolean; /** Its data lies on two machines. */ twice?: boolean }[]; places: Spot[]; /** For an admin: one more place. */ onadd?: () => void; onapp: (name: string) => void } = $props();

  const twice = $derived(apps.filter((a) => a.twice));
  const wires = $derived<Wire[]>([
    ...places.map((p): Wire => ({ from: "cell", to: p.key, state: p.state === "failed" ? "cut" : p.state === "behind" ? "rest" : "works", dashed: p.state === "behind", color: p.state === "behind" ? "var(--warn)" : undefined })),
    ...(places.length ? [] : [{ from: "cell", to: "free", state: "rest", dashed: true } as const]),
  ]);
</script>

<div class="cp">
  <Wires {wires} />
  <div class="cell" data-at="cell">
    <span class="ct1"><b>Your cell</b></span>
    <div class="logos">
      {#each apps.slice(0, 20) as a, i (a.name)}<button type="button" style:--k={i} onclick={() => onapp(a.name)} title={a.title} aria-label="{a.title}{a.need ? ': not backed up' : ''}"><AppIcon title={a.title} mark={a.mark} size={32} state={a.need ? "need" : ""} /></button>{/each}
      {#if apps.length > 20}<em>+{apps.length - 20}</em>{/if}
    </div>
    {#if twice.length}<p title={twice.map((a) => a.title).join(", ")}><Icon name="copy" size={14} />{twice.length === 1 ? `${twice[0]!.title} is also kept on a second machine, so it runs on when one fails.` : twice.length === apps.length ? "Everything is kept on two machines, so it runs on when one fails." : `${twice.length} of ${apps.length} apps are also kept on a second machine, so they run on when one fails.`}</p>{/if}
  </div>
  <div class="spots">
    {#each places as p, i (p.key)}
      <button type="button" class="sp {p.state}" data-at={p.key} style:--i={i} onclick={p.onpick} aria-label="{p.title}: {p.tag}. {p.note}" title={p.note}>
        <span class="mt neu"><Icon name={p.icon} /></span>
        <span class="nm"><b>{p.title}</b></span>
        <span class="tg">{#if p.state === "ok"}<Icon name="lock" size={12} />{/if}<Icon name={p.state === "ok" ? "check" : p.state === "copying" ? "up" : "warn"} size={14} />{p.tag}</span>
      </button>
    {/each}
    {#if onadd}
      <button type="button" class="sp free" data-at="free" onclick={onadd}><span class="mt neu"><Icon name="plus" /></span><span class="nm"><b>{places.length ? "Add a place" : "Choose a place"}</b>{#if places.length < 2}<small>{places.length ? "for a second copy, if you like" : "so a lost machine does not take the data with it"}</small>{/if}</span></button>
    {:else if !places.length}
      <div class="sp free" data-at="free"><span class="nm"><b>No place yet</b><small>An admin chooses one</small></span></div>
    {/if}
  </div>
</div>

<style>
  .cp {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1.05fr) minmax(0, 1fr);
    column-gap: clamp(40px, 14cqw, 160px);
    align-items: stretch;
    margin-top: var(--s4);
  }
  .cell {
    align-self: center;
    display: grid;
    gap: var(--s4);
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    min-width: 0;
  }
  .ct1 b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .logos {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .logos button {
    display: inline-flex;
    padding: 0;
    border: 0;
    border-radius: 8px;
    background: none;
    cursor: pointer;
    transition: transform var(--d2) var(--ease);
  }
  p {
    display: flex;
    gap: 8px;
    margin: 0;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  p :global(svg) {
    flex: none;
    margin-top: 1px;
  }
  .logos button:hover {
    transform: translateY(-3px);
  }
  .logos em {
    font: 600 var(--t-cap) var(--font);
    color: var(--mute);
  }
  .spots {
    display: grid;
    grid-auto-rows: 1fr;
    gap: 10px;
    min-width: 0;
  }
  .sp {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-width: 0;
    min-height: 62px;
    padding: 12px 14px;
    border: 0;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .sp.failed {
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--bad) 55%, transparent), 0 0 28px -8px var(--bad);
  }
  button.sp {
    cursor: pointer;
  }
  button.sp:not(.failed):hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .sp .mt {
    width: 32px;
    height: 32px;
  }
  .nm {
    min-width: 0;
  }
  .nm b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .nm small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .tg {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .failed .tg {
    color: var(--bad);
    font-weight: 600;
  }
  .behind .tg {
    color: var(--warn-ink);
  }
  .sp.free {
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .logos button {
      animation: pop 0.4s calc(0.05s + var(--k) * 30ms) var(--ease) backwards;
    }
    button.sp:not(.free) {
      animation: popin 0.4s calc(0.5s + var(--i) * 0.12s) var(--ease) backwards;
    }
  }
  @container sec (max-width: 640px) {
    .cp {
      grid-template-columns: minmax(0, 1fr);
      row-gap: 36px;
    }
    .spots {
      grid-auto-rows: auto;
    }
  }
  /* On a phone the places alone: which apps there are is under Apps (E-1613). */
  @media (max-width: 720px) {
    .cell,
    .cp > :global(:first-child:not(.spots)) {
      display: none;
    }
  }
</style>
