<script lang="ts">
  // The audit log day by day: each one who did something, with their deeds.
  import type { components } from "../../lib/api/schema";
  import { failed as notDone, said } from "../../lib/audit";
  import { grouped } from "../../lib/auditview";
  import { logoKeys, mark } from "../../lib/logos";
  import { byDay, clock24 } from "../../lib/time";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";

  type Action = components["schemas"]["Action"];
  type App = components["schemas"]["App"];
  let {
    actions,
    row,
    nameOf,
    onWhat,
    appOf,
    titles,
    onopen,
  }: {
    actions: Action[];
    /** Whose row an action is in. */ row: (a: Action) => string;
    nameOf: (key: string) => string;
    onWhat: (a: Action) => string;
    appOf: (a: Action) => App | undefined;
    titles: Record<string, string>;
    onopen: (a: Action) => void;
  } = $props();

  // What each one did on a day: the same thing on several counts as one, with how many.
  type Deed = { key: string; first: Action; list: Action[]; on: string };
  const story = $derived(
    byDay(actions, (a) => a.startedAt).map((d) => ({
      ...d,
      by: grouped(d.items, row).map(([key, list]) => ({
        key,
        list,
        deeds: grouped(list, (a) => `${a.action}|${notDone(a)}|${a.outcome === "accepted"}`).map(([k, l]): Deed => ({ key: k, first: l[0]!, list: l, on: [...new Set(l.map(onWhat))].slice(0, 2).join(", ") + (new Set(l.map(onWhat)).size > 2 ? ` and ${new Set(l.map(onWhat)).size - 2} more` : "") })),
      })),
    })),
  );
  // A deed done several times opens its single actions in place.
  let spread = $state("");
</script>

{#snippet face(key: string, a: Action, size = 36)}
  {#if a.actorKind === "person"}<span class="fa" style:--z="{size}px" aria-hidden="true">{nameOf(key).split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2)}</span>
  {:else if a.actorKind === "agent"}<Mascot mood="neutral" {size} />
  {:else}<span class="fa" style:--z="{size}px"><Icon name={a.actorKind === "machine" ? "server" : "set"} size={16} /></span>{/if}
{/snippet}

{#snippet one(a: Action)}
  {@const app = appOf(a)}
  <button type="button" class="deed" class:bad={notDone(a)} onclick={() => onopen(a)}>
    {#if app}<AppIcon title={titles[app.name] ?? app.name} mark={mark(logoKeys(app))} size={22} />{/if}
    <b>{said(a.action)}</b><small>{onWhat(a)}, {clock24(a.startedAt)}</small>
    {#if a.security}<em>Security</em>{/if}{#if notDone(a)}<em>{a.outcome === "rolledBack" ? "Rolled back" : "Did not go through"}</em>{:else if a.outcome === "accepted"}<em class="q">Waits</em>{/if}
  </button>
{/snippet}

{#each story as d (d.key)}
  <section class="dsec day">
    <h2>{d.day}</h2>
    <div class="by">
      {#each d.by as p (p.key)}
        <div class="p">
          {@render face(p.key, p.list[0]!)}
          <div>
            <b class="w">{nameOf(p.key)}</b>
            <div class="deeds">
              {#each p.deeds as x (x.key)}
                {@const id = `${d.key}/${p.key}/${x.key}`}
                {#if x.list.length === 1}{@render one(x.first)}
                {:else}
                  <button type="button" class="deed" class:bad={notDone(x.first)} aria-expanded={spread === id} onclick={() => (spread = spread === id ? "" : id)}><i>{x.list.length}</i><b>{said(x.first.action)}</b><small>{x.on}</small>{#if notDone(x.first)}<em>{x.first.outcome === "rolledBack" ? "Rolled back" : "Did not go through"}</em>{:else if x.first.outcome === "accepted"}<em class="q">Waits</em>{/if}<Icon name={spread === id ? "x" : "go"} size={12} /></button>
                  {#if spread === id}<div class="more">{#each x.list as a (a.id)}{@render one(a)}{/each}</div>{/if}
                {/if}
              {/each}
            </div>
          </div>
        </div>
      {/each}
    </div>
  </section>
{/each}

<style>
  .day {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: var(--s4);
  }
  h2 {
    margin: 6px 0 0;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .by {
    display: grid;
    gap: var(--s5);
  }
  .p {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 12px;
  }
  .fa {
    width: var(--z);
    height: var(--z);
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .w {
    display: block;
    margin: 8px 0;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .deeds,
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .more {
    flex-basis: 100%;
    padding: 8px;
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .deed {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    max-width: 100%;
    min-height: 34px;
    padding: 6px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .deed:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .deed b {
    font-weight: 600;
  }
  .deed small {
    min-width: 0;
    overflow-wrap: anywhere;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .deed i {
    flex: none;
    min-width: 20px;
    height: 20px;
    padding: 0 5px;
    border-radius: 10px;
    display: grid;
    place-items: center;
    background: var(--viz);
    color: var(--surface);
    font-size: var(--t-micro);
    font-style: normal;
    font-weight: 700;
  }
  .deed em {
    font-size: var(--t-cap);
    font-style: normal;
    font-weight: 600;
    color: var(--warn-ink);
    white-space: nowrap;
  }
  .deed em.q {
    color: var(--mute);
  }
  @media (max-width: 720px) {
    .day {
      grid-template-columns: minmax(0, 1fr);
    }
    .deed {
      flex-wrap: wrap;
      gap: 2px 8px;
    }
  }
</style>
