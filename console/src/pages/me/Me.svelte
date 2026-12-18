<script lang="ts">
  // Settings (E-552, E-554 to E-558, E-577): the agents adapt to the person.
  // How they talk to them, what they remember, when and where they reach
  // them, whom they bring in when stuck; then what is the person's own, how
  // the console looks and the cell they work in. For everyone signed in;
  // what only admins may do shows only to them.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { prefs, type Preferences } from "../../lib/prefs.svelte";
  import { Word } from "../../lib/soul";
  import type { Task } from "../../lib/task";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { parts } from "../backups/shared";
  import type { PageProps } from "../page";
  import AppKeys from "./AppKeys.svelte";
  import CellFacts from "./CellFacts.svelte";
  import CellNotes from "./CellNotes.svelte";
  import Channels from "./Channels.svelte";
  import HowTalk from "./HowTalk.svelte";
  import Learn from "./Learn.svelte";
  import { learning } from "./learning.svelte";
  import Looks from "./Looks.svelte";
  import Memory from "./Memory.svelte";
  import Promises from "./Promises.svelte";
  import Quiet from "./Quiet.svelte";
  import Reach from "./Reach.svelte";
  import Stuck from "./Stuck.svelte";
  import Support from "./Support.svelte";
  import Yours from "./Yours.svelte";

  type S = components["schemas"];
  type Note = S["Note"];

  let { role, admin, me, plan, cell, onsignout }: PageProps & { onsignout: () => void } = $props();
  const oversees = $derived(admin || role === "auditor");

  // Each of the person's own parts fails on its own, in its section: the
  // account and signing out stay reachable whatever the platform answers.
  type Data = { notes?: Note[]; promises?: S["Promise"][]; cell?: Note[]; offers?: S["LearningOffer"][]; users?: S["User"][]; hosting?: S["Hosting"]; channels?: S["Channel"][]; company?: S["Company"]; support?: S["SupportAccount"][]; lost: { prefs?: unknown; notes?: unknown; promises?: unknown } };
  let d = $state<Data | null>(null);
  let missed = $state<string[]>([]);
  // What the person chose, saved on every change; shown at once.
  let draft = $state<Preferences | null>(null);

  function got<T>(r: PromiseSettledResult<T>): T | undefined {
    return r.status === "fulfilled" ? r.value : undefined;
  }
  function why(r: PromiseSettledResult<unknown>): unknown {
    return r.status === "rejected" ? r.reason : undefined;
  }
  async function load() {
    const [p, notes, promises] = await Promise.allSettled([prefs.load(), api.GET("/v0/me/notes").then(must), api.GET("/v0/me/promises").then(must)]);
    const r = await parts({
      cell: admin ? api.GET("/v0/notes").then(must) : undefined,
      offers: admin ? learning.load() : undefined,
      users: oversees ? api.GET("/v0/users").then(must) : undefined,
      channels: admin ? api.GET("/v0/channels").then(must) : undefined,
      support: oversees ? api.GET("/v0/support").then(must) : undefined,
      company: role !== "none" ? api.GET("/v0/company").then(must) : undefined,
      // Admins and auditors get the plan from the frame; viewers and managers ask.
      hosting: !oversees && role !== "none" ? api.GET("/v0/hosting").then(must) : undefined,
    });
    const mine = got(p);
    if (mine) draft ??= { length: mine.length, words: mine.words, quietFrom: mine.quietFrom, quietUntil: mine.quietUntil, emergency: mine.emergency };
    d = { notes: got(notes), promises: got(promises), ...r.got, lost: { prefs: why(p), notes: why(notes), promises: why(promises) } };
    missed = r.missed;
  }
  $effect(() => {
    load();
  });

  const mine = $derived(prefs.mine);
  const self = $derived(d?.users?.find((u) => u.username === me.username));
  const host = $derived(plan ?? d?.hosting?.plan);

  // Saving: the newest choice wins; a failure says so and tries the same again.
  // Its receipt or its failure shows in the card that was changed.
  type Card = "talk" | "quiet" | "reach";
  const cardOf = (c: Partial<Preferences>): Card => ("emergency" in c ? "reach" : "quietFrom" in c || "quietUntil" in c ? "quiet" : "talk");
  let result = $state<{ card: Card; saved?: boolean; failed?: unknown; again: () => void } | null>(null);
  const of = (card: Card) => (result?.card === card ? result : null);
  async function put(change: Partial<Preferences>) {
    if (!draft) return;
    draft = { ...draft, ...change };
    if (change.words) prefs.tech = change.words === "technical";
    await prefs.save(draft);
  }
  async function save(change: Partial<Preferences>) {
    const card = cardOf(change), again = () => save(change);
    result = null;
    try {
      await put(change);
      result = { card, saved: true, again };
    } catch (failed) {
      result = { card, failed, again };
    }
  }
  // A note that is new or changed, in its list.
  function putNote(n: Note) {
    if (!d) return;
    const own = n.scope.kind === "person", list = (own ? d.notes : d.cell) ?? [];
    const next = list.some((x) => x.id === n.id) ? list.map((x) => (x.id === n.id ? n : x)) : [...list, n];
    if (own) d.notes = next;
    else d.cell = next;
  }

  // What the agent proposes (E-577): a way for warnings to get through, a
  // second person to turn to, evenings left alone.
  const others = $derived((d?.users ?? []).filter((u) => u.active && !u.machine && u.groups.includes("cell-admins") && u.username !== me.username));
  const offers = $derived.by((): (Offer | false)[] => {
    if (!d || !mine || !draft) return [];
    const { quietFrom, quietUntil } = draft;
    return [
      mine.warned && !mine.mail && !!d.channels && { key: `reach/${d.channels.length}`, say: d.channels.length ? "I cannot write you a mail." : "If something breaks, I cannot reach you.", why: d.channels.length ? "Your account has no mail address. Warnings reach you only where a channel does." : "Your account has no mail address, and the cell has no other way to warn you.", yes: "Add my mail address", href: `/team/${encodeURIComponent(me.username)}` },
      mine.warned && !!mine.mail && d.channels?.length === 0 && { key: "second-way", say: "If mail is down, nobody hears me.", why: "A chat, a push service or an incident tool as a second way gets a warning through when mail cannot.", yes: "Add a second way", open: () => (sheet = "channels") },
      admin && !!d.users && !others.length && { key: "second-admin", say: "When you are away, nobody can decide.", why: "You are the only admin. A second one can answer me, let you back in and take over when you are on holiday.", yes: "Give someone admin rights", href: "/team" },
      !!mine.warned && quietFrom === quietUntil && {
        key: "quiet",
        say: "Shall I leave your evenings alone?",
        why: "From 18:00 until 08:00 I would keep what can wait for the morning. An emergency still comes through.",
        yes: "Yes, quiet evenings",
        run: async () => {
          await put({ quietFrom: 18, quietUntil: 8 });
          return { said: "Done. What can wait is ready for you at 08:00.", undo: () => put({ quietFrom, quietUntil }) };
        },
      },
    ];
  });

  // One click deeper: where warnings go, letting support in, every note of the cell.
  let sheet = $state<"" | "channels" | "support" | "notes">("");
  let memory = $state<{ tasks: Task[]; apps: S["App"][] } | null>(null);
  let memoryFailed = $state<unknown>(null);
  async function openNotes() {
    sheet = "notes";
    memoryFailed = null;
    try {
      const [tasks, apps] = await Promise.all([api.GET("/v0/tasks").then(must), api.GET("/v0/apps").then(must)]);
      memory = { tasks, apps };
    } catch (e) {
      memoryFailed = e;
    }
  }
  const appTitle = (app: string) => memory?.apps.find((a) => a.name === app)?.title || app;

  const ROLE: Record<string, string> = {
    admin: "You run the cell and may change everything in it.",
    manager: "You decide on updates, restarts and restores of your departments' apps.",
    auditor: "You read the whole cell and its record, and change nothing.",
    viewer: "You see how the cell is doing, and change nothing.",
  };
  const forbidden = (e: unknown) => e instanceof ApiError && e.problem.code === "forbidden";
