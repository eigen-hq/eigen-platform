<script lang="ts">
  // One line of a list on a phone (E-1613): a sign, what it is, and under it
  // how it stands. Two short lines wrap nowhere, where a name and its value
  // beside each other broke both. One press opens it.
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";

  let { icon, name, is = "", tone, href, onpress }: { icon: IconName; name: string; is?: string; tone?: "bad" | "wait" | "warn"; href?: string; onpress?: () => void } = $props();
</script>

{#snippet body()}
  <span class="ic {tone ?? ''}"><Icon name={icon} size={18} /></span><span class="tx"><b>{name}</b>{#if is}<small class={tone}>{is}</small>{/if}</span>{#if href || onpress}<i aria-hidden="true">›</i>{/if}
{/snippet}

{#if href}<a class="tap" {href}>{@render body()}</a>
{:else if onpress}<button type="button" class="tap" onclick={onpress}>{@render body()}</button>
{:else}<div class="tap">{@render body()}</div>{/if}

<style>
  .tap {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 60px;
    padding: 8px 16px 8px 12px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    text-decoration: none;
  }
  .tap:is(a, button):active {
    background: var(--tint-ink);
  }
  .ic {
    width: 40px;
    height: 40px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .ic.wait {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ic.bad {
    background: var(--bad);
    color: #fff;
  }
  .tx {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  b {
    display: block;
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.3;
  }
  small {
    display: block;
    margin-top: 1px;
    font-size: var(--t-sm);
    line-height: 1.3;
    color: var(--mute);
  }
  small.bad {
    color: var(--bad);
  }
  small.warn {
    color: var(--ink);
  }
  i {
    font-style: normal;
    font-size: 20px;
    line-height: 1;
    color: var(--mute);
  }
</style>
