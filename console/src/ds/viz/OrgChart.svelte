<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  /** One person or agent in the chart; tone and note only when something stands out. */
  export type OrgMember = { key: string; name: string; initials?: string; agent?: boolean; admin?: boolean; note?: string; tone?: "warn" | "idle" | "sleep"; off?: boolean; fresh?: boolean };
  export type OrgBox = { key: string; name: string; apps: { title: string; mark?: Mark }[]; members: OrgMember[]; teams?: { key: string; name: string; members: OrgMember[] }[] };
</script>

<script lang="ts">
  // The company as a tree (E-552): its name on top, the departments under
  // it with their teams and people, then who sits nowhere yet and the
  // agents. A department's head shows the apps it opens; every face opens
  // that person.
  import Mascot from "../Mascot.svelte";
  import AppIcon from "../AppIcon.svelte";

  let { root, sub, boxes, onpick, onbox }: { root: string; sub: string; boxes: OrgBox[]; onpick: (key: string) => void; onbox?: (key: string) => void } = $props();
</script>

{#snippet member(m: OrgMember)}
  <button type="button" class="og-m" class:off={m.off} class:ag={m.agent} class:fresh={m.fresh} onclick={() => onpick(m.key)} aria-label="{m.name}: open">
    {#if m.agent}<Mascot mood="neutral" size={32} />{:else}<span class="fa">{m.initials}</span>{/if}
    <span class="og-n">
      <b>{m.name}{#if m.admin}<em>Admin</em>{/if}</b>
      {#if m.note}<small>{#if m.tone}<i class={m.tone}></i>{/if}<span>{m.note}</span></small>{/if}
    </span>
  </button>
{/snippet}

{#snippet head(b: { key: string; name: string; apps: { title: string; mark?: Mark }[] }, sub = false)}
  {#if onbox}
    <button type="button" class="og-h" class:sub onclick={() => onbox(b.key)} title="{b.name}: {b.apps.length === 1 ? '1 app' : `${b.apps.length} apps`}. Who may use what">
      <b>{b.name}</b>{@render icons(b.apps)}
    </button>
  {:else}
    <div class="og-h" class:sub><b>{b.name}</b>{@render icons(b.apps)}</div>
  {/if}
{/snippet}

{#snippet icons(apps: { title: string; mark?: Mark }[])}
  {#if apps.length}
    <span class="pi" title={apps.map((a) => a.title).join(", ")}>
      {#each apps.slice(0, 3) as a, i (i)}<AppIcon title={a.title} mark={a.mark} size={18} />{/each}
      {#if apps.length > 3}<em>+{apps.length - 3}</em>{/if}
    </span>
  {/if}
{/snippet}

<div class="og" role="group" aria-label="Org chart" style:--n={Math.max(1, boxes.length)}>
  <div class="og-top"><div class="og-root"><b>{root}</b><small>{sub}</small></div></div>
  {#if boxes.length}
    <div class="og-scroll">
      <div class="og-deps">
        {#each boxes as b (b.key)}
          <div class="og-d">
            {@render head(b)}
            {#each b.members as m (m.key)}{@render member(m)}{/each}
            {#each b.teams ?? [] as t (t.key)}
              {@render head({ ...t, apps: [] }, true)}
              {#each t.members as m (m.key)}{@render member(m)}{/each}
              {#if !t.members.length}<span class="og-0">nobody yet</span>{/if}
            {/each}
            {#if !b.members.length && !b.teams?.some((t) => t.members.length)}<span class="og-0">nobody yet</span>{/if}
          </div>
        {/each}
      </div>
    </div>
  {/if}
</div>

<style>
  .og {
    --g: var(--s3);
  }
  .og-top {
    display: flex;
    justify-content: center;
    position: relative;
    padding-bottom: var(--s5);
  }
  .og-top::after {
    content: "";
    position: absolute;
    left: 50%;
    bottom: 0;
    height: var(--s5);
    border-left: 1.5px solid var(--line);
  }
  .og-root {
    display: grid;
    gap: 2px;
    justify-items: center;
    text-align: center;
    padding: 12px 20px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    min-width: 200px;
  }
  .og-root b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .og-root small {
    font-size: var(--t-cap);
    color: color-mix(in oklch, var(--bg-page) 66%, transparent);
  }
  .og-scroll {
    overflow-x: auto;
    margin: 0 calc(-1 * var(--s5));
    padding: 0 var(--s5);
  }
  .og-deps {
    position: relative;
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(200px, 1fr));
    gap: var(--g);
    padding-top: var(--s5);
    align-items: start;
  }
  /* The bar from the first column's middle to the last one's. */
  .og-deps::before {
    content: "";
    position: absolute;
    top: 0;
    left: calc((100% - (var(--n) - 1) * var(--g)) / (2 * var(--n)));
    right: calc((100% - (var(--n) - 1) * var(--g)) / (2 * var(--n)));
    border-top: 1.5px solid var(--line);
  }
  .og-d {
    position: relative;
    display: grid;
    gap: 2px;
    padding: 6px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  .og-d::before {
    content: "";
    position: absolute;
    left: 50%;
    top: calc(-1 * var(--s5));
    height: var(--s5);
    border-left: 1.5px solid var(--line);
  }
  .og-h {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 6px 8px 6px 12px;
    border-radius: var(--r-sm);
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
    min-height: 32px;
  }
  button.og-h {
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  button.og-h:hover,
  button.og-h:focus-visible {
    background: var(--tint);
  }
  .og-h b {
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .og-h.sub {
    padding-left: 20px;
    margin-top: 4px;
  }
  .og-h.sub b {
    text-transform: none;
    letter-spacing: 0;
    font-size: var(--t-cap);
  }
  button.og-h:hover b {
    color: var(--ink);
  }
  .pi {
    display: flex;
    align-items: center;
    flex: none;
  }
  .pi :global(.tile) {
    box-shadow: 0 0 0 1.5px var(--bg-page);
  }
  .pi :global(.tile + .tile) {
    margin-left: -6px;
  }
  .pi em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
    margin-left: 4px;
    font-variant-numeric: tabular-nums;
  }
  .og-m {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 12px;
    border-radius: var(--r-md);
    border: 0;
    background: var(--surface);
    color: inherit;
    font: inherit;
    text-align: left;
    min-width: 0;
    cursor: pointer;
    transition: box-shadow var(--d1) var(--ease);
  }
  .og-m:hover,
  .og-m:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .og-m.off {
    opacity: 0.5;
  }
  .og-m.fresh {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .og-m.fresh .fa {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--line);
    color: var(--mute);
  }
  .fa {
    width: 32px;
    height: 32px;
    flex: none;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .og-n {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  .og-n b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .og-n b em {
    font-style: normal;
    font-size: var(--t-micro);
    font-weight: 600;
    letter-spacing: 0;
    margin-left: 6px;
    padding: 1px 6px;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    vertical-align: 1px;
  }
  .og-n small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .og-n small span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .og-n small i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
    flex: none;
  }
  .og-n small i.idle,
  .og-n small i.sleep {
    background: color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .og-0 {
    padding: 8px 12px;
    font-size: var(--t-cap);
    color: var(--mute);
  }

  /* Narrow: the tree runs down the left edge, each box beside it. */
  @container sec (max-width: 700px) {
    .og-top {
      justify-content: flex-start;
    }
    .og-top::after {
      left: 22px;
    }
    .og-root {
      justify-items: start;
      text-align: left;
      min-width: 0;
      flex: 1;
    }
    .og-scroll {
      overflow: visible;
      margin: 0;
      padding: 0;
    }
    .og-deps {
      grid-template-columns: minmax(0, 1fr);
      padding: 0 0 0 calc(22px + var(--s5));
    }
    .og-deps::before {
      display: none;
    }
    .og-d::before {
      left: calc(-1 * var(--s5));
      top: 24px;
      width: var(--s5);
      height: 0;
      border-left: 0;
      border-top: 1.5px solid var(--line);
    }
    .og-d::after {
      content: "";
      position: absolute;
      left: calc(-1 * var(--s5));
      top: calc(-1 * var(--g));
      bottom: 0;
      border-left: 1.5px solid var(--line);
    }
    .og-d:first-child::after {
      top: calc(-1 * var(--s5));
    }
    .og-d:last-child::after {
      bottom: auto;
      height: calc(var(--g) + 24px);
    }
  }
</style>
