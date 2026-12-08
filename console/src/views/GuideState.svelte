<script lang="ts">
  // How a page of the guide stands in this cell (E-412): a quiet line,
  // green when it is done. Nothing when the platform cannot tell or the
  // viewer may not read it.
  import { readState, type GuideState } from "../lib/guidestate";
  import Tile from "../lib/ui/Tile.svelte";

  let { slug, live = false }: { slug: string; live?: boolean } = $props();
  let state = $state<GuideState | null>(null);

  $effect(() => {
    void slug;
    let gone = false;
    const run = (fresh = false) => readState(slug, fresh).then((s) => !gone && (state = s));
    run();
    // The assistant's state follows the person as they connect one.
    const t = live && slug === "assistant" ? setInterval(() => run(true), 4000) : undefined;
    return () => {
      gone = true;
      clearInterval(t);
    };
  });
</script>

{#if state}
  <div class="state" class:ok={state.ok} role="status">
    <Tile icon={state.icon} tone={state.ok ? "ok" : "neutral"} size={26} />
    <span><strong>{state.text}</strong>{#if state.more}<small>{state.more}</small>{/if}</span>
  </div>
{/if}

<style>
  .state {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .ok {
    background: var(--color-ok-tile);
    box-shadow: none;
  }
  span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  strong {
    font-size: 13.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
</style>
