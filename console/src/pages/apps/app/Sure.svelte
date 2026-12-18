<script lang="ts">
  // A step that asks once more before it runs: the button turns into a yes
  // and a way back. One at a time on the page.
  import type { AppPage } from "./page.svelte";
  let { s, key, label, run, primary = false }: { s: AppPage; key: string; label: string; run: () => void; primary?: boolean } = $props();
</script>

{#if s.confirming === key}
  <button class="b p" {@attach (el) => el.focus()} onclick={run}>Yes, {label.toLowerCase()}</button><button class="b" onclick={() => (s.confirming = "")}>Cancel</button>
{:else}
  <button class="b" class:p={primary} onclick={() => (s.confirming = key)}>{label}</button>
{/if}
