<script lang="ts">
  // How a page of the guide stands in this cell (E-412): one line, done or
  // not yet, with the page that does it. Nothing when the platform cannot
  // tell or the viewer may not read it.
  import { pageName } from "../../lib/guide";
  import { readState, type GuideState } from "../../lib/guidestate";
  import Icon from "@cell/ui/Icon.svelte";
  import { icon } from "./icons";

  let { slug, page = "", live = false, stacked = false }: { slug: string; page?: string; live?: boolean; /** In a narrow column: the button under the words. */ stacked?: boolean } = $props();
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

{#if state || page}
  <div class="now" class:ok={state?.ok} class:stacked role="status">
    {#if state}
      <span class="mk">{#if state.ok}<Icon name="check" size={14} />{:else}<Icon name={icon(state.icon)} size={14} />{/if}</span>
      <span class="nm">{state.text}{#if state.more}<small>{state.more}</small>{/if}</span>
    {:else}
      <span class="mk"><Icon name="go" size={14} /></span><span class="nm">You do this on {pageName(page)}</span>
    {/if}
    {#if page}<a class="b" href={page}>Open {pageName(page)} ›</a>{/if}
  </div>
{/if}

<style>
  .now {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 10px 10px 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .mk {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
    color: var(--mute);
  }
  .ok .mk {
    background: var(--ink);
    color: var(--bg-page);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
  }
  small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .b {
    text-decoration: none;
    background: var(--surface);
  }
  .stacked {
    grid-template-columns: 32px minmax(0, 1fr);
    padding: 12px;
  }
  .stacked .b {
    grid-column: 1 / -1;
    justify-content: center;
    height: auto;
    min-height: var(--h-b);
    padding-block: 6px;
    white-space: normal;
    text-align: center;
  }
  @container sec (max-width: 420px) {
    .now:not(.stacked) {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .now:not(.stacked) .b {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
