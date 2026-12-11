<script lang="ts">
  // One entry of the knowledge with what belongs to it (E-466, E-468): its
  // text, the way to its source, the entries linked with it and why, and
  // what one can do from here: go on, connect, take a wrong link apart. Ops
  // answers about running the cell, so what an app wrote has no ask box
  // (E-478). Shown beside the cloud and in the list's drawer.
  import type { Snippet } from "svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { newest, STALE } from "../lib/newest";
  import { opens, plural, readable } from "../lib/text";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import GuideText from "../lib/ui/GuideText.svelte";
  import Prose from "../lib/ui/Prose.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Composer from "./Composer.svelte";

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

  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));
  let entry = $state<Entry | null>(null);
  let failed = $state("");
  let busy = $state(false);
  let actFailed = $state("");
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
      failed = "";
    } catch (e) {
      entry = null;
      failed = msg(e);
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
    if (id !== was) [was, undo, all, confirming, whole, actFailed, offers, joined] = [id, null, false, false, false, "", [], ""];
    read(id);
  });

  async function act(run: () => Promise<unknown>) {
    busy = true;
    actFailed = "";
    try {
      await run();
      return true;
    } catch (e) {
      actFailed = msg(e);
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
  const who = (e: Entry) => (e.mine ? "You" : guide ? "The platform" : e.owner.startsWith("app:") ? title(e.owner.slice(4)) : e.owner);
  const reader = (r: string, names?: Record<string, string>) => (r === "*" ? "Everyone" : (names?.[r] ?? r.replace(/^(group|user):/, "")));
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

  // With the keyboard the focus moves on to the entry that opened: from the
  // link that is gone, or from the list. The search keeps it.
  const land = (node: HTMLElement) => {
    const now = document.activeElement;
    if (now === document.body || now?.matches(".hits button:focus-visible")) node.focus({ preventScroll: true });
  };
</script>

{#if back}
  <button class="back" onclick={back.go}><Icon name="right" size={13} stroke={2} /><span>Back to {back.title}</span></button>
{/if}
{#if failed}
  <p class="fail" role="alert">This entry cannot be read: {failed}</p>
{:else if !entry}
  <p class="quiet">Reading</p>
{:else}
  <article>
    <header>
      <p class="from">{@render mark(entry.app, entry.kind, 22)}{from}</p>
      {#key entry.id}<h2 tabindex="-1" use:land>{entry.title.replace(/^Guide: /, "")}</h2>{/key}
      <p class="quiet">{guide ? "Comes with this release; nobody changes it." : `${who(entry)}, ${ago(entry.updatedAt)}`}{#if entry.reviewBy}; <span class:due>{due ? "review due since" : "review by"} {entry.reviewBy}</span>{/if}</p>
      <!-- Who found it here goes on in its app: the way there comes before its text. -->
      {#if entry.externalId && !guide && opens(entry.ref)}<a class="go" href={opens(entry.ref)} target="_blank" rel="noreferrer"><Icon name="external" size={14} />Open in {title(entry.app ?? "")}</a>{/if}
    </header>
    {#if entry.body && guide}
      <!-- A page of the guide is long: what it is about, and the rest on a press, so its links stay in reach. -->
      <p class="body">{entry.body.split("\n\n", 1)[0]}</p>
      {#if whole}<GuideText body={entry.body.slice(entry.body.indexOf("\n\n") + 2)} compact />{/if}
    {:else if text}<div class="said"><Prose text={whole ? text : start} /></div>
    {:else if entry.body}<p class="body">{entry.body}</p>{/if}
    <div class="acts">
      {#if guide}
        {#if !whole}<Button kind="outline" onclick={() => (whole = true)}>Read it here</Button>{/if}
        <a class="go" href="/guide/{entry.externalId}"><Icon name="book" size={14} />Open in the guide</a>
      {:else if !whole && start !== text}<Button kind="outline" onclick={() => (whole = true)}>Read all of it</Button>
      {:else if opens(entry.ref)}
        {#if !entry.externalId}<a class="go" href={opens(entry.ref)} target="_blank" rel="noreferrer"><Icon name="external" size={14} />Open the link</a>{/if}
      {:else if entry.ref}<code>{entry.ref}</code>{/if}
      {#if entry.mine}
        <Button kind="outline" disabled={busy} onclick={() => onedit(entry!)}>Change</Button>
        {#if confirming}
          <Button kind="warn" disabled={busy} onclick={remove}>Yes, delete for good</Button>
          <Button kind="plain" onclick={() => (confirming = false)}>Cancel</Button>
        {:else}
          <Button kind="plain" disabled={busy} onclick={() => (confirming = true)}>Delete</Button>
        {/if}
      {/if}
    </div>
    {#if actFailed}<p class="fail" role="alert">{actFailed}</p>{/if}

    <section aria-label="What belongs to it">
      <div class="head">
        <h3>{links.length ? `${plural(links.length + (entry.moreLinks ?? 0), "entry belongs", "entries belong")} to it` : "Nothing is linked with it yet"}</h3>
        <button class="text" onclick={() => onconnect(entry!)}><Icon name="plus" size={13} stroke={2} />Connect</button>
      </div>
      {#if undo}
        <p class="undo" role="status"><span>{undo.title} does not belong here any more, for everyone.</span><button class="text" disabled={busy} onclick={() => putBack(undo!)}>Undo</button></p>
      {/if}
      <ul>
        {#each shown as l (l.id)}
          <li>
            <button class="link" onclick={() => onopen(l.id)}>
              {@render mark(l.app, l.kind, 28)}
              <span><strong>{l.title.replace(/^Guide: /, "")}</strong><small>{l.why.join(". ")}</small></span>
            </button>
            <button class="cut" disabled={busy} title="Does not belong here" aria-label="{l.title} does not belong here" onclick={() => apart(l)}><Icon name="x" size={13} stroke={2} /></button>
          </li>
        {/each}
      </ul>
      {#if shown.length < links.length}<button class="text" onclick={() => (all = true)}>Show {links.length - FEW} more</button>
      {:else if entry.moreLinks}<p class="quiet">And {entry.moreLinks} more.</p>{/if}
      {#if joined}<p class="undo" role="status">{joined} belongs here now, for everyone who reads both.</p>{/if}
    </section>
    {#if offers.length}
      <section class="offers" aria-labelledby="h-offers">
        <div class="head"><h3 id="h-offers">May belong to this</h3><span class="quiet">About the same, not linked yet</span></div>
        <ul>
          {#each offers as l (l.id)}
            <li>
              <button class="link" onclick={() => onopen(l.id)}>
                {@render mark(l.app, l.kind, 28)}
                <span><strong>{l.title.replace(/^Guide: /, "")}</strong><small>{l.app ? title(l.app) : l.kind === "guide" ? "Platform guide" : "Shared by people"}, {ago(l.updatedAt)}</small></span>
              </button>
              <button class="join" disabled={busy} aria-label="Connect {l.title}" onclick={() => join(l)}><Icon name="plus" size={13} stroke={2} />Connect</button>
              <button class="cut" disabled={busy} title="Does not belong here" aria-label="{l.title} does not belong here" onclick={() => notThis(l)}><Icon name="x" size={13} stroke={2} /></button>
            </li>
          {/each}
        </ul>
      </section>
    {/if}

    <p class="readers"><span class="quiet">Read by</span>{#if !entry.readers.length}<Tag>Only you</Tag>{/if}{#if entry.readers.includes("check")}<Tag>Who may read it in {title(entry.app ?? "")}</Tag>{:else}{#each entry.readers as r (r)}<Tag>{reader(r, entry.names)}</Tag>{/each}{/if}</p>
    {#if admin && (!entry.externalId || guide)}
      {#key entry.id}
        <!-- Only the id goes to the agent: a title is another person's text, which it may not get (E-227). -->
        <div class="ask">
          <Composer
            big={false}
            app={entry.app && appAsks(entry.app) ? entry.app : undefined}
            context={{ label: entry.title.replace(/^Guide: /, ""), note: `Asked from the console about entry ${entry.id} of the context index: read it and the entries linked with it. If it is not there for you, say that you may not read it.` }}
          />
          {#if !entry.mine && !guide}<p class="quiet limit">Ops reads this entry only if you or an admin wrote it. If not, say here what matters.</p>{/if}
        </div>
      {/key}
    {/if}
  </article>
{/if}

<style>
  article {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 18px;
  }
  header {
    display: grid;
    gap: 6px;
  }
  h2 {
    outline: 0;
    margin: 0;
    font-size: 22px;
    font-weight: 550;
    line-height: 1.2;
    letter-spacing: -0.02em;
    overflow-wrap: anywhere;
    text-wrap: balance;
  }
  p {
    margin: 0;
  }
  .from {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--color-text);
    font-size: 12.5px;
    font-weight: 500;
  }
  .quiet {
    color: var(--color-muted);
    font-size: 12.5px;
  }
  .limit {
    margin-top: 10px;
  }
  .due {
    color: var(--color-warn-text);
    font-weight: 600;
  }
  .body {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    line-height: 1.6;
  }
  .said {
    overflow-wrap: anywhere;
    line-height: 1.6;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .acts:empty {
    display: none;
  }
  .go {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    height: 34px;
    padding: 0 14px;
    border-radius: var(--radius-control);
    background: var(--color-ink);
    color: var(--color-on-ink);
    font-size: 13px;
    font-weight: 550;
  }
  header .go {
    justify-self: start;
    margin-top: 6px;
  }
  .acts code {
    overflow-wrap: anywhere;
  }
  .head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 12px;
    padding-top: 16px;
    border-top: 1px solid var(--color-hairline);
  }
  h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 550;
  }
  .text {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 4px 0;
    border: 0;
    background: none;
    color: var(--color-text);
    font-size: 13px;
    font-weight: 550;
  }
  .text:hover {
    color: var(--color-ink);
  }
  .text:empty {
    display: none;
  }
  ul {
    margin: 8px -10px 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    border-radius: var(--radius-control);
  }
  li:hover,
  li:focus-within {
    background: var(--color-hover);
  }
  .link {
    flex: 1;
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 8px 10px;
    border: 0;
    border-radius: inherit;
    background: none;
    text-align: left;
  }
  .link span {
    display: grid;
    min-width: 0;
  }
  .link strong {
    font-weight: 500;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .link small {
    color: var(--color-muted);
    font-size: 12px;
  }
  .join {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-chip);
    background: var(--color-surface);
    color: var(--color-ink);
    font-size: 12.5px;
    font-weight: 550;
  }
  .join:hover {
    border-color: var(--color-ink);
  }
  .join + .cut {
    margin-left: 2px;
  }
  .cut {
    flex: none;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    margin-right: 6px;
    border: 0;
    border-radius: var(--radius-chip);
    background: none;
    color: var(--color-muted);
    opacity: 0;
  }
  li:hover .cut,
  .cut:focus-visible {
    opacity: 1;
  }
  .cut:hover {
    color: var(--color-ink);
    background: var(--color-tile);
  }
  @media (hover: none) {
    .cut {
      opacity: 1;
    }
  }
  .undo {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: 10px;
    padding: 6px 12px;
    border-radius: var(--radius-control);
    background: var(--color-tile);
    font-size: 13px;
  }
  .readers {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .back {
    display: flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    margin: 0 0 12px -4px;
    padding: 4px;
    border: 0;
    background: none;
    color: var(--color-text);
    font-size: 12.5px;
    font-weight: 500;
  }
  .back :global(svg) {
    flex: none;
    transform: rotate(180deg);
  }
  .back span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .back:hover {
    color: var(--color-ink);
  }
</style>
