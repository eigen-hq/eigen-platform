<script lang="ts">
  // Settings (E-552, E-554 to E-558, E-577): the agents adapt to the person.
  // How they talk to them, what they remember, when and where they reach
  // them, whom they bring in when stuck; then what is the person's own, how
  // the console looks and the cell they work in. For everyone signed in;
  // what only admins may do shows only to them.
  import { fullName } from "../../lib/api/auth";
  import { api, isForbidden, must } from "../../lib/api/client";
  import { speak } from "../../lib/languages";
  import { upToDate } from "../../lib/visit.svelte";
  import { atMailbox, setMailAddress, type MailAddress as Mail } from "../../lib/mailaddress";
  import type { components } from "../../lib/api/schema";
  import { prefs, type Preferences } from "../../lib/prefs.svelte";
  import { Word } from "../../lib/soul";
  import type { Task } from "../../lib/task";
  import { initials } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import { plural } from "../../lib/text";
  import More from "../../ds/page/More.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { parts } from "../../lib/api/parts";
  import type { PageProps } from "../page";
  import AppKeys from "./AppKeys.svelte";
  import CellFacts from "./CellFacts.svelte";
  import Companies from "./Companies.svelte";
  import CellNotes from "./CellNotes.svelte";
  import Channels from "./Channels.svelte";
  import HowTalk from "./HowTalk.svelte";
  import Learn from "./Learn.svelte";
  import { learning } from "./learning.svelte";
  import Looks from "./Looks.svelte";
  import MailAddress from "./MailAddress.svelte";
  import Memory from "./Memory.svelte";
  import Morning from "./Morning.svelte";
  import MyData from "./MyData.svelte";
  import TellBreach from "../security/TellBreach.svelte";
  import MySessions from "./MySessions.svelte";
  import MySignIn from "./MySignIn.svelte";
  import { withNote, type Note } from "./notes";
  import Promises from "./Promises.svelte";
  import Quiet from "./Quiet.svelte";
  import Reach from "./Reach.svelte";
  import Stuck from "./Stuck.svelte";
  import Support from "./Support.svelte";
  import Folded from "../../ds/page/Folded.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];

  let { role, admin, me, plan, cell, onsignout }: PageProps & { onsignout: () => void } = $props();
  const oversees = $derived(admin || role === "auditor");

  // Each of the person's own parts fails on its own, in its section: the
  // account and signing out stay reachable whatever the platform answers.
  type Data = { mail?: Mail; notices?: S["MyNotices"]; notes?: Note[]; promises?: S["Promise"][]; cell?: Note[]; offers?: S["LearningOffer"][]; users?: S["User"][]; hosting?: S["Hosting"]; channels?: S["Channel"][]; company?: S["Company"]; support?: S["SupportAccount"][]; lost: { prefs?: unknown; mail?: unknown; notices?: unknown; notes?: unknown; promises?: unknown } };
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
  async function load(from = api) {
    // Everything starts at once.
    const asked = parts({
      cell: admin ? from.GET("/v0/notes").then(must) : undefined,
      offers: admin ? learning.load() : undefined,
      users: oversees ? from.GET("/v0/users").then(must) : undefined,
      channels: admin ? from.GET("/v0/channels").then(must) : undefined,
      support: oversees ? from.GET("/v0/support").then(must) : undefined,
      company: role !== "none" ? from.GET("/v0/company").then(must) : undefined,
      // Admins and auditors get the plan from the frame; viewers and managers ask.
      hosting: !oversees && role !== "none" ? from.GET("/v0/hosting").then(must) : undefined,
    });
    const [p, mail, notices, notes, promises] = await Promise.allSettled([prefs.load(), from.GET("/v0/me/mail-address").then(must), from.GET("/v0/me/notices").then(must), from.GET("/v0/me/notes").then(must), from.GET("/v0/me/promises").then(must)]);
    const r = await asked;
    const mine = got(p);
    if (mine) draft ??= { length: mine.length, words: mine.words, language: mine.language, quietFrom: mine.quietFrom, quietUntil: mine.quietUntil, emergency: mine.emergency, morning: mine.morning };
    d = { mail: got(mail), notices: got(notices), notes: got(notes), promises: got(promises), ...r.got, lost: { prefs: why(p), mail: why(mail), notices: why(notices), notes: why(notes), promises: why(promises) } };
    missed = r.missed;
  }
  upToDate(load);

  const mine = $derived(prefs.mine);
  const self = $derived(d?.users?.find((u) => u.username === me.username));
  const name = $derived(self?.name || fullName() || me.username);
  const host = $derived(plan ?? d?.hosting?.plan);

  // Saving: the newest choice wins; a failure says so and tries the same again.
  // Its receipt or its failure shows in the card that was changed.
  type Card = "talk" | "quiet" | "reach" | "morning";
  const cardOf = (c: Partial<Preferences>): Card => ("emergency" in c ? "reach" : "morning" in c ? "morning" : "quietFrom" in c || "quietUntil" in c ? "quiet" : "talk");
  let result = $state<{ card: Card; saved?: boolean; failed?: unknown; again: () => void } | null>(null);
  const of = (card: Card) => (result?.card === card ? result : null);
  async function put(change: Partial<Preferences>) {
    if (!draft) return;
    draft = { ...draft, ...change };
    if (change.words) prefs.tech = change.words === "technical";
    await prefs.save(draft);
    if (change.language) await speak(change.language);
    if ("quietFrom" in change && d) d.notices = await api.GET("/v0/me/notices").then(must).catch(() => d?.notices); // the morning starts after them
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
    if (n.scope.kind === "person") d.notes = withNote(d.notes ?? [], n);
    else d.cell = withNote(d.cell ?? [], n);
  }

  // What the agent proposes (E-577): a way for warnings to get through, a
  // second person to turn to, evenings left alone.
  const others = $derived((d?.users ?? []).filter((u) => u.active && !u.machine && u.groups.includes("cell-admins") && u.username !== me.username));
  const offers = $derived.by((): (Offer | false)[] => {
    if (!d || !mine || !draft) return [];
    const { quietFrom, quietUntil } = draft;
    const { mail } = d;
    return [
      !!mail?.mailbox && !!mail.address && !atMailbox(mail) && {
        key: `mailbox/${mail.address}`,
        say: `I still write to ${mail.address}.`,
        ask: "Mail still goes to an address outside, although I have a mailbox here.",
        why: `You have a mailbox here. I would write to ${mail.mailbox} and forget the other one.`,
        yes: "Use my mailbox",
        run: async () => {
          const before = mail.address;
          took(await setMailAddress(mail.mailbox!));
          return { said: `Done. I write to ${mail.mailbox} from now on.`, undo: async () => took(await setMailAddress(before)) };
        },
      },
      mine.warned && !!mail && !mail.address && !!d.channels && { key: `reach/${d.channels.length}`, say: d.channels.length ? "I cannot write you a mail." : "If something breaks, I cannot reach you.", why: "Your account has no mail address.", yes: "Add my mail address", open: () => (sheet = "mail") },
      mine.warned && !!mail?.address && d.channels?.length === 0 && { key: "second-way", say: "If mail is down, nobody hears me.", why: "A chat or a push service gets through.", yes: "Add a second way", open: () => (sheet = "channels") },
      admin && !!d.users && !others.length && { key: "second-admin", say: "When you are away, nobody can decide.", why: "You are the only admin.", yes: "Give someone admin rights", href: "/team" },
      !!mine.warned && quietFrom === quietUntil && {
        key: "quiet",
        say: "I would leave your evenings alone.",
        why: "From 18:00 until 08:00. Emergencies still ring.",
        yes: "Yes, quiet evenings",
        run: async () => {
          await put({ quietFrom: 18, quietUntil: 8 });
          return { said: "Done. The rest waits until 08:00.", undo: () => put({ quietFrom, quietUntil }) };
        },
      },
    ];
  });

  // Where their mail goes changed: the card, the warnings and the offer follow.
  function took(mail: Mail) {
    if (d) d.mail = mail;
    api.GET("/v0/me/notices").then(must).then((n) => d && (d.notices = n)).catch((e: unknown) => console.error("how I tell you what waits did not load again", e));
    prefs.load().catch((e: unknown) => console.error("the preferences did not load again", e));
  }

  // One click deeper: where their mail and the warnings go, letting support in, every note of the cell.
  let sheet = $state<"" | "mail" | "channels" | "support" | "notes">("");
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
    admin: "Admin, may change everything",
    manager: "Manager, decides for your departments",
    auditor: "Auditor, reads everything",
    viewer: "Viewer, sees how it goes",
  };

  const hour = (h: number) => `${String(h).padStart(2, "0")}:00`;
  // Their computers, once devices are switched on (E-623); who oversees all has the Devices page.
  let devices = $state(false);
  $effect(() => {
    if (!oversees) api.GET("/v0/me/devices").then((r) => (devices = !!r.data?.enabled || !!r.data?.devices.length), () => {});
  });
