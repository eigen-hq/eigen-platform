<script lang="ts" generics="T">
  // A block's reading as it stands (E-560): the block once it is read, a
  // plain line when its thing is gone, the failure with a retry, and under
  // it what a button just did or why it did not.
  import type { Snippet } from "svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../Icon.svelte";
  import type { Act, Reading } from "./read.svelte";

  let { r, gone, act, doing, children }: { r: Reading<T>; gone: string; act?: Act; doing: string; children: Snippet<[T]> } = $props();
</script>

{#if r.data !== undefined}
  {@render children(r.data)}
  {#if act?.said}<p class="said" role="status"><Icon name="check" size={14} />{act.said}</p>{/if}
  {#if act?.failed}<div class="fail"><Failure error={act.failed.error} {doing} onretry={act.failed.again} /></div>{/if}
{:else if r.gone}
  <p class="gone">{gone}</p>
{:else if r.error}
  <div class="fail"><Failure error={r.error} doing="reading {doing}" onretry={r.run} /></div>
{:else}
  <div class="wait" aria-label="Reading" aria-busy="true"><span></span><span></span></div>
{/if}

<style>
  .said,
  .gone {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 4px 0 0;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .said {
    color: var(--ink);
  }
  .gone {
    padding: 8px 0;
  }
  .fail {
    margin-top: 8px;
  }
  .wait {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    padding: 8px 0;
  }
  .wait span {
    height: 32px;
    border-radius: var(--r-sm);
    background: linear-gradient(90deg, var(--raised), var(--tint2), var(--raised)) 0 0 / 200% 100%;
    animation: sheen 1.4s ease-in-out infinite;
  }
  .wait span + span {
    height: 14px;
    border-radius: var(--r-pill);
  }
  @keyframes sheen {
    to {
      background-position: -200% 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .wait span {
      animation: none;
    }
  }
</style>
