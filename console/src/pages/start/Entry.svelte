<script lang="ts">
  // One entry of the knowledge with what belongs to it (E-466, E-468): its
  // text, the way to its source, the entries linked with it and why, and
  // what one can do from here: go on, connect, take a wrong link apart. Ops
  // answers about running the cell, so what an app wrote has no ask box
  // (E-478). Shown beside the space on Knowledge.
  import type { Snippet } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { newest, STALE } from "@cell/ui/newest";
  import { groupName } from "../../lib/groupname";
  import { opens, plural, readable } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { personName } from "../../lib/who";
  import Failure from "../../lib/ui/Failure.svelte";
  import Guide from "../guide/Body.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Talk from "../../ds/talk/Talk.svelte";
  import { ask } from "../../shell/ask.svelte";

  type Entry = components["schemas"]["ContextEntry"];
  type Link = components["schemas"]["ContextLink"];
  let {
    id,
    version,
    admin,
    appAsks,
    back,
    mark,
    title,
    onopen,
    onchange,
    onedit,
    ongone,
    onconnect,
  }: {
    id: string;
    // Read again when it changes: a link was made elsewhere on the page.
    version: number;
    admin: boolean;
    // Whether an ask can be about this app: it is installed.
    appAsks: (app: string) => boolean;
    // The entry one came from, and the way there.
    back?: { title: string; go: () => void };
    mark: Snippet<[string | undefined, string | undefined, number]>;
    title: (app: string) => string;
    onopen: (id: string) => void;
    onchange: () => void;
    onedit: (e: Entry) => void;
    ongone: () => void;
    onconnect: (e: Entry) => void;
  } = $props();

  let entry = $state<Entry | null>(null);
  let failed = $state<unknown>(null);
  let busy = $state(false);
  let actFailed = $state<unknown>(null);
  let confirming = $state(false);
  let whole = $state(false);
  let undo = $state<Link | null>(null);
  let all = $state(false);
  // What may belong to it: near in meaning and not linked (E-484).
  let offers = $state<Link[]>([]);
  let joined = $state("");
  const reading = newest();
  const offering = newest();
  async function read(which: string) {
    try {
      const answer = await reading(api.GET("/v0/context/{id}", { params: { path: { id: which } } }));
      if (answer === STALE) return;
      entry = must(answer);
      failed = null;
    } catch (e) {
      entry = null;
      failed = e;
    }
    offer(which);
  }
  async function offer(which: string) {
    try {
      const answer = await offering(api.GET("/v0/context/{id}/similar", { params: { path: { id: which } } }));
      if (answer !== STALE) offers = must(answer);
    } catch {
      offers = []; // a help, not the entry: without it the page says nothing
    }
  }
  let was = "";
  $effect(() => {
    void version;
    if (id !== was) [was, undo, all, confirming, whole, actFailed, offers, joined] = [id, null, false, false, false, null, [], ""];
    read(id);
  });

  async function act(run: () => Promise<unknown>) {
    busy = true;
    actFailed = null;
    try {
      await run();
      return true;
    } catch (e) {
      actFailed = e;
      return false;
    } finally {
      busy = false;
    }
  }
  const at = (l: Link) => ({ params: { path: { id, to: l.id } } });
  async function apart(l: Link) {
    if (await act(async () => must(await api.DELETE("/v0/context/{id}/links/{to}", at(l))))) {
      [undo, joined] = [l, ""];
      onchange();
    }
  }
  async function join(l: Link) {
    if (await act(async () => must(await api.PUT("/v0/context/{id}/links/{to}", at(l))))) {
      [undo, joined] = [null, l.title];
      onchange();
    }
  }
  async function putBack(l: Link) {
    if (await act(async () => must(await api.PUT("/v0/context/{id}/links/{to}", at(l))))) {
      undo = null;
      onchange();
    }
  }
  async function remove() {
    if (await act(async () => must(await api.DELETE("/v0/context/{id}", { params: { path: { id } } })))) ongone();
  }
  // An offer waved off was no link: there is nothing to put back.
  async function notThis(l: Link) {
    if (await act(async () => must(await api.DELETE("/v0/context/{id}/links/{to}", at(l))))) offer(id);
  }

  const guide = $derived(entry?.kind === "guide");
  const today = new Date().toISOString().slice(0, 10);
  const due = $derived(!!entry?.reviewBy && entry.reviewBy <= today);
  const who = (e: Entry) => (e.mine ? "You" : guide ? "The platform" : e.owner.startsWith("app:") ? title(e.owner.slice(4)) : (e.ownerName ?? personName(e.owner)));
  const reader = (r: string) => (r === "*" ? "Everyone" : r.startsWith("app:") ? `Whoever may open ${title(r.slice(4))}` : (entry?.readerNames?.[r] ?? groupName(r.replace(/^(group|user):/, ""))));
  const kinds: Record<string, string> = { document: "Document", ticket: "Ticket", person: "Person", company: "Company", guide: "Platform guide" };
  const from = $derived(!entry ? "" : guide ? "Platform guide" : entry.externalId ? `${kinds[entry.kind ?? "document"]} in ${title(entry.app ?? "")}` : entry.app ? `About ${title(entry.app)}` : "About the whole cell");
  // What an app wrote is often a long page: its start, and the rest on a
  // press, so the way to its app and its links stay in reach.
  const LONG = 1200;
  const text = $derived(entry?.externalId && !guide ? readable(entry.body ?? "") : "");
  const start = $derived(text.length > LONG * 1.3 ? text.slice(0, Math.max(text.lastIndexOf("\n", LONG), LONG / 2)) : text);
  const FEW = 8;
  const links = $derived(entry?.links ?? []);
  const shown = $derived(all || links.length <= FEW + 2 ? links : links.slice(0, FEW));
  const clean = (t: string) => t.replace(/^Guide: /, "");

  // With the keyboard the focus moves on to the entry that opened, from the link that is gone.
  const land = (node: HTMLElement) => {
    if (document.activeElement === document.body) node.focus({ preventScroll: true });
  };