</script>

{#snippet quietPart()}
  {#if d}
    <Quiet {draft} {mine} lost={d.lost.prefs} result={of("quiet")} {save} onretry={() => load()} />
  {/if}
{/snippet}
{#snippet reachPart()}
  {#if d}
    {#if mine && draft && d.mail}<Reach {draft} {mine} {admin} mail={d.mail} channels={d.channels} result={of("reach")} {save} onopen={() => (sheet = "channels")} onmail={() => (sheet = "mail")} />
    {:else if d.lost.mail}<Section icon="bell" title="Where I reach you" statement="Your mail address did not load"><Failure error={d.lost.mail} doing="reading where your mail goes" onretry={() => load()} /></Section>{/if}
  {/if}
{/snippet}
{#snippet morningPart()}
  {#if d}
    <Morning {draft} notices={d.notices} lost={d.lost.notices ?? d.lost.prefs} result={of("morning")} {save} onmail={() => (sheet = "mail")} onretry={() => load()} />
  {/if}
{/snippet}
{#snippet stuckPart()}
  {#if d}
    <Stuck users={d.users} {host} username={me.username} {admin} {oversees} onsupport={() => (sheet = "support")} />
  {/if}
{/snippet}
{#snippet memoryPart()}
  {#if d}
    <Memory notes={d.notes} cell={d.cell} lost={d.lost.notes} {admin} username={me.username} put={putNote} onretry={() => load()} />
  {/if}
{/snippet}
{#snippet learnedPart()}
  {#if admin && learning.offers?.length}
    {@const n = learning.waiting.length}
    <Section icon="ai" title="Learned from you" statement={n ? `${Word(n)} ${n === 1 ? "thing" : "things"} I noticed` : "Nothing new right now"}>
      <div class="lrns">{#each learning.offers as o (o.agent + o.kind)}<Learn offer={o} />{/each}</div>
    </Section>
  {/if}
{/snippet}
{#snippet promisedPart()}
  {#if d}
    <Promises wide={!(admin && learning.offers?.length)} promises={d.promises} lost={d.lost.promises} {admin} onchange={(list) => d && (d.promises = list)} onretry={() => load()} />
  {/if}
{/snippet}
{#snippet signInPart()}
  <MySignIn />
{/snippet}
{#snippet sessionsPart()}
  <MySessions />
{/snippet}
{#snippet lookPart()}
  <Looks />
{/snippet}
{#snippet companiesPart()}
  <Companies />
{/snippet}
{#snippet keysPart()}
  <AppKeys wide />
{/snippet}
{#snippet dataPart()}
  <MyData />
{/snippet}
{#snippet wrongPart()}
  <Section icon="shield" title="When something went wrong" statement="Say so right away" caption="A mail to the wrong address, a lost stick, a link you should not have clicked. The first hours count."><TellBreach /></Section>
{/snippet}
{#snippet factsPart()}
  {#if d}
    {#if role !== "none"}<CellFacts company={d.company?.name} domain={cell} zone={mine?.timeZone} {host} support={d.support} {admin} {oversees} onsupport={() => (sheet = "support")} />{/if}
  {/if}
{/snippet}

{#if !d}
  <Waiting title="Looking at your settings" />
{:else}
  <Head title="I adapt to you.">
    {#if missed.length}<p class="missed">I could not read everything just now. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
  </Head>
  <div class="dgrid lead">
    <Offers {offers} about="Settings" />
    <section class="dsec wide you"><Fence>
      <span class="face" data-i={initials(name)}></span>
      <div><b>{name}</b><span>{ROLE[role] ?? "Uses the company's apps"}</span></div>
      <button type="button" class="b" onclick={onsignout}><Icon name="out" size={14} />Sign out</button>
    </Fence></section>
  </div>

  {#if !phone.current}<div class="dh"><span class="ct"><Icon name="chat" /><h2>How I talk to you</h2></span></div>{/if}
  <div class="dwrap talk"><Folded icon="chat" title="How I talk to you" is="how much, which words, which language" wide><HowTalk {draft} lost={d.lost.prefs} result={of("talk")} {save} onretry={() => load()} /></Folded></div>

  <div class="dgrid">
    <More
      named
      title="When and where I reach you"
      wide
      lines={[
        { key: "quiet", icon: "moon", name: "Quiet hours", is: !draft ? "could not be read" : draft.quietFrom === draft.quietUntil ? "none" : `${hour(draft.quietFrom)} to ${hour(draft.quietUntil)}`, body: quietPart },
        ((!!mine && !!draft && !!d.mail) || !!d.lost.mail) && { key: "reach", icon: "bell", name: "Where I reach you", is: d.lost.mail ? "could not be read" : [d.mail?.address, d.channels?.length && plural(d.channels.length, "channel")].filter(Boolean).join(", ") || "only in here", tone: mine?.warned && !d.mail?.address && !d.channels?.length ? "bad" : undefined, body: reachPart },
        { key: "morning", icon: "sun", name: "In the morning", is: !draft ? "could not be read" : draft.morning === "off" ? "off" : "what waits for you", body: morningPart },
        { key: "stuck", icon: "team", name: "When I get stuck", is: "who I bring in", body: stuckPart },
      ]}
    />
    <More
      named
      title="What I know"
      wide
      lines={[
        { key: "memory", icon: "know", name: "What I remember", is: d.notes ? plural([...d.notes, ...(d.cell ?? []).filter((n) => n.scope.kind === "cell" && n.kind !== "fact")].filter((n) => !n.retiredAt).length, "note") : "could not be read", body: memoryPart, wide: true },
        admin && !!learning.offers?.length && { key: "learned", icon: "ai", name: "Learned from you", is: learning.waiting.length ? `${learning.waiting.length} new` : "nothing new", tone: learning.waiting.length ? "warn" : undefined, body: learnedPart },
        { key: "promised", icon: "todo", name: "Promised", is: d.promises ? `${d.promises.filter((p) => p.state === "open").length || "none"} open` : "could not be read", body: promisedPart },
        admin && { key: "every-note", icon: "files", name: "Every note of the cell", is: "", go: openNotes },
      ]}
    />
    <More
      named
      title="Your account"
      wide
      lines={[
        { key: "password", icon: "key", name: "Password and phone", is: "", body: signInPart },
        { key: "signed-in", icon: "desktop", name: "Where you are signed in", is: "", body: sessionsPart },
        { key: "look", icon: "palette", name: "Appearance", is: "", body: lookPart, wide: true },
        { key: "companies", icon: "home", name: "Your companies", is: "", body: companiesPart, wide: true },
        { key: "keys", icon: "login", name: "Apps the agents use for you", is: "", body: keysPart, wide: true },
        { key: "data", icon: "files", name: "What is stored about you", is: "", body: dataPart },
      ]}
    />
    <More
      named
      title="Also yours"
      wide
      lines={[
        { key: "assistant", icon: "spark", name: "Your assistant", is: "", href: "/assistant" },
        { key: "own", icon: "apps", name: "Your own apps", is: "", href: "/own" },
        devices && { key: "computers", icon: "desktop", name: "Your computers", is: "", href: "/devices" },
        { key: "guide", icon: "book", name: "Help and guide", is: "", href: "/guide" },
        { key: "wrong", icon: "warn", name: "When something went wrong", is: "", body: wrongPart },
        role !== "none" && { key: "work", icon: "server", name: "Where you work", is: d.company?.name ?? "", body: factsPart, wide: true },
      ]}
    />
  </div>
{/if}

{#if sheet === "mail" && d?.mail}
  <Sheet title="Where I write you" icon="mail" wide about="Where the platform mails me" onclose={() => (sheet = "")}><MailAddress v={d.mail} {admin} warned={!!mine?.warned} channels={d.channels?.length ?? 0} onchange={took} /></Sheet>
{:else if sheet === "channels"}
  <Sheet title="Where warnings go" icon="bell" wide onclose={() => ((sheet = ""), load())}><Channels {admin} mail={d?.mail?.address} onmail={() => (sheet = "mail")} /></Sheet>
{:else if sheet === "support"}
  <Sheet title="Support from outside" icon="team" wide onclose={() => ((sheet = ""), load())}><Support {admin} /></Sheet>
{:else if sheet === "notes"}
  <Sheet title="Every note of the cell" icon="know" wide onclose={() => (sheet = "")}>
    {#if memoryFailed && !isForbidden(memoryFailed)}<Failure error={memoryFailed} doing="reading the notes" onretry={openNotes} />
    {:else if memory}<CellNotes tasks={memory.tasks} apps={memory.apps} title={appTitle} username={me.username} />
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
  @media (max-width: 720px) {
    .talk {
      margin-top: var(--s3);
    }
  }
</style>
