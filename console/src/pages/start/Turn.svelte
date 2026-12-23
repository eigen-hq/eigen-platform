<script lang="ts">
  // What one change turns into what (E-577): the app before it, who turns
  // it, the app with it, and the steps in between as one connected path.
  // Light runs to the new one, back when it goes back, and nowhere while it
  // waits. What did not hold stands faded, the side that is true now is lit.
  import type { components } from "../../lib/api/schema";
  import { rollingBack, trail, type Change } from "../../lib/change";
  import { logoKeys, mark } from "../../lib/logos";
  import { initials } from "../../lib/team";
  import { byAgent } from "../../lib/weeklog";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { theme } from "../../lib/theme/theme.svelte";
  import type { Turn } from "./turn";

  let { change: c, turn, title, app }: { change: Change; turn: Turn; title: string; app?: components["schemas"]["App"] } = $props();

  const agent = $derived(byAgent(c));
  const runs = $derived(c.phase === "Running");
  const back = $derived(c.phase === "RolledBack" || rollingBack(c));
  const held = $derived(c.phase === "Succeeded");
  const off = $derived(back || c.phase === "Failed" || c.phase === "Rejected");
  const note = $derived(held ? "now" : runs ? (back ? "going back" : "on its way") : back ? "it did not hold" : c.phase === "Failed" ? "it did not get there" : c.phase === "Rejected" ? (c.approval.by === "policy:settled" ? "not needed" : "not wanted") : c.waitsFor === "no-room" ? "once there is room" : "with a yes");
  const steps = $derived(trail(c));
  const at = $derived(runs ? steps.findIndex((s) => s.state === "open") : -1);
  const ICON = { done: "check", failed: "x", open: "dots", skipped: "dots" } as const;
</script>

{#snippet way()}<Thread state={held || runs ? "works" : "rest"} back={runs && back} dashed={!held && !runs} size={40} />{/snippet}
{#snippet tile()}<AppIcon {title} mark={app ? mark(logoKeys(app)) : undefined} size={40} />{/snippet}

<div class="tn" role="img" aria-label="Before: {turn.before.big}. With this change: {turn.after.big}, {note}.">
  <div class="sd" class:now={!held} class:none={turn.before.none}>
    {@render tile()}
    <span class="nt">{held ? "before" : "now"}</span>
    <b>{turn.before.big}</b>
  </div>
  <div class="ar">
    {@render way()}
    <span class="who">{#if back || off}<Icon name={back ? "undo" : "x"} size={18} />{:else if agent}<Mascot mood={held ? "happy" : runs ? "think" : "ask"} size={34} ring={runs} />{:else}<b>{initials(c.requester.name)}</b>{/if}</span>
    {@render way()}
  </div>
  <div class="sd" class:now={held} class:none={turn.after.none} class:off>
    {@render tile()}
    <span class="nt">{note}</span>
    <b>{turn.after.big}</b>
  </div>
</div>
{#if turn.gets.length}
  <ul class="gt">{#each turn.gets.slice(0, 4) as g (g)}<li>{g}</li>{/each}</ul>
{/if}
<ol class="pt">
  {#each steps as s, i (i)}
    <li class={s.state} class:at={i === at} style:--i={i} style:--c={theme.level ? theme.ramp((0.45 * i) / Math.max(1, steps.length - 1)) : undefined}>
      <span class="dt"><Icon name={ICON[s.state]} size={12} /></span>
      <span class="lb">{s.step}{#if s.state === "skipped"}<small>not needed</small>{/if}</span>
    </li>
  {/each}
</ol>

<style>
  .tn {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(96px, 0.5fr) minmax(0, 1fr);
    align-items: center;
    margin-top: var(--s4);
  }
  .sd {
    display: grid;
    gap: 2px;
    justify-items: start;
    align-content: start;
    min-height: 132px;
    padding: 18px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .sd.now {
    box-shadow:
      inset 0 0 0 1px color-mix(in oklch, var(--ink) 35%, transparent),
      0 0 26px color-mix(in oklch, var(--ink) 9%, transparent);
  }
  :global(:root[data-lv]) .sd.now {
    box-shadow:
      inset 0 0 0 1px color-mix(in oklch, var(--g2) 60%, transparent),
      0 0 26px color-mix(in oklch, var(--g2) 24%, transparent);
  }
  .sd.off > b {
    text-decoration: line-through;
    text-decoration-thickness: 1.5px;
    color: var(--mute);
  }
  .sd.none > :global(:first-child) {
    opacity: 0.35;
    filter: grayscale(1);
  }
  .nt {
    margin-top: 10px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .sd > b {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.25;
    letter-spacing: var(--tr-s);
    overflow-wrap: anywhere;
    text-wrap: balance;
  }
  .ar {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 0 8px;
  }
  .who {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--bg-page);
    font-size: var(--t-cap);
  }
  .gt {
    display: grid;
    gap: 4px;
    margin: var(--s4) 0 0;
    padding: 0 0 0 18px;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .pt {
    display: flex;
    margin: var(--s5) 0 0;
    padding: 0;
    list-style: none;
  }
  .pt li {
    position: relative;
    flex: 1 1 0;
    min-width: 0;
    display: grid;
    gap: 8px;
    font-size: var(--t-sm);
  }
  .pt li:last-child {
    flex: 0 1 auto;
  }
  .pt li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 28px;
    right: 6px;
    top: 10px;
    height: 2px;
    border-radius: 1px;
    background: var(--tint2);
    transform-origin: 0 50%;
  }
  .pt li.done:not(:last-child)::before {
    background: var(--c, var(--ink));
    box-shadow: 0 0 8px color-mix(in oklch, var(--c, transparent) 55%, transparent);
  }
  .dt {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--tint2);
    color: var(--mute);
  }
  .done .dt {
    background: var(--c, var(--ink));
    box-shadow: 0 0 10px color-mix(in oklch, var(--c, transparent) 45%, transparent);
    color: var(--bg-page);
  }
  .failed .dt {
    background: var(--bad);
    color: var(--bg-page);
  }
  .at .dt {
    background: linear-gradient(45deg, var(--g1), var(--g2), var(--g3), var(--g4));
    color: var(--bg-page);
  }
  .open:not(.at) .lb,
  .skipped .lb {
    color: var(--mute);
  }
  .lb {
    padding-right: 8px;
    font-weight: 500;
  }
  .lb small {
    display: block;
    font-size: var(--t-cap);
    font-weight: 400;
  }
  @media (prefers-reduced-motion: no-preference) {
    .pt li::before {
      animation: growx 0.5s calc(0.15s + var(--i, 0) * 0.14s) var(--ease) backwards;
    }
    .dt {
      animation: pop 0.35s calc(0.1s + var(--i) * 0.14s) var(--ease) backwards;
    }
    :global(:root[data-lv]) .at .dt {
      animation: breathe 1.6s ease-in-out infinite alternate;
    }
  }
  @container sec (max-width: 560px) {
    .tn {
      grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
      align-items: stretch;
    }
    .sd {
      min-height: 0;
      padding: 14px 12px;
    }
    .ar {
      padding: 0 6px;
    }
    .ar > :global(.th) {
      display: none;
    }
    .pt {
      flex-direction: column;
      gap: 14px;
    }
    .pt li {
      grid-template-columns: 22px minmax(0, 1fr);
      align-items: center;
    }
    .pt li:not(:last-child)::before {
      left: 10px;
      right: auto;
      top: 24px;
      width: 2px;
      height: 14px;
      animation: none;
    }
  }
</style>
