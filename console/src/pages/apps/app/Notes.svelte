<script lang="ts">
  // What the agent knows about an app (E-557, E-558), as the notes
  // themselves: what a person told it or it learned, what it promised to
  // look after and when, and what people here call the app. A free note
  // takes the next one; each is forgotten with one tap.
  import { slide } from "svelte/transition";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { basis } from "../../../lib/capabilities";
  import { word } from "../../../lib/soul";
  import { initials } from "../../../lib/team";
  import { plural } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { moves } from "../../../ds/alive";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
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
  let doing = $state("");
  async function run(name: string, what: () => Promise<unknown>) {
    if (busy) return;
    doing = name;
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
    run("keeping your note", async () => {
      must(await api.POST("/v0/notes", { body: { text: text.trim(), app: s.name } }));
      text = "";
    });
  const forget = (x: Note) =>
    run("forgetting the note", async () => {
      must(await api.DELETE("/v0/notes/{id}", { params: { path: { id: x.id } } }));
      gone = x;
    });
  const back = () =>
    run("bringing the note back", async () => {
      must(await api.POST("/v0/notes/{id}/restore", { params: { path: { id: gone!.id } } }));
      gone = null;
    });
  const due = (iso: string) => {
    const d = new Date(iso), clock = d.toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });
    return d.toDateString() === new Date().toDateString() ? `today ${clock}` : `${d.toLocaleDateString("en-GB", { weekday: "short", day: "numeric", month: "short" })}, ${clock}`;
  };
</script>

{#if s.admin}
  <Section icon="know" title="My notes" statement={n ? `I remember ${word(n)} ${n === 1 ? "thing" : "things"}` : `Nothing noted yet`}>
    {#snippet link()}{#if app.purpose}<button class="lk" onclick={() => s.show("purpose")}>What it is for ›</button>{/if}{/snippet}
    <div class="mz">
      {#each s.notes.slice(0, all ? undefined : 3) as x, i (x.id)}
        <div class="z" style:--j={i} transition:slide={{ duration: moves() ? 180 : 0 }}>
          <p>{x.text}</p>
          <span class="by">{#if x.writerKind === "person"}<span class="fa" title="{s.names[x.writer] ?? x.writer} told me" data-i={initials(s.names[x.writer] ?? x.writer)}></span>{:else}<span title="I learned it myself"><Mascot mood="neutral" size={22} /></span>{/if}<time datetime={x.createdAt}>{ago(x.createdAt)}</time></span>
          <button class="x" disabled={busy} aria-label="Forget: {x.text}" title="Forget it" onclick={() => forget(x)}><Icon name="x" size={12} /></button>
        </div>
      {/each}
      {#each kept as p, i (p.id)}
        <a class="z will" style:--j={s.notes.length + i} href="/agents/{encodeURIComponent(p.task)}">
          <p>{p.what || "Something I promised one person"}</p>
          <span class="by"><span class="clock"><Icon name="backup" size={16} /></span><time datetime={p.due}>{due(p.due)}</time></span>
        </a>
      {/each}
      <button type="button" class="z name" style:--j={4} onclick={() => s.show("usedFor")}>
        {#if app.usedFor}<b>{app.usedFor}</b>{:else}<p class="q">{s.purpose || "No name yet"}</p>{/if}
        <span class="by"><span class="clock"><Icon name="team" size={16} /></span>{app.usedFor ? "People call it that" : "What do people call it?"}</span>
      </button>
      <form class="z free" onsubmit={(e) => (e.preventDefault(), text.trim() && tell())}>
        <textarea bind:value={text} maxlength="500" rows="2" placeholder="Tell me something about {s.title} …" aria-label="Tell the agent something about {s.title}" autocomplete="off" onkeydown={(e) => e.key === "Enter" && !e.shiftKey && (e.preventDefault(), text.trim() && tell())}></textarea>
        <button class="b" class:p={!!text.trim()} disabled={busy || !text.trim()}>Note it</button>
      </form>
    </div>
    {#if s.notes.length > 3 && !all}<button class="lk more" onclick={() => (all = true)}>{plural(s.notes.length - 3, "more note")} ›</button>{/if}
    {#if gone}<p class="ax-note" role="status">Forgotten. <button class="lk" onclick={back}>Take it back</button></p>{/if}
    {#if failed}<Failure error={failed} {doing} />{/if}
    {#if !app.cutOff && app.knowledge}<div class="ax-pills"><button class="ax-pill" onclick={() => s.show("knowledge")}><Icon name="book" size={15} />{app.knowledge.off && app.knowledge.data ? "Bring it into Knowledge" : `In Knowledge${app.knowledge.off ? ": stays out" : ""}`}</button></div>{/if}
  </Section>
{:else if app.purpose}
  <Section icon="know" title="What it is for" statement={s.purpose || "Nobody said yet"}>
    {#snippet link()}<button class="lk" title={basis(app.purpose!)} onclick={() => s.show("purpose")}>How I know ›</button>{/snippet}
    {#if app.purpose.capabilities.length}
      <ul class="jobs">{#each app.purpose.capabilities as j (j.capability)}<li><Icon name="check" size={12} />{j.title}</li>{/each}</ul>
    {/if}
  </Section>
{/if}

<style>
  /* Notes lie side by side, a corner turned up. */
  .mz {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 170px), 1fr));
    gap: 8px;
  }
  .z {
    --fold: 16px;
    position: relative;
    display: grid;
    grid-template-rows: 1fr auto;
    gap: 14px;
    min-width: 0;
    min-height: 124px;
    padding: 14px 14px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    clip-path: polygon(0 0, 100% 0, 100% calc(100% - var(--fold)), calc(100% - var(--fold)) 100%, 0 100%);
    animation: popin 0.4s calc(0.15s + var(--j, 0) * 60ms) var(--ease) both;
    transition: background var(--d1) var(--ease);
  }
  .z:not(.free)::after {
    content: "";
    position: absolute;
    right: 0;
    bottom: 0;
    width: var(--fold);
    height: var(--fold);
    border-radius: 5px 0 0;
    background: var(--hl3);
  }
  .z:is(a, button):hover {
    background: var(--tint2);
  }
  p {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .z:has(.x) > p {
    padding-right: 20px;
  }
  .z > b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
    overflow-wrap: anywhere;
  }
  .q {
    font-size: var(--t-lead);
    color: var(--mute);
  }
  .by {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 24px;
    padding-right: 12px;
    font-size: var(--t-cap);
    line-height: 1.3;
    color: var(--mute);
  }
  .by > span {
    display: grid;
    place-items: center;
    flex: none;
  }
  .fa {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .will .clock {
    color: var(--ink);
  }
  .x {
    position: absolute;
    top: 6px;
    right: 6px;
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    padding: 0;
    border-radius: 50%;
    background: none;
    color: var(--mute);
  }
  .x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  .free {
    clip-path: none;
    background: none;
    box-shadow: inset 0 0 0 1px var(--edge);
    justify-items: start;
  }
  .free:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  textarea {
    width: 100%;
    min-width: 0;
    padding: 0;
    border: 0;
    outline: 0;
    resize: none;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .more {
    margin-top: 10px;
    font-size: var(--t-sm);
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
</style>
