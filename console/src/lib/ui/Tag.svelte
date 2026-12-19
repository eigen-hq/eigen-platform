<script lang="ts">
  // A short label next to a name: neutral, an agent's, or "needs a look".
  import type { Snippet } from "svelte";
  let { tone = "neutral", mono = false, children }: { tone?: "neutral" | "agent" | "warn" | "ok"; mono?: boolean; children: Snippet } = $props();
</script>

<span class="tag {tone}" class:mono>{@render children()}</span>

<style>
  .tag {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 22px;
    padding: 0 8px;
    border-radius: var(--r-sm);
    background: var(--raised);
    color: var(--t2);
    font-size: 11.5px;
    font-weight: 500;
    white-space: nowrap;
  }
  .mono {
    font-family: var(--font-mono);
    font-weight: 400;
    background: var(--tint2);
  }
  .agent {
    background: var(--accent-soft);
    color: var(--link);
  }
  .warn {
    background: color-mix(in oklab, var(--warn) 14%, var(--surface));
    color: var(--warn-ink);
  }
  .ok {
    background: color-mix(in oklch, var(--ok) var(--tint), var(--surface));
    color: var(--ok);
  }
</style>
