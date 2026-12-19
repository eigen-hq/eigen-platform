<script lang="ts">
  // One step of a path (E-577): a numbered stop on the line that joins the
  // steps, checked off once it is done. Its list is <ol class="steps">.
  import type { Snippet } from "svelte";
  import Icon from "../../ds/Icon.svelte";

  let { n, title, done = false, children }: { n: number; title: string; done?: boolean; children?: Snippet } = $props();
</script>

<li class:ok={done}>
  <span class="n">{#if done}<Icon name="check" size={14} />{:else}{n}{/if}</span>
  <div class="st"><b>{title}</b>{@render children?.()}</div>
</li>

<style>
  :global(ol.steps) {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 14px;
    padding-bottom: var(--s5);
  }
  li:last-child {
    padding-bottom: 0;
  }
  li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 15.25px;
    top: 36px;
    bottom: 4px;
    border-left: 1.5px solid var(--line);
    transform-origin: top;
  }
  li.ok:not(:last-child)::before {
    border-image: linear-gradient(var(--g1), var(--g2)) 1;
  }
  .n {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .ok .n {
    background: var(--ink);
    color: var(--bg-page);
  }
  .st {
    display: grid;
    gap: 8px;
    justify-items: start;
    min-width: 0;
    padding-top: 5px;
    font-size: var(--t-sm);
    line-height: 1.5;
  }
  .st > b {
    font-size: var(--t-body);
  }
  .st > :global(*) {
    max-width: 100%;
  }
  .st :global(:is(.box, .file, .frm)) {
    justify-self: stretch;
  }
  .st > :global(p) {
    margin: 0;
    color: var(--t2);
    text-wrap: pretty;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) li::before {
      animation: growy 0.5s var(--ease) 0.15s backwards;
    }
    :global(:root[data-lv]) .ok .n {
      animation: pop 0.35s var(--ease) backwards;
    }
  }
</style>
