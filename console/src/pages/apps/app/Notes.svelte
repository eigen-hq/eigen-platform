<script lang="ts">
  // What the agent knows about an app (E-557, E-558): the notes it keeps,
  // what it promised to look after, what people here call the app and what
  // it is for. A note is told in a line and forgotten with one tap.
  import { slide } from "svelte/transition";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { basis } from "../../../lib/capabilities";
  import { Word, word } from "../../../lib/soul";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { moves } from "../../../ds/alive";
  import Icon from "../../../ds/Icon.svelte";
  import Mascot from "../../../ds/Mascot.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Section from "../../../ds/page/Section.svelte";
  import type { AppPage } from "./page.svelte";

  type Note = components["schemas"]["Note"];
  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  // A promise is made in a task; the tasks of this app say which are about it.
  const kept = $derived(s.promises.filter((p) => p.state === "open" && s.tasks.some((t) => t.name === p.task && t.app === s.name)).sort((x, y) => x.due.localeCompare(y.due)));
  const n = $derived(s.notes.length + kept.length);
  let text = $state("");
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let gone = $state<Note | null>(null);
  let all = $state(false);
  async function run(what: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      await what();
      await s.readNotes();
    } catch (e) {
      failed = e;
    }
    busy = false;
  }
  const tell = () =>
    run(async () => {
      must(await api.POST("/v0/notes", { body: { text: text.trim(), app: s.name } }));
      text = "";
    });
  const forget = (x: Note) =>
    run(async () => {
      must(await api.DELETE("/v0/notes/{id}", { params: { path: { id: x.id } } }));
      gone = x;
    });
  const back = () =>
    run(async () => {
      must(await api.POST("/v0/notes/{id}/restore", { params: { path: { id: gone!.id } } }));
      gone = null;
    });
  const due = (iso: string) => {
    const d = new Date(iso), clock = d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
    return d.toDateString() === new Date().toDateString() ? `today ${clock}` : `${d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" })}, ${clock}`;
  };
</script>

{#if s.admin}
  <Section icon="know" title="My notes" statement={n ? `${Word(n)} ${n === 1 ? "thing stands" : "things stand"} here` : `Nothing noted yet`} caption="What you told me about {s.title}, what I learned, and what I promised.">
    {#snippet link()}{#if app.purpose}<button class="lk" onclick={() => s.show("purpose")}>What it is for ›</button>{/if}{/snippet}
    <div class="mz">
      {#each s.notes.slice(0, all ? undefined : 3) as x (x.id)}
        <div class="z" transition:slide={{ duration: moves() ? 180 : 0 }}>
          <span><b>{x.text}</b><small>{x.writerKind === "person" ? `told by ${s.names[x.writer] ?? x.writer}` : "learned by myself"}, {ago(x.createdAt)}</small></span>
          <button class="x" disabled={busy} aria-label="Forget: {x.text}" title="Forget it" onclick={() => forget(x)}><Icon name="x" size={12} /></button>
        </div>
      {:else}
        {#if !kept.length}<div class="e"><Mascot mood="neutral" size={28} ring /><span>Tell me what I should know about {s.title}: what you call it, who looks after it, when it must not stand still.</span></div>{/if}
      {/each}
      {#if s.notes.length > 3 && !all}<button class="lk more" onclick={() => (all = true)}>{plural(s.notes.length - 3, "more note")} ›</button>{/if}
    </div>
    {#if gone}<p class="ax-note" role="status">Forgotten. <button class="lk" onclick={back}>Take it back</button></p>{/if}
    <form onsubmit={(e) => (e.preventDefault(), text.trim() && tell())}>
      <input bind:value={text} maxlength="500" placeholder="Tell me something about {s.title} …" aria-label="Tell the agent something about {s.title}" autocomplete="off" />
      <button class="b p" disabled={busy || !text.trim()}>Note it</button>
    </form>
    {#if failed}<Failure error={failed} doing="keeping your note" />{/if}
    {#each kept as p (p.id)}
      <Row title={p.what || "Something I promised one person"} note="promised, so I do it by myself" href="/agents/{encodeURIComponent(p.task)}">
        {#snippet lead()}<span class="pr"></span>{/snippet}
        {#snippet trail()}<time datetime={p.due}>{due(p.due)}</time>{/snippet}
      </Row>
    {/each}
    <Row icon="tools" title="Its short name" note={app.usedFor ? `People see it as "${app.usedFor}"` : s.purpose ? `Not named: people see "${s.purpose}"` : "Not named yet"}>{#snippet trail()}<button class="lk" onclick={() => s.show("usedFor")}>{app.usedFor ? "Change" : "Name it"} ›</button>{/snippet}</Row>
    {#if !app.cutOff && app.knowledge}<Row icon="book" title="In Knowledge" note={app.knowledge.off ? "Its content stays out of Knowledge" : "What people write in it is found in Knowledge"}>{#snippet trail()}<button class="lk" onclick={() => s.show("knowledge")}>Open ›</button>{/snippet}</Row>{/if}
  </Section>
{:else if app.purpose}
  <Section icon="know" title="What it is for" statement={s.purpose || "Nobody said yet"} caption={basis(app.purpose)}>
    {#if app.purpose.capabilities.length}
      <ul class="jobs">{#each app.purpose.capabilities as j (j.capability)}<li><Icon name="check" size={12} />{j.title}</li>{/each}</ul>
      <p class="small">It does {word(app.purpose.capabilities.length)} {app.purpose.capabilities.length === 1 ? "job" : "jobs"}. <button class="lk" onclick={() => s.show("purpose")}>How I know ›</button></p>
    {/if}
  </Section>
{/if}

<style>
  .mz {
    display: grid;
    gap: 6px;
  }
  .z {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: 12px;
    padding: 14px 12px 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .z span {
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .z b {
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .z small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .x {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    flex: none;
    padding: 0;
    border-radius: 50%;
    background: none;
    color: var(--mute);
  }
  .x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  .e {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    padding: 16px;
    border-radius: var(--r-md);
    border: 1px dashed var(--hl3);
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
  }
  .more {
    justify-self: start;
    font-size: var(--t-sm);
  }
  form {
    display: flex;
    gap: 6px;
    margin: 10px 0 8px;
    padding: 4px 4px 4px 14px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  form:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: none;
    font-size: var(--t-sm);
  }
  .pr {
    justify-self: center;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    border: 2px solid var(--ink);
  }
  .jobs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .jobs li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: var(--h-s);
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .jobs :global(svg) {
    color: var(--ok);
  }
  .small {
    margin-top: 12px;
  }
</style>
