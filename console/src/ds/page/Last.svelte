<script lang="ts">
  // What the agents did here this week (E-552, E-577, E-1610): the person
  // reviews it where it belongs, and takes back what they do not want. A
  // page whose record is no change (people, sign-ins) keeps one card: the
  // number, the latest and the way to all.
  import { api, must } from "../../lib/api/client";
  import { named, type Change } from "../../lib/change";
  import { word } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { byAgent, thisWeek, undoable } from "../../lib/weeklog";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Folded from "./Folded.svelte";
  import Tap from "./Tap.svelte";
  import { phone } from "../phone.svelte";
  import Fence from "./Fence.svelte";

  let {
    text,
    href = "/changes",
    label,
    did = [],
    changes,
    title = (app) => app,
    admin = false,
    onundone,
  }: {
    text: string;
    href?: string;
    label: string;
    /** What happened at this place; the agent's own of the last week are counted. */
    did?: { createdAt: string; requester: { kind: string } }[];
    /** The same as changes, where they are some: then the newest stand here one by one. */
    changes?: Change[];
    /** What people call an app. */
    title?: (app: string) => string;
    /** Undoing is an admin's. */
    admin?: boolean;
    onundone?: () => void;
  } = $props();

  const own = $derived(thisWeek((changes ?? did) as Change[]).filter(byAgent));
  const n = $derived(own.length);
  // What came to its end; what still waits stands at the top of the page.
  const done = $derived(changes ? own.filter((c) => c.phase === "Succeeded").slice(0, 3) : []);

  let busy = $state("");
  let undoing = $state<Record<string, string>>({});
  let failed = $state<{ name: string; error: unknown; again: () => void } | null>(null);
  async function undo(c: Change) {
    busy = c.name;
    failed = null;
    try {
      undoing[c.name] = must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } })).name;
      onundone?.();
    } catch (error) {
      failed = { name: c.name, error, again: () => undo(c) };
    } finally {
      busy = "";
    }
  }
</script>

{#if done.length}
  <Folded icon="robot" title="Done this week" is={`${n} ${n === 1 ? "thing" : "things"}, by me`}>
    <section class="dsec wide did"><Fence>
    <div class="ch"><span class="ct"><Mascot mood="neutral" size={20} /><h2>I did {word(n)} {n === 1 ? "thing" : "things"} here this week</h2></span><a class="lk" {href}>Changes to {label} ›</a></div>
    <ul>
      {#each done as c (c.name)}
        <li>
          <Icon name="check" size={14} />
          <a href="/changes/{encodeURIComponent(c.name)}">{named(c, title(c.app))}</a>
          <time datetime={c.createdAt}>{ago(c.createdAt)}</time>
          <span class="r">
            {#if undoing[c.name]}<a class="lk" href="/changes/{encodeURIComponent(undoing[c.name]!)}">Undoing it ›</a>
            {:else if admin && undoable(c)}<button type="button" class="b" disabled={busy === c.name} aria-label="Undo: {named(c, title(c.app))}" onclick={() => undo(c)}><Icon name="undo" size={14} />Undo</button>{/if}
          </span>
        </li>
        {#if failed?.name === c.name}<li class="f"><Failure error={failed.error} onretry={failed.again} /></li>{/if}
      {/each}
    </ul>
  </Fence></section></Folded>
{:else if phone.current}
  <div class="taplist"><Tap icon="log" name="Changes to {label}" is={text} {href} /></div>
{:else}
  <section class="dsec wide did slim">
    <Mascot mood="neutral" size={28} />
    <span class="l">{#if n}<b>I did {word(n)} {n === 1 ? "thing" : "things"} here this week</b><small>{text}</small>{:else}<b>{text}</b>{/if}</span>
    <a class="lk" {href}>Changes to {label} ›</a>
  </section>
{/if}

<style>
  .slim {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    padding-block: var(--s4);
  }
  .l {
    flex: 1 1 240px;
    min-width: 0;
  }
  .l b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  .l small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  /* In a sheet the link above floats; beside it a row had no room left. */
  ul {
    clear: both;
    list-style: none;
    margin: var(--s3) 0 0;
    padding: 0;
  }
  li {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr) auto minmax(7.5rem, auto);
    align-items: center;
    gap: 12px;
    min-height: 40px;
    font-size: var(--t-sm);
  }
  li + li:not(.f) {
    border-top: 1px solid var(--hl);
  }
  li.f {
    display: block;
    padding-bottom: var(--s3);
  }
  li > :global(svg) {
    color: var(--ok);
  }
  li > a {
    color: inherit;
    font-weight: 500;
    text-decoration: none;
    overflow-wrap: anywhere;
  }
  li > a:hover {
    color: var(--link);
  }
  time {
    color: var(--mute);
    white-space: nowrap;
  }
  .r {
    justify-self: end;
  }
  .r .b {
    gap: 6px;
    background: var(--bg-page);
  }
  @container sec (max-width: 560px) {
    li {
      grid-template-columns: 20px minmax(0, 1fr) auto;
      gap: 2px 12px;
      padding: 8px 0;
    }
    time {
      grid-column: 2;
      grid-row: 2;
    }
    .r {
      grid-column: 3;
      grid-row: 1 / span 2;
    }
  }
</style>
