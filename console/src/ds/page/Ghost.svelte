<script lang="ts">
  // The card that adds something new (E-552): a plus, what it adds, how.
  import Icon from "@cell/ui/Icon.svelte";

  let { title, sub, href, onclick }: { title: string; sub: string; href?: string; onclick?: () => void } = $props();
</script>

{#if href}
  <a class="gh" {href}><span class="mt neu"><Icon name="plus" /></span><span class="n"><b>{title}</b><small>{sub}</small></span></a>
{:else}
  <button type="button" class="gh" {onclick}><span class="mt neu"><Icon name="plus" /></span><span class="n"><b>{title}</b><small>{sub}</small></span></button>
{/if}

<style>
  .gh {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: var(--s5);
    border-radius: var(--r-lg);
    border: 1.5px dashed var(--line);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
    width: 100%;
  }
  .gh:hover {
    background: var(--tint-ink);
  }
  .mt {
    width: 32px;
    height: 32px;
  }
  .n b {
    display: block;
    font-size: var(--t-sm);
  }
  .n small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
