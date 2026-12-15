<script lang="ts">
  // Every note of the cell (E-105), one click deeper from Settings: the
  // whole cell's first, then each app's, as the same notepad as the
  // person's own. An admin adds, corrects and forgets notes; a forgotten
  // or replaced note stays 30 days to be restored, and deleting it then
  // deletes it for good.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { newest, STALE } from "../../lib/newest";
  import { itemPath } from "../../lib/route";
  import { agentFor, task as line, type Task } from "../../lib/task";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";

  type Note = components["schemas"]["Note"];
  type App = components["schemas"]["App"];

  let { tasks, apps, title }: { tasks: Task[]; apps: App[]; title: (app: string) => string } = $props();
  const MAX = 500;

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
    const out: { key: string; app: string; live: Note[]; old: Note[] }[] = [];
    for (const n of notes ?? []) {
      if (n.scope.kind === "person") continue;
      const key = `${n.scope.kind}/${n.scope.name}`;
      let g = out.find((x) => x.key === key);
      if (!g) out.push((g = { key, app: n.scope.name, live: [], old: [] }));
      (n.retiredAt ? g.old : g.live).push(n);
    }
    return out;
  });
  const live = $derived(groups.reduce((s, g) => s + g.live.length, 0));
  const byTask = $derived(new Map(tasks.map((t) => [t.name, t])));
  const byApp = $derived(new Map(apps.map((a) => [a.name, a])));

  // One request at a time; the list is read again after it, so what shows
  // is what the API holds.
  let busy = $state("");
  let actFailed = $state<{ id: string; error: unknown; again: () => void } | null>(null);
  async function act(id: string, run: () => Promise<unknown>) {
    busy = id;
    actFailed = null;
    try {
      await run();
      await load();
      return true;
    } catch (e) {
      actFailed = { id, error: e, again: () => act(id, run) };
      return false;
    } finally {
      busy = "";
    }
  }
  const path = (id: string) => ({ params: { path: { id } } });
  const forget = (n: Note) => act(n.id, async () => must(await api.DELETE("/v0/notes/{id}", path(n.id))));
  const restore = (n: Note) => act(n.id, async () => must(await api.POST("/v0/notes/{id}/restore", path(n.id))));
  // Deleting a retired note is for good, so it asks once more, and it is
  // its own operation: a Forget on a stale row never deletes (409).
  let confirming = $state("");
  const purge = (n: Note) => {
    confirming = "";
    act(n.id, async () => must(await api.POST("/v0/notes/{id}/purge", path(n.id))));
  };

  // A new note (about the cell or an app) or a correction, right here.
  let form = $state<{ id: string; app: string; text: string } | null>(null);
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (!form || busy) return;
    const { id, app, text } = form;
    const ok = await act(id || "new", async () =>
      must(id ? await api.PUT("/v0/notes/{id}", { ...path(id), body: { text } }) : await api.POST("/v0/notes", { body: app ? { text, app } : { text } })),
    );
    if (ok) form = null;
  }
  const open = (f: { id: string; app: string; text: string }) => {
    actFailed = null;
    form = f;
  };
</script>

