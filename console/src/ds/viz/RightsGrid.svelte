<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  /** yes: the row opens the app; via: through its department; all: everyone does. */
  export type Right = "yes" | "via" | "all" | "no";
  export type RightsRow = { key: string; name: string; sub: string; agent?: boolean; cells: Right[] };
</script>

<script lang="ts">
  // Who can use what (E-552): groups and agents down the side, the apps
  // across the top, a dot where one opens the other. A row opens its
  // group; a dot, for whoever may change it, opens who may use that app.
  import AppIcon from "../AppIcon.svelte";

  let { apps, rows, onrow, oncell }: { apps: { name: string; title: string; mark?: Mark }[]; rows: RightsRow[]; onrow?: (key: string) => void; oncell?: (row: string, app: string) => void } = $props();
  const SAYS: Record<Right, string> = { yes: "yes", via: "yes, through its department", all: "yes, like everyone", no: "no" };
</script>

<div class="rt-s" role="table" aria-label="Who can use which app" style:--n={apps.length}>
  <div class="rr th" role="row">
    <span role="columnheader"></span>
    {#each apps as a (a.name)}<span role="columnheader" title={a.title}><AppIcon title={a.title} mark={a.mark} size={22} /></span>{/each}
  </div>
  {#each rows as r (r.key)}
    <div class="rr" role="row">
      <span class="nm" role="rowheader">
        {#if onrow && !r.agent}<button type="button" onclick={() => onrow(r.key)}><b>{r.name}</b><small>{r.sub}</small></button>
        {:else}<b>{r.name}</b><small>{r.sub}</small>{/if}
      </span>
      {#each r.cells as c, i (i)}
        {@const a = apps[i]!}
        <span role="cell">
          {#if oncell && !r.agent}
            <button type="button" class="c {c}" title="{r.name}: {a.title}, {SAYS[c]}" aria-label="{r.name}: {a.title}, {SAYS[c]}. Change who may use {a.title}" onclick={() => oncell(r.key, a.name)}><i></i></button>
          {:else}
            <span class="c {c}" title="{r.name}: {a.title}, {SAYS[c]}"><i></i></span>
          {/if}
        </span>
      {/each}
    </div>
  {/each}
</div>

<style>
  .rt-s {
    overflow-x: auto;
  }
  .rr {
    display: grid;
    grid-template-columns: minmax(170px, 1.8fr) repeat(var(--n), minmax(34px, 1fr));
    align-items: center;
    min-height: 50px;
    border-top: 1px solid var(--hl);
    min-width: calc(170px + var(--n) * 34px);
  }
  .rr.th {
    border-top: 0;
    min-height: 44px;
  }
  .rr > span,
  .c {
    display: grid;
    place-items: center;
  }
  .rr > .nm {
    display: block;
    place-items: normal;
    min-width: 0;
    padding: 0 12px 0 0;
    text-align: left;
    font-size: var(--t-cap);
  }
  .nm button {
    display: block;
    width: 100%;
    padding: 0;
    text-align: left;
    font: inherit;
    color: inherit;
    border: 0;
    background: none;
    cursor: pointer;
  }
  .nm button:hover b {
    color: var(--link);
  }
  .nm b {
    display: block;
    font-weight: 600;
  }
  .nm small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  button.c {
    width: 100%;
    height: 50px;
    border: 0;
    background: none;
    padding: 0;
    border-radius: var(--r-sm);
    cursor: pointer;
  }
  button.c:hover,
  button.c:focus-visible {
    background: var(--tint-ink);
    outline: 0;
  }
  .c i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ink);
  }
  .c.via i {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .c.all i {
    background: color-mix(in oklch, var(--ink) 35%, transparent);
  }
  .c.no i {
    width: 8px;
    height: 1.5px;
    border-radius: var(--r-2);
    background: color-mix(in oklch, var(--ink) 18%, transparent);
  }
</style>
