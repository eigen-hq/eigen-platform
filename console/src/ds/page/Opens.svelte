<script lang="ts" module>
  import type { Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  /** A line of a window: what it is, how it stands, and what a press opens right under it. */
  export type Opening = { key: string; icon: IconName; name: string; is?: string; tone?: "bad" | "warn"; body: Snippet };
</script>

<script lang="ts">
  // The rest of a window (E-1833): a line each, which opens where it stands,
  // so no window lies over a window. One is open at a time.
  import Icon from "@cell/ui/Icon.svelte";
  import Fence from "./Fence.svelte";

  let { lines, open = $bindable("") }: { lines: (Opening | false | null | undefined)[]; open?: string } = $props();
  const shown = $derived(lines.filter((l): l is Opening => !!l));
  const id = $props.id();
</script>

<div class="opens">
  {#each shown as l (l.key)}
    {@const on = open === l.key}
    <section class:on>
      <h3><button type="button" aria-expanded={on} aria-controls="{id}{l.key}" onclick={() => (open = on ? "" : l.key)}><span class="ic {l.tone ?? ''}"><Icon name={l.icon} size={16} /></span><b>{l.name}</b>{" "}<small class={l.tone}>{l.is ?? ""}</small><Icon name="caret" size={14} /></button></h3>
      {#if on}<div id="{id}{l.key}" class="in"><Fence>{@render l.body()}</Fence></div>{/if}
    </section>
  {/each}
</div>

<style>
  .opens {
    border-radius: var(--r-lg);
    background: var(--raised);
    overflow: hidden;
  }
  section + section {
    border-top: 1px solid var(--hl);
  }
  h3 {
    margin: 0;
    font: inherit;
  }
  button[aria-controls] {
    display: grid;
    grid-template-columns: 32px auto minmax(0, 1fr) 14px;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 52px;
    padding: 8px 16px 8px 12px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  button[aria-controls]:hover {
    background: var(--tint-ink);
  }
  button[aria-controls]:focus-visible {
    outline: 2px solid var(--ink);
    outline-offset: -2px;
    border-radius: var(--r-lg);
  }
  .ic {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: color-mix(in oklab, var(--ink) 5%, transparent);
  }
  b {
    font-weight: 600;
  }
  small {
    overflow: hidden;
    text-align: right;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  small.warn,
  .ic.warn {
    color: var(--warn-ink);
  }
  small.bad,
  .ic.bad {
    color: var(--bad);
  }
  h3 button > :global(svg:last-child) {
    color: var(--mute);
    transition: rotate var(--d2) var(--ease);
  }
  .on h3 button > :global(svg:last-child) {
    rotate: 180deg;
  }
  .in {
    padding: 0 16px 16px;
    container: sec / inline-size;
  }
  @media (prefers-reduced-motion: no-preference) {
    .in {
      animation: fadein 0.25s var(--ease) both;
    }
  }
</style>
