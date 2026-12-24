<script lang="ts">
  // The first address as a pill with a lock, and how many more there are.
  import Icon from "@cell/ui/Icon.svelte";
  let { first, more }: { first: string; more: number } = $props();
</script>

<div class="vad" role="img" aria-label="{first}{more ? ` and ${more} more ${more === 1 ? "address" : "addresses"}` : ''}, encrypted">
  <Icon name="lock" size={14} /><span class="dm">{first}</span>{#if more}<span class="mo">+{more}</span>{/if}
</div>

<style>
  .vad {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    width: 100%;
    min-width: 0;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .dm {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mo {
    margin-left: auto;
    color: var(--mute);
    font-weight: 400;
    font-size: var(--t-cap);
  }
</style>
