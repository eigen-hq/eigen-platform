<script lang="ts">
  // Every note of the cell (E-105), one click deeper from Settings: the
  // whole cell's first, then each app's, as the same slips as the person's
  // own. A forgotten or replaced note stays 30 days to be brought back, or
  // is deleted for good.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import { itemPath } from "../../lib/route";
  import type { Task } from "../../lib/task";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { correct, forget, purge, restore, type Note } from "./notes";
  import Slip from "./Slip.svelte";

  type App = components["schemas"]["App"];

  let { tasks, apps, title, username }: { username: string; tasks: Task[]; apps: App[]; title: (app: string) => string } = $props();

  let notes = $state<Note[] | null>(null);
  let failed = $state<unknown>(null);
  const guard = newest();
  async function load() {
    try {
      const answer = await guard(api.GET("/v0/notes"));
      if (answer === STALE) return;
      notes = must(answer);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    load();
    const i = setInterval(load, 15000);
    return () => clearInterval(i);
  });

  // One group per scope, in the API's order (cell first, then by app).
  // What is kept about the admin themselves shows with their own notes.
  const groups = $derived.by(() => {
    const out: { key: string; app: string; live: Note[]; old: Note[] }[] = notes ? [{ key: "cell/", app: "", live: [], old: [] }] : [];
    for (const n of notes ?? []) {
      if (n.scope.kind === "person") continue;
      const key = `${n.scope.kind}/${n.scope.name}`;
      let g = out.find((x) => x.key === key);
      if (!g) out.push((g = { key, app: n.scope.name, live: [], old: [] }));
      (n.retiredAt ? g.old : g.live).push(n);
    }
    return out;
  });
  const byTask = $derived(new Map(tasks.map((t) => [t.name, t])));
  const byApp = $derived(new Map(apps.map((a) => [a.name, a])));

  // The list is read again after each step, so what shows is what the API holds.
  const then = async (step: Promise<unknown>) => (await step, await load());
  const keep = async (app: string, text: string) => must(await api.POST("/v0/notes", { body: app ? { text, app } : { text } }));

  // An app without a note yet, picked for its first one.
  let fresh = $state("");
  const shown = $derived([...groups, ...(fresh && !groups.some((g) => g.app === fresh) ? [{ key: `app/${fresh}`, app: fresh, live: [], old: [] }] : [])]);
  const rest = $derived(apps.filter((a) => !shown.some((g) => g.app === a.name)));
</script>

{#if failed}<Failure error={failed} doing="reading the notes" onretry={load} />{/if}

{#each shown as g (g.key)}
  <section>
    <h3>{#if g.app}<AppIcon title={title(g.app)} mark={mark(logoKeys(byApp.get(g.app) ?? { name: g.app }))} size={32} />{:else}<span class="ic"><Icon name="home" size={18} /></span>{/if}{g.app ? title(g.app) : "Every task"}</h3>
    <div class="mzs">
      {#each g.live as n (n.id)}
        <Slip {n} me={username} href={n.task && byTask.has(n.task) ? itemPath("/agents", n.task) : undefined} onsave={(t) => then(correct(n, t))} onforget={() => then(forget(n))} />
      {/each}
      <Slip label={g.app ? `About ${title(g.app)}` : "For every task"} hint="One fact, such as: backups go to the office NAS." onsave={(t) => then(keep(g.app, t))} />
    </div>
    {#if g.old.length}
      <details class="old">
        <summary><Icon name="caret" size={12} />{g.old.length} forgotten, kept 30 days</summary>
        <div class="mzs">{#each g.old as n (n.id)}<Slip {n} me={username} onrestore={() => then(restore(n))} onpurge={() => then(purge(n))} />{/each}</div>
      </details>
    {/if}
  </section>
{/each}
{#if notes && rest.length}
  <div class="add"><span>Another app</span>{#each rest as a (a.name)}<button type="button" title={title(a.name)} aria-label="A note about {title(a.name)}" onclick={() => (fresh = a.name)}><AppIcon title={title(a.name)} mark={mark(logoKeys(a))} size={32} /></button>{/each}</div>
{/if}

<style>
  section {
    padding-bottom: var(--s5);
  }
  h3 {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0 0 var(--s3);
    font-size: var(--t-body);
    font-weight: 600;
  }
  .ic {
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 7px;
    background: var(--bg-page);
  }
  .mzs {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
    gap: 12px;
  }
  .old {
    margin-top: var(--s3);
  }
  .old summary {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 0;
    font-size: var(--t-cap);
    color: var(--mute);
    cursor: pointer;
    list-style: none;
  }
  .old summary::-webkit-details-marker {
    display: none;
  }
  .old summary :global(svg) {
    rotate: -90deg;
    transition: rotate var(--d1) var(--ease);
  }
  .old[open] summary :global(svg) {
    rotate: 0deg;
  }
  .old .mzs {
    margin-top: 8px;
  }
  /* The apps without a note yet. */
  .add {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .add span {
    margin-right: 8px;
  }
  .add button {
    border: 0;
    padding: 0;
    background: none;
    border-radius: 8px;
    cursor: pointer;
    opacity: 0.6;
    transition: opacity var(--d1) var(--ease);
  }
  .add button:is(:hover, :focus-visible) {
    opacity: 1;
  }
</style>
