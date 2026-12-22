<script lang="ts">
  // A line of news beside what it is about (E-720), in the same hand as a
  // failure: the line that breaks there runs through here and ends in what
  // the news is. done: it worked, the line turns into a check. wait: it is
  // under way, light runs along it. note: good to know. care: worth a look.
  // Where a done thing can be taken back, onundo puts Undo right beside it.
  import type { Snippet } from "svelte";

  let { kind = "done", onundo, busy = false, children }: { kind?: "done" | "wait" | "note" | "care"; onundo?: () => void; busy?: boolean; children: Snippet } = $props();
  const id = $props.id();
</script>

<p class="ntc {kind}" role="status">
  <svg viewBox="0 0 34 18" width="34" height="18" fill="none" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <defs><linearGradient id="{id}g" gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="34" y2="0"><stop offset="0" stop-color="var(--g2, var(--accent))" /><stop offset="1" stop-color="var(--g1, var(--ok))" /></linearGradient></defs>
    {#if kind === "done"}<path pathLength="1" d="M1 10H15.5L20.5 15L31.5 3.5" stroke="url(#{id}g)" />
    {:else if kind === "wait"}<path class="bed" d="M1 9H33" /><path class="run" pathLength="1" d="M1 9H33" stroke="url(#{id}g)" />
    {:else}<path pathLength="1" d="M1 9H20" /><circle cx="26" cy="9" r="4" />{/if}
  </svg>
  <span class="tx">{@render children()}{#if onundo}{" "}<button type="button" class="lk" disabled={busy} onclick={onundo}>Undo</button>{/if}</span>
</p>

<style>
  .ntc {
    display: flex;
    align-items: flex-start;
    gap: var(--s2);
    margin: var(--s2) 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--ink);
    text-align: left;
    animation: in var(--d3) var(--ease);
  }
  svg {
    flex: none;
    margin-top: 0.5px;
    stroke: color-mix(in oklab, var(--ink) 40%, transparent);
  }
  .tx {
    min-width: 0;
    max-width: 68ch;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .done path {
    stroke-dasharray: 1;
    animation: draw 520ms var(--ease) both;
  }
  .note circle {
    stroke: var(--g2, var(--accent));
  }
  .care circle {
    stroke: var(--warn);
  }
  .wait .bed {
    stroke: var(--hl3);
  }
  .wait .run {
    stroke-dasharray: 0.35 1;
    animation: run 1.3s linear infinite;
  }
  @keyframes draw {
    from {
      stroke-dashoffset: 1;
    }
    to {
      stroke-dashoffset: 0;
    }
  }
  @keyframes run {
    from {
      stroke-dashoffset: 0.35;
    }
    to {
      stroke-dashoffset: -1;
    }
  }
  @keyframes in {
    from {
      opacity: 0;
      transform: translateY(3px);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .ntc,
    path {
      animation: none !important;
    }
  }
</style>