</script>

{#if back}
  <button type="button" class="lk bk" onclick={back.go}><Icon name="back" size={14} />Back to {back.title}</button>
{/if}
{#if failed}
  <Failure error={failed} doing="reading entry {id} of the knowledge" onretry={() => read(id)} />
{:else if !entry}
  <p class="small">Reading …</p>
{:else}
  <article>
    <header>
      <span class="from">{@render mark(entry.app, entry.kind, 22)}{from}</span>
      {#key entry.id}<h2 tabindex="-1" use:land>{clean(entry.title)}</h2>{/key}
      {#if !guide}<p class="small">{who(entry)}, {ago(entry.updatedAt)}{#if entry.reviewBy}; <span class:due>{due ? "review due since" : "review by"} {entry.reviewBy}</span>{/if}</p>{/if}
      <!-- Who found it here goes on in its app: the way there comes before its text. -->
      {#if entry.externalId && !guide && opens(entry.ref)}<a class="b p" href={opens(entry.ref)} target="_blank" rel="noreferrer"><Icon name="go" size={14} />Open in {title(entry.app ?? "")}</a>{/if}
    </header>
    {#if entry.body && guide}
      <!-- A page of the guide is long: what it is about, and the rest on a press, so its links stay in reach. -->
      <p class="body">{entry.body.split("\n\n", 1)[0]}</p>
      {#if whole}<Guide body={entry.body.slice(entry.body.indexOf("\n\n") + 2)} compact />{/if}
    {:else if text}<div class="said"><Prose text={whole ? text : start} /></div>
    {:else if entry.body}<p class="body">{entry.body}</p>{/if}
    <div class="acts">
      {#if guide}
        {#if !whole}<button type="button" class="b" onclick={() => (whole = true)}>Read it here</button>{/if}
        <a class="b" href="/guide/{entry.externalId}"><Icon name="book" size={14} />Open in the guide</a>
      {:else if !whole && start !== text}<button type="button" class="b" onclick={() => (whole = true)}>Read all of it</button>
      {:else if opens(entry.ref)}
        {#if !entry.externalId}<a class="b" href={opens(entry.ref)} target="_blank" rel="noreferrer"><Icon name="go" size={14} />Open the link</a>{/if}
      {/if}
      {#if entry.mine}
        <button type="button" class="b" disabled={busy} onclick={() => onedit(entry!)}>Change</button>
        {#if confirming}
          <button type="button" class="b no" disabled={busy} onclick={remove}>Yes, delete for good</button>
          <button type="button" class="lk" onclick={() => (confirming = false)}>Cancel</button>
        {:else}
          <button type="button" class="lk" disabled={busy} onclick={() => (confirming = true)}>Delete</button>
        {/if}
      {/if}
    </div>
    {#if entry.ref && !opens(entry.ref) && !guide}
      <details class="raw"><summary>Where it lives</summary><code>{entry.ref}</code></details>
    {/if}
    {#if actFailed}<Failure error={actFailed} doing="changing entry {id} of the knowledge" />{/if}

    <section aria-label="What belongs to it">
      <div class="bh">
        <b>{links.length ? `${plural(links.length + (entry.moreLinks ?? 0), "entry belongs", "entries belong")} to it` : "Nothing is linked with it yet"}</b>
        <button type="button" class="lk" onclick={() => onconnect(entry!)}><Icon name="plus" size={14} />Connect</button>
      </div>
      {#if undo}
        <p class="note" role="status">{undo.title} does not belong here any more, for everyone. <button type="button" class="lk" disabled={busy} onclick={() => putBack(undo!)}>Undo</button></p>
      {/if}
      {#each shown as l (l.id)}
        <div class="prow ln">
          <button type="button" class="pick" onclick={() => onopen(l.id)}>{@render mark(l.app, l.kind, 28)}<span class="nm">{clean(l.title)}<small>{l.why.join(". ")}</small></span></button>
          <span class="tr"><button type="button" class="x" disabled={busy} title="Does not belong here" aria-label="{l.title} does not belong here" onclick={() => apart(l)}><Icon name="x" size={14} /></button></span>
        </div>
      {/each}
      {#if shown.length < links.length}<button type="button" class="lk more" onclick={() => (all = true)}>Show {links.length - FEW} more</button>
      {:else if entry.moreLinks}<p class="small more">And {entry.moreLinks} more.</p>{/if}
      {#if joined}<p class="note" role="status">{joined} belongs here now, for everyone who reads both.</p>{/if}
    </section>
    {#if offers.length}
      <section aria-labelledby="h-offers">
        <div class="bh"><b id="h-offers">May belong to this</b></div>
        {#each offers as l (l.id)}
          <div class="prow ln">
            <button type="button" class="pick" onclick={() => onopen(l.id)}>{@render mark(l.app, l.kind, 28)}<span class="nm">{clean(l.title)}<small>{l.app ? title(l.app) : l.kind === "guide" ? "Platform guide" : "Shared by people"}, {ago(l.updatedAt)}</small></span></button>
            <span class="tr">
              <button type="button" class="b sm" disabled={busy} aria-label="Connect {l.title}" onclick={() => join(l)}>Connect</button>
              <button type="button" class="x" disabled={busy} title="Does not belong here" aria-label="{l.title} does not belong here" onclick={() => notThis(l)}><Icon name="x" size={14} /></button>
            </span>
          </div>
        {/each}
      </section>
    {/if}

    <p class="readers"><span class="small">Read by</span>{#if !entry.readers.length}<span class="chip">Only you</span>{/if}{#if entry.readers.includes("check")}<span class="chip">Who may read it in {title(entry.app ?? "")}</span>{:else}{#each entry.readers as r (r)}<span class="chip">{reader(r)}</span>{/each}{/if}</p>
    {#if ask.can && (!entry.externalId || guide)}
      {#key entry.id}
        <!-- Only the id goes to the agent: a title is another person's text, which it may not get (E-227). -->
        <div class="ask">
          <Talk
            at="band"
            placeholder="Ask about this entry …"
            about="entry {entry.id} of the context index{entry.app && appAsks(entry.app) ? `, about the app ${entry.app}` : ''}: read it and the entries linked with it. If it is not there for you, say that you may not read it"
          />
          {#if !entry.mine && !guide}<p class="small">I read it only if you or an admin wrote it.</p>{/if}
        </div>
      {/key}
    {/if}
  </article>
{/if}

<style>
  article {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  header {
    display: grid;
    gap: 6px;
    justify-items: start;
  }
  h2:focus-visible {
    outline: none;
  }
  h2 {
    margin: 0;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
    overflow-wrap: anywhere;
    text-wrap: balance;
  }
  p {
    margin: 0;
  }
  header .b {
    margin-top: 6px;
  }
  .from {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--t2);
  }
  .due {
    color: var(--warn-ink);
    font-weight: 600;
  }
  .body,
  .said {
    overflow-wrap: anywhere;
    line-height: 1.6;
    font-size: var(--t-body);
    text-wrap: pretty;
  }
  .body {
    white-space: pre-wrap;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .acts:empty {
    display: none;
  }
  a.b {
    text-decoration: none;
  }
  .b.no {
    color: var(--bad);
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .lk {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: var(--t-sm);
  }
  .bk {
    margin-bottom: var(--s3);
  }
  .raw summary {
    cursor: pointer;
    color: var(--link);
    font-size: var(--t-sm);
  }
  .raw code {
    display: block;
    margin-top: 6px;
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
  .bh {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    padding-bottom: 4px;
    font-size: var(--t-sm);
  }
  /* A link keeps its way apart beside it, also in the narrow aside. */
  .prow.ln {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .prow.ln .tr {
    grid-column: 2;
  }
  .pick {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    padding: 0;
    border: 0;
    background: none;
    text-align: left;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .pick:hover .nm {
    color: var(--link);
  }
  .pick > :global(:first-child) {
    justify-self: center;
  }
  .x {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--mute);
  }
  .x:hover {
    background: var(--hl);
    color: var(--ink);
  }
  .note {
    font-size: var(--t-cap);
    color: var(--t2);
    padding: 4px 0;
  }
  .more {
    margin-top: 4px;
  }
  .readers {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .chip {
    font-size: var(--t-cap);
    padding: 2px 10px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  .ask {
    display: grid;
    gap: 6px;
  }
</style>
