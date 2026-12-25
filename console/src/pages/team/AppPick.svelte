<script lang="ts">
  // The apps someone from outside opens (E-939), as tiles to tap: what is
  // lit is open to them, and nothing else of the company is. With many
  // apps, the ones not picked wait behind one tap more.
  import { logoKeys, mark } from "../../lib/logos";
  import type { App } from "../../lib/team";
  import { plural } from "../../lib/text";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { apps, picked, who, busy = "", onpick }: { apps: App[]; picked: string[]; /** Whom it is for, in the label. */ who: string; /** The app that is being opened or closed. */ busy?: string; onpick: (name: string, on: boolean) => void } = $props();

  const FEW = 11;
  let all = $state(false);
  const title = (a: App) => a.title || a.name;
  // They stay where they are while one taps: the order does not follow the picks.
  const shown = $derived(all || apps.length <= FEW + 1 ? apps : apps.filter((a, i) => i < FEW || picked.includes(a.name)));
</script>

<div class="wall" role="group" aria-label="Apps {who} opens">
  {#each shown as a (a.name)}
    {@const on = picked.includes(a.name)}
    <button type="button" class:on aria-pressed={on} disabled={!!busy} class:busy={busy === a.name} onclick={() => onpick(a.name, !on)}>
      <span class="ic"><AppIcon title={title(a)} mark={mark(logoKeys(a))} size={40} /><i><Icon name={on ? "check" : "plus"} size={11} /></i></span>
      <span class="t">{title(a)}</span>
    </button>
  {/each}
  {#if shown.length < apps.length}<button type="button" class="rest" onclick={() => (all = true)}><span class="ic more" aria-hidden="true">+{apps.length - shown.length}</span><span class="t">{plural(apps.length - shown.length, "more", "more")}</span></button>{/if}
</div>

<style>
  .wall {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.75rem, 1fr));
    gap: 4px;
    padding: 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    min-width: 0;
    padding: 10px 4px 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--mute);
    font: inherit;
    cursor: pointer;
    transition: background var(--d2) var(--ease), color var(--d2) var(--ease);
  }
  button:hover:not(:disabled) {
    background: var(--surface);
  }
  button.on {
    background: var(--surface);
    color: var(--ink);
  }
  .ic {
    position: relative;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
  }
  .ic > :global(:first-child) {
    transition: opacity var(--d2) var(--ease), filter var(--d2) var(--ease);
  }
  button:not(.on) .ic > :global(:first-child:not(i)) {
    opacity: 0.55;
    filter: grayscale(0.7);
  }
  i {
    position: absolute;
    right: -6px;
    bottom: -4px;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
    box-shadow: 0 0 0 1.5px var(--line);
  }
  .on i {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .busy i {
    opacity: 0.4;
  }
  .more {
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .t {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-micro);
    font-weight: 500;
  }
</style>
