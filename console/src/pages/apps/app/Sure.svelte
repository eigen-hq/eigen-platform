<script lang="ts">
  // A step that asks once more before it runs: the button turns into a yes
  // and a way back, with what it means in a line. One at a time on the page.
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import type { AppPage } from "./page.svelte";
  let { s, key, label, run, primary = false, means = "", icon }: { s: AppPage; key: string; label: string; run: () => void; primary?: boolean; /** What the yes brings with it, said before it. */ means?: string; icon?: IconName } = $props();
</script>

{#if s.confirming === key}
  {#if means}<small class="means">{means}</small>{/if}
  <button class="b p" {@attach (el) => el.focus()} onclick={run}>Yes, {label.toLowerCase()}</button><button class="b" onclick={() => (s.confirming = "")}>Cancel</button>
{:else}
  <button class="b" class:p={primary} onclick={() => (s.confirming = key)}>{#if icon}<Icon name={icon} size={15} />{/if}{label}</button>
{/if}

<style>
  .means {
    flex-basis: 100%;
    max-width: 46ch;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--ink);
    text-wrap: pretty;
  }
</style>
