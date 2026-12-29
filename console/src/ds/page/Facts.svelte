<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  export type Fact = { key: string; icon: IconName; name: string; /** How it stands, in a few words. */ is: string; tone?: "bad" | "warn"; href?: string; go?: () => void };
</script>

<script lang="ts">
  // Things somebody looks up or sets now and then, each a tile (E-1690): its
  // sign, its name and right under it how it stands, so the eye reads one
  // place and not both ends of a line. As many beside each other as fit.
  import Icon from "@cell/ui/Icon.svelte";

  let { facts, narrow = false }: { facts: Fact[]; /** In half a page: two beside each other. */ narrow?: boolean } = $props();
  // As many in a row as fit, and no lonely one left over: six stand three by three, the last row fills up.
  let wide = $state(0);
  const cols = $derived.by(() => {
    const n = facts.length || 1, fit = Math.max(1, Math.floor((wide + 8) / ((narrow ? 200 : 236) + 8)));
    return Math.ceil(n / Math.ceil(n / fit));
  });
</script>

{#snippet body(l: Fact)}
  <span class="i {l.tone ?? ''}"><Icon name={l.icon} size={18} /></span>
  <span class="w"><b>{l.name}</b>{#if l.is}<small class={l.tone ?? ""}>{l.is}</small>{/if}</span>
{/snippet}

<div class="facts" bind:clientWidth={wide} style:--n={cols}>
  {#each facts as l (l.key)}
    {#if l.href}<a class="f" href={l.href}>{@render body(l)}</a>
    {:else if l.go}<button type="button" class="f" onclick={l.go}>{@render body(l)}</button>
    {:else}<div class="f">{@render body(l)}</div>{/if}
  {/each}
</div>

<style>
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .f {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    flex: 1 1 calc((100% - 8px * (var(--n) - 1)) / var(--n) - 1px);
    min-width: 0;
    min-height: 60px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease), scale var(--d2) var(--ease);
  }
  :is(a, button).f:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  :is(a, button).f:active {
    scale: 0.985;
  }
  .i {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--tint-ink);
    color: var(--t2);
  }
  .i.bad {
    background: color-mix(in oklch, var(--bad) 12%, transparent);
    color: var(--bad);
  }
  .i.warn {
    background: color-mix(in oklch, var(--warn) 18%, transparent);
    color: var(--warn-ink);
  }
  .w {
    min-width: 0;
  }
  b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
  }
  small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  small:is(.bad, .warn) {
    color: var(--ink);
    font-weight: 500;
  }
</style>
