<script lang="ts">
  // Where the nights are kept (E-552, E-1798): every place that holds a copy
  // stands under the stack, joined to it by the way the copy takes. Light
  // runs down to each that has it; where one did not arrive the way is broken.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";

  export type Spot = { key: string; icon: IconName; title: string; note: string; tag: string; state: "ok" | "copying" | "behind" | "failed"; onpick?: () => void };
  let { places, stack = false, onadd }: { places: Spot[]; /** The nights stand right above. */ stack?: boolean; /** For an admin: one more place. */ onadd?: () => void } = $props();
</script>

<div class="pl" class:stack>
  {#each places as p, i (p.key)}
    <button type="button" class="sp {p.state}" style:--i={i} style:--c="color-mix(in oklch, var(--g1), var(--g2) {(i / Math.max(1, places.length - 1)) * 100}%)" onclick={p.onpick} aria-label="{p.title}: {p.tag}. {p.note}" title={p.note}>
      <span class="ic"><Icon name={p.icon} size={18} /></span>
      <b>{p.title}</b>
      <span class="tg"><Icon name={p.state === "ok" ? "check" : p.state === "copying" ? "up" : "warn"} size={14} />{p.tag}{#if p.state === "ok"}<i title="Encrypted"><Icon name="lock" size={12} /></i>{/if}</span>
    </button>
  {/each}
  {#if onadd}
    <button type="button" class="sp free" onclick={onadd}><span class="ic"><Icon name="plus" size={18} /></span><b>{places.length ? "Add a place" : "Choose a place"}</b>{#if !places.length}<span class="tg">so a lost machine does not take the data with it</span>{/if}</button>
  {:else if !places.length}
    <div class="sp free"><b>No place yet</b><span class="tg">An admin chooses one</span></div>
  {/if}
</div>

<style>
  .pl {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr));
    gap: 10px;
    margin-top: var(--s4);
  }
  .pl.stack {
    margin-top: 34px;
  }
  .sp {
    position: relative;
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 2px;
    min-width: 0;
    padding: 14px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  button.sp:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  /* The way down from the stack. */
  .stack .sp:not(.free)::before {
    content: "";
    position: absolute;
    left: 50%;
    bottom: 100%;
    width: 3px;
    height: 34px;
    margin-left: -1.5px;
    background:
      linear-gradient(transparent, color-mix(in oklch, var(--c) 30%, white), transparent) 0 -34px / 100% 34px no-repeat,
      var(--c);
    box-shadow: 0 0 14px color-mix(in oklch, var(--c) 45%, transparent);
  }
  .stack .sp:is(.failed, .behind)::before {
    background: repeating-linear-gradient(var(--warn) 0 4px, transparent 4px 9px);
    box-shadow: none;
  }
  .ic {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    margin-bottom: 10px;
    border-radius: var(--r-sm);
    background: var(--tint2);
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .tg {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .tg i {
    display: inline-flex;
  }
  :is(.failed, .behind) .tg {
    color: var(--warn-ink);
    font-weight: 600;
  }
  .sp.free {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  @media (prefers-reduced-motion: no-preference) {
    .stack .sp:not(.free, .failed, .behind)::before {
      animation: down 2.6s calc(var(--i) * 0.5s) var(--ease) infinite;
    }
  }
  @keyframes down {
    to {
      background-position:
        0 34px,
        0 0;
    }
  }
  /* On a phone each place is a line: icon, name, state. */
  @media (max-width: 720px) {
    .pl,
    .pl.stack {
      grid-template-columns: minmax(0, 1fr);
      gap: 6px;
      margin-top: var(--s3);
    }
    .stack .sp::before {
      display: none;
    }
    .sp {
      grid-template-columns: auto minmax(0, 1fr) auto;
      align-items: center;
      gap: 12px;
      padding: 10px 12px;
    }
    .ic {
      margin: 0;
    }
  }
</style>
