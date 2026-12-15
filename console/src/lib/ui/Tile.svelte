<script lang="ts">
  // A small rounded square with a line icon: neutral, an agent's, the
  // operator's, healthy or needing a look.
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";
  let {
    icon,
    tone = "neutral",
    size = 28,
    pulse = false,
  }: { icon: IconName; tone?: "neutral" | "agent" | "operator" | "ok" | "warn"; size?: number; pulse?: boolean } = $props();
</script>

<span class="tile {tone}" class:pulse style:--s="{size}px"><Icon name={icon} size={Math.round(size * 0.55)} /></span>

<style>
  .tile {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: var(--s);
    height: var(--s);
    border-radius: calc(var(--s) * 0.33);
    background: var(--raised);
    color: var(--ink);
  }
  .agent {
    background: var(--accent-soft);
    color: var(--link);
  }
  .operator {
    color: var(--t2);
  }
  .ok {
    background: color-mix(in oklch, var(--ok) var(--tint), var(--surface));
    color: var(--ok);
  }
  .warn {
    background: color-mix(in oklch, var(--warn) 14%, var(--surface));
    color: var(--warn);
  }
</style>
