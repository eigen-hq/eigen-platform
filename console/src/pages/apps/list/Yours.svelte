<script lang="ts">
  // Apps that run the company's own changes (E-497): the project's tile
  // with the company's layer on it, a light for where it is and one not lit
  // yet for each version it is behind, and who looks after it.
  import type { components } from "../../../lib/api/schema";
  import { misfits, standing } from "../../../lib/adapted";
  import { logoKeys, mark } from "../../../lib/logos";
  import { initials } from "../../../lib/team";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";

  let { apps }: { apps: components["schemas"]["App"][] } = $props();
</script>

<ul>
  {#each apps as a (a.name)}
    {@const x = a.adapted!}
    {@const off = misfits(x.state)}
    <li>
      <a href="/apps/{encodeURIComponent(a.name)}#changes" aria-label="{a.title || a.name}: {standing(x)}. {x.line}" title={x.line}>
        <span class="two"><i></i><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} state={off ? "need" : ""} size={40} /></span>
        <span class="n"><b>{a.title || a.name}</b>{" "}<small class:bad={off}>{standing(x)}</small></span>
        <span class="st" aria-hidden="true">
          <u class="me"></u>{#each { length: Math.min(6, x.behind) } as _, k (k)}<u></u>{/each}{#if !x.behind && !off}<Icon name="check" size={14} />{/if}
        </span>
        <span class="fa" class:no={!x.keeper} title={x.keeper ? `${x.keeper} looks after it` : "Nobody looks after it yet"} data-i={x.keeper ? initials(x.keeper) : "?"}></span>
      </a>
    </li>
  {/each}
</ul>

<style>
  ul {
    list-style: none;
    margin: var(--s4) 0 0;
    padding: 0;
    display: grid;
    gap: 4px;
  }
  a {
    display: grid;
    grid-template-columns: 52px minmax(0, 1fr) auto 32px;
    align-items: center;
    gap: 14px;
    margin: 0 calc(var(--s3) * -1);
    padding: 8px var(--s3);
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
  }
  a:hover {
    background: var(--tint-ink);
  }
  .two {
    position: relative;
    display: inline-grid;
    width: 46px;
    padding: 6px 0 0 6px;
  }
  .two i {
    position: absolute;
    left: 0;
    top: 0;
    width: 40px;
    height: 40px;
    border-radius: 9px;
    background: color-mix(in oklch, var(--g2) 45%, transparent);
  }
  .n {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  small.bad {
    color: var(--bad);
  }
  .st {
    display: inline-flex;
    align-items: center;
  }
  u {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 20%, transparent);
  }
  u + u {
    margin-left: 5px;
  }
  .me {
    background: var(--ink);
  }
  :global(:root[data-lv]) .me {
    background: var(--g1);
    box-shadow: 0 0 10px color-mix(in oklch, var(--g1) 80%, transparent);
  }
  .st :global(svg) {
    margin-left: 6px;
  }
  .fa {
    width: 32px;
    height: 32px;
    margin: 0;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--tint2);
    font-weight: 600;
    text-transform: uppercase;
    font-size: var(--t-mark);
  }
  .fa.no {
    background: none;
    color: var(--mute);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
</style>