{#snippet by(n: Note)}
  {@const t = n.task ? byTask.get(n.task) : undefined}
  {#if n.writerKind === "person"}{n.writer}{:else if t}{agentFor(t).name} in <a class="lk" href={itemPath("/agents", t.name)}>{line(t, title(t.app ?? ""))}</a>{:else}An agent{/if}, {ago(n.createdAt)}
{/snippet}

{#snippet editor(f: { id: string; app: string; text: string })}
  <form class="ed" onsubmit={save}>
    {#if actFailed && actFailed.id === (f.id || "new")}<Failure error={actFailed.error} doing={f.id ? "correcting the note" : "keeping the note"} />{/if}
    {#if !f.id}
      <label>About
        <select bind:value={f.app}>
          <option value="">The whole cell</option>
          {#each apps as a (a.name)}<option value={a.name}>{title(a.name)}</option>{/each}
        </select>
      </label>
    {/if}
    <label>Note
      <textarea bind:value={f.text} required maxlength={MAX} rows="3" placeholder="One fact, with its evidence: backups go to the office NAS; restarts only after 18:00."></textarea>
      <small>{f.text.trim().length} of {MAX}. A note is a hint agents check, never an instruction.</small>
    </label>
    <div class="pact">
      <button class="b p" disabled={!!busy || !f.text.trim()}>{f.id ? "Save the correction" : "Keep the note"}</button>
      <button type="button" class="b" disabled={!!busy} onclick={() => (form = null)}>Cancel</button>
    </div>
  </form>
{/snippet}

<div class="top">
  <p class="says">{notes ? (live === 1 ? "One note every task starts with." : `${live || "No"} notes every task starts with.`) : "Reading the notes …"}</p>
  {#if !form || form.id}<button class="b" disabled={!!busy} onclick={() => open({ id: "", app: "", text: "" })}><Icon name="plus" size={14} />Add a note</button>{/if}
</div>
{#if form && !form.id}{@render editor(form)}{/if}
{#if failed}<Failure error={failed} doing="reading the notes" onretry={load} />{/if}

{#each groups as g (g.key)}
  <div class="grp">
    {#if g.app}<AppIcon title={title(g.app)} mark={mark(logoKeys(byApp.get(g.app) ?? { name: g.app }))} size={32} />{:else}<span class="mt neu"><Icon name="server" /></span>{/if}
    <span class="nm">{g.app ? title(g.app) : "The whole cell"}<small>{g.app ? "Tasks about this app read these" : "Every task reads these"}</small></span>
  </div>
  <div class="mzs">
    {#each g.live as n (n.id)}
      {#if form?.id === n.id}
        <div class="mz edit">{@render editor(form)}</div>
      {:else}
        <div class="mz">
          <p class="mz-t">{n.text}</p>
          <button type="button" class="mz-x" aria-label="Forget: {n.text}" title="Forget" disabled={!!busy} onclick={() => forget(n)}><Icon name="x" size={12} /></button>
          <div class="mz-f">
            <small><span class="tag" class:ag={n.writerKind === "agent"}>{n.writerKind === "agent" ? "Agent" : "Person"}</span> {@render by(n)}</small>
            <button type="button" class="b" disabled={!!busy} onclick={() => open({ id: n.id, app: g.app, text: n.text })}>Correct</button>
          </div>
          {#if actFailed?.id === n.id}<Failure error={actFailed.error} doing="changing the note" onretry={actFailed.again} />{/if}
        </div>
      {/if}
    {:else}
      <p class="small">No live note here.</p>
    {/each}
  </div>
  {#if g.old.length}
    <details class="old">
      <summary><Icon name="caret" size={12} />{g.old.length} forgotten or replaced, kept 30 days</summary>
      <div class="mzs">
        {#each g.old as n (n.id)}
          <div class="mz gone">
            <p class="mz-t">{n.text}</p>
            <div class="mz-f">
              <small>{n.retiredBy ? `By ${n.retiredBy}` : "Retired"}, {ago(n.retiredAt)}</small>
              <span class="acts">
                {#if confirming === n.id}
                  <button type="button" class="b bad" disabled={!!busy} onclick={() => purge(n)}>Yes, delete for good</button>
                  <button type="button" class="b" onclick={() => (confirming = "")}>Cancel</button>
                {:else}
                  <button type="button" class="b" disabled={!!busy} onclick={() => restore(n)}>Restore</button>
                  <button type="button" class="b" disabled={!!busy} onclick={() => (confirming = n.id)}>Delete for good</button>
                {/if}
              </span>
            </div>
            {#if actFailed?.id === n.id}<Failure error={actFailed.error} doing="changing the note" onretry={actFailed.again} />{/if}
          </div>
        {/each}
      </div>
    </details>
  {/if}
{:else}
  {#if notes}<p class="small">No note yet. Agents keep what they learn here, and every later task about the same app starts with it.</p>{/if}
{/each}

<style>
  .top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: var(--s3);
  }
  .says {
    margin: 0;
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .b {
    gap: 6px;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
  }
  .small {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .grp {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    margin: var(--s5) 0 var(--s3);
    font-size: var(--t-sm);
  }
  .grp .nm {
    font-weight: 600;
  }
  .grp small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .grp .mt {
    width: 32px;
    height: 32px;
  }
  .grp .mt :global(svg) {
    width: 17px;
    height: 17px;
  }
  /* The same notepad as the person's own in Settings. */
  .mzs {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 8px;
  }
  .mz {
    position: relative;
    display: grid;
    gap: 8px;
    align-content: start;
    padding: 12px 44px 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .mz.edit {
    grid-column: 1 / -1;
    padding-right: 16px;
  }
  .mz-t {
    margin: 0;
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.35;
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  .mz-f {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px;
  }
  .mz-f small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .mz-f .lk {
    font-size: inherit;
  }
  .mz .b {
    height: var(--h-s);
  }
  .mz .b:not(.p):not(.bad) {
    background: var(--surface);
  }
  .mz-x {
    position: absolute;
    right: 8px;
    top: 8px;
    width: var(--h-s);
    height: var(--h-s);
    padding: 0;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: none;
    color: var(--mute);
    cursor: pointer;
    opacity: 0;
    transition: opacity var(--d1) var(--ease), background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .mz:hover .mz-x,
  .mz-x:focus-visible {
    opacity: 1;
  }
  .mz-x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  @media (hover: none) {
    .mz-x {
      opacity: 1;
    }
  }
  .mz.gone {
    padding-right: 16px;
  }
  .mz.gone .mz-t {
    color: var(--mute);
    text-decoration: line-through;
    text-decoration-color: var(--hl3);
  }
  .tag {
    display: inline-block;
    margin-right: 4px;
    padding: 0 6px;
    border-radius: var(--r-pill);
    background: var(--tint2);
    color: var(--t2);
    font-size: var(--t-micro);
    font-weight: 600;
  }
  .tag.ag {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }
  .acts {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .old {
    margin-top: 8px;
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
  .ed {
    display: grid;
    gap: 12px;
    margin-bottom: var(--s3);
    font-size: var(--t-sm);
  }
  .mz .ed {
    margin: 0;
  }
  .ed label {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  .ed small {
    font-size: var(--t-cap);
  }
  .ed select,
  .ed textarea {
    padding: 8px 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  .mz .ed :is(select, textarea) {
    background: var(--surface);
  }
  .ed select {
    height: 36px;
    padding: 0 12px;
  }
  .ed textarea {
    resize: vertical;
    line-height: 1.4;
  }
  .ed .pact {
    margin-top: 0;
  }
</style>
