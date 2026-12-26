<!-- What a call brings that its line does not name (E-1283): each value with a word for what it is. -->
<script lang="ts">
  import type { components } from "../../lib/api/schema";
  import { localTimes } from "../../lib/time.ts";
  let { values }: { values?: components["schemas"]["CallValue"][] } = $props();
  const text = (v: unknown) => (v === true ? "yes" : v === false ? "no" : v === null || v === undefined ? "nothing" : typeof v === "string" ? localTimes(v) : String(v));
</script>

{#if values?.length}
  <dl>
    {#each values as v, i (i)}<div><dt>{v.name}</dt><dd>{text(v.value)}</dd></div>{/each}
  </dl>
{/if}

<style>
  dl {
    margin: var(--s2) 0 0;
    display: grid;
    gap: 2px;
    width: 100%;
    font-size: var(--t-cap);
    line-height: 1.5;
  }
  div {
    display: grid;
    grid-template-columns: minmax(80px, 32%) minmax(0, 1fr);
    gap: 8px;
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    color: var(--t2);
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
</style>
