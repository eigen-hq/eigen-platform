<script lang="ts" generics="T extends string">
  // A small switch between a few views or values (E-552).
  let { value = $bindable(), options, label }: { value: T; options: [T, string][]; label: string } = $props();
</script>

<span class="seg2" role="group" aria-label={label}>
  {#each options as [v, t] (v)}
    <button type="button" class:on={value === v} aria-pressed={value === v} onclick={() => (value = v)}>{t}</button>
  {/each}
</span>

<style>
  button {
    border: 0;
    background: none;
    font: inherit;
    color: var(--mute);
    padding: 1px 8px;
    border-radius: var(--r-pill);
    cursor: pointer;
  }
  button.on {
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow-sm);
  }
  :global(.dsec) button,
  :global(.dh) button {
    padding: 4px 12px;
    white-space: nowrap;
  }
</style>
