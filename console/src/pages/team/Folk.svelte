<script lang="ts" module>
  export type Folk = { key: string; name: string; /** None for an agent: it has its face. */ initials?: string; is: string; tone?: string; off?: boolean; /** No longer here: the last of them, once all are asked for. */ gone?: boolean; done?: string; act?: { label: string; aria: string; off: boolean; go: () => void } };
</script>

<script lang="ts">
  // The people on a phone (E-1613), as in its contacts: a face, a name, how it
  // stands, and where somebody needs a hand the one press that gives it.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { rows, onpick }: { rows: Folk[]; onpick: (key: string) => void } = $props();
  const FEW = 7;
  let all = $state(false);
  const here = $derived(rows.filter((r) => !r.gone));
  const shown = $derived(all ? [...here, ...rows.filter((r) => r.gone)] : here.length <= FEW + 1 ? here : here.slice(0, FEW));
</script>

<ul class="taplist" aria-label="People">
  {#each shown as r (r.key)}
    <li>
      <button type="button" class="who" class:off={r.off} aria-label="{r.name}: {r.is}" onclick={() => onpick(r.key)}>
        {#if r.initials}<span class="fa" data-i={r.initials}></span>{:else}<Mascot mood="neutral" size={44} ring />{/if}
        <span class="tx"><b>{r.name}</b><small class={r.tone}>{r.is}</small></span>
      </button>
      {#if r.done}<span class="ok" role="status"><Icon name="check" size={14} />{r.done}</span>
      {:else if r.act}<button type="button" class="b" disabled={r.act.off} aria-label={r.act.aria} onclick={r.act.go}>{r.act.label}</button>{/if}
    </li>
  {/each}
  {#if shown.length < rows.length}<li><button type="button" class="who every" onclick={() => (all = true)}>All {rows.length} ›</button></li>{/if}
</ul>

<style>
  ul {
    margin: 0;
    padding: 6px 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-right: 12px;
  }
  .who {
    flex: 1;
    min-width: 0;
    min-height: 64px;
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    padding: 8px 0 8px 12px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
  }
  .who:active {
    background: var(--tint-ink);
  }
  .every {
    display: block;
    min-height: 48px;
    text-align: center;
    color: var(--link);
    font-size: var(--t-body);
  }
  .fa {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .off .fa {
    opacity: 0.45;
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
  small.warn {
    color: var(--ink);
  }
  small.bad {
    color: var(--bad);
  }
  .b {
    flex: none;
    height: 40px;
    padding: 0 16px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    border: 0;
  }
  .ok {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
  }
</style>