</script>

{#if !d}
  <Head title="Looking at your settings …" />
{:else}
  <Head title="I adapt to you." sub="How I talk to you, when I get in touch and what I remember. All of it is yours to set.">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>
  <div class="dwrap of"><Offers {offers} about="Settings" /></div>

  <div class="dh"><span class="ct"><Icon name="chat" /><span>How I talk to you</span></span></div>
  <div class="dwrap"><HowTalk {draft} lost={d.lost.prefs} result={of("talk")} {save} onretry={load} /></div>

  <div class="dh"><span class="ct"><Icon name="know" /><span>What I remember</span></span>{#if admin}<button class="lk" onclick={openNotes}>Every note of the cell ›</button>{/if}</div>
  <div class="dwrap"><Memory notes={d.notes} cell={d.cell} lost={d.lost.notes} {admin} username={me.username} put={putNote} onretry={load} /></div>

  <div class="dh"><span class="ct"><Icon name="bell" /><span>When and where I reach you</span></span></div>
  <div class="dgrid mid">
    <Quiet {draft} {mine} lost={d.lost.prefs} result={of("quiet")} {save} onretry={load} />
    {#if admin && mine && draft}<Reach {draft} {mine} channels={d.channels} username={me.username} result={of("reach")} {save} onopen={() => (sheet = "channels")} />{/if}
    <Stuck users={d.users} {host} username={me.username} {admin} {oversees} onsupport={() => (sheet = "support")} />
    <Promises promises={d.promises} lost={d.lost.promises} {admin} onchange={(list) => d && (d.promises = list)} onretry={load} />
    {#if admin && learning.offers?.length}
      {@const n = learning.waiting.length}
      <Section icon="ai" title="Learned from you" wide statement={n ? `${Word(n)} ${n === 1 ? "thing" : "things"} I noticed` : "Nothing new right now"} caption="I never change by myself what I may do alone. I suggest it, you decide, and it can be taken back.">
        <div class="lrns">{#each learning.offers as o (o.agent + o.kind)}<Learn offer={o} />{/each}</div>
      </Section>
    {/if}
  </div>

  <div class="dh"><span class="ct"><Icon name="user" /><span>What is yours</span></span></div>
  <div class="dgrid">
    <Yours />
    <AppKeys />
    <Looks />
    {#if role !== "none"}<CellFacts company={d.company?.name} domain={cell} zone={mine?.timeZone} {host} support={d.support} {admin} {oversees} onsupport={() => (sheet = "support")} />{/if}
    <section class="dsec wide you">
      <span class="face">{(self?.name || me.username).split(/[\s.@_-]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2)}</span>
      <div><b>{self?.name || me.username}</b><span>{ROLE[role] ?? "You use the company's apps and share what you know."}</span></div>
      <button type="button" class="b" onclick={onsignout}><Icon name="out" size={14} />Sign out</button>
    </section>
  </div>
{/if}

{#if sheet === "channels"}
  <Sheet title="Where warnings go" icon="bell" wide onclose={() => ((sheet = ""), load())}><Channels {admin} /></Sheet>
{:else if sheet === "support"}
  <Sheet title="Support from outside" icon="team" wide onclose={() => ((sheet = ""), load())}><Support {admin} /></Sheet>
{:else if sheet === "notes"}
  <Sheet title="Every note of the cell" icon="know" wide onclose={() => (sheet = "")}>
    {#if memoryFailed && !forbidden(memoryFailed)}<Failure error={memoryFailed} doing="reading the notes" onretry={openNotes} />
    {:else if memory}<CellNotes tasks={memory.tasks} apps={memory.apps} title={appTitle} />
    {:else}<p class="small">Reading the notes …</p>{/if}
  </Sheet>
{/if}

<style>
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .missed .lk,
  .dh .lk {
    border: 0;
    padding: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .of {
    margin-top: var(--s5);
  }
  .of:not(:has(*)) {
    display: none;
  }
  .mid {
    padding-bottom: 0;
  }
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lrns {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
    gap: 8px;
  }
  .you {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--s4);
  }
  .you > div {
    flex: 1 1 200px;
    display: grid;
    gap: 2px;
  }
  .you b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .you div span {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .you .b {
    gap: 8px;
  }
  .face {
    width: 56px;
    height: 56px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-lead);
    font-weight: 600;
  }
</style>
