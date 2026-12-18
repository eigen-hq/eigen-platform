<script lang="ts">
  // One app (E-552, E-578): how it stands in a sentence, what waits for the
  // person, one picture of the app and what belongs to it, then a question
  // per card: who uses it, how to get there, its version, its data, what
  // protects it, what the agent knows, and what when nobody needs it. The
  // settings behind each open one click deeper (Sheets), what runs inside
  // only for technicians. The state and every action are in page.svelte.ts.
  import { untrack } from "svelte";
  import { misfits } from "../../lib/adapted";
  import { deciders, ended, headline } from "../../lib/change";
  import { mb } from "../../lib/container";
  import { isUp } from "../../lib/home";
  import { itemPath } from "../../lib/route";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import { dots } from "../../shell/dots.svelte";
  import type { PageProps } from "../page";
  import "./app.css";
  import Adapted from "./app/Adapted.svelte";
  import Cut from "./app/Cut.svelte";
  import Data from "./app/Data.svelte";
  import End from "./app/End.svelte";
  import Inside from "./app/Inside.svelte";
  import Notes from "./app/Notes.svelte";
  import { AppPage } from "./app/page.svelte";
  import People from "./app/People.svelte";
  import Picture from "./app/Picture.svelte";
  import Protect from "./app/Protect.svelte";
  import Sheets from "./app/Sheets.svelte";
  import SignIn from "./app/SignIn.svelte";
  import Version from "./app/Version.svelte";
  import Waits from "./app/Waits.svelte";
  import Ways from "./app/Ways.svelte";

  let props: PageProps & { name: string } = $props();
  const s = untrack(() => new AppPage(props));
  const app = $derived(s.app);
  const t = $derived(s.title);

  // It only raises the area's mark: Your apps sets it from every app.
  $effect(() => {
    if (s.dot === "bad" || s.waiting.length) dots.set("/apps", "bad");
    else if (s.working && !dots.get("/apps")) dots.set("/apps", "warn");
  });

  const asks = $derived.by(() => {
    if (!app) return "";
    if (app.cutOff) return `What could ${t} have read before it was cut off?`;
    if (s.certWait && !s.certCalm) return `Why does ${t} get no certificate?`;
    if (!s.certCalm && !s.paused && (s.trouble.length || !isUp(app))) return `Why does ${t} fail?`;
    if (app.adapted && misfits(app.adapted.state)) return `Do our changes to ${t} still fit the new version?`;
    return `${t} is slow today`;
  });

  // What I would do here, each by a rule from what the cell measured.
  const offers = $derived<(Offer | false)[]>(
    !app || !s.admin || app.cutOff || app.owner || app.copyOf || app.firstSignIn.pending || s.paused || !s.up || s.updating
      ? []
      : [
          s.backups !== null && !s.backups.length && {
            key: `app/${s.name}/backup`,
            say: `${t} has no backup yet.`,
            why: "Tonight it gets its first one. Until then, a mistake in it cannot be taken back. I can make one right now.",
            yes: "Back it up now",
            run: async () => {
              await s.startBackup();
              await s.reload.run();
              return { said: `I am backing up ${t}. You can go on working in it.` };
            },
          },
          !!s.week?.limit && s.week.peak > 0.9 * s.week.limit && {
            key: `app/${s.name}/memory/${s.runs}`,
            say: `${t} is close to its memory limit.`,
            why: `It used ${mb(s.week.peak)} of ${mb(s.week.limit)} this week. Past the limit it stops and starts again. Ops looks at why, and proposes more if it needs it.`,
            yes: "Look into it",
            run: async () => ({ said: "Ops is looking into it.", href: itemPath("/agents", (await s.diagnosis()).name), label: "Follow Ops" }),
          },
          s.use?.signedIn === 0 && s.pausable && !s.pauseAsked && Date.now() - Date.parse(s.use.installedAt ?? "") > 30 * 864e5 && {
            key: `app/${s.name}/unused`,
            say: `Nobody used ${t} in 30 days.`,
            why: `Paused, it keeps its data and settings${s.use.memory ? ` and frees about ${mb(s.use.memory)} of memory` : ""}. Whoever misses it has it back in a minute.`,
            yes: "Pause it",
            run: async () => ({ said: await s.pauseIt(true), undo: () => s.pauseIt(false) }),
          },
        ],
  );
</script>

{#if s.gone}
  <Head title="There is no app named {s.name}." sub="It may have just been removed." />
  <div class="dwrap dtop"><a class="lk" href="/apps">All your apps ›</a></div>
{:else if s.failed && !app}
  <Head title="I could not read {s.name}." />
  <div class="dwrap dtop"><Failure error={s.failed} doing="reading the app {s.name}" onretry={s.load} /></div>
{:else if !app}
  <Head title="Looking at {s.name} …" />
{:else}
  <Head title={s.sentence} sub={s.sub} acting={s.acting} dot={s.dot} about={t} />
  {#if s.missed.length || s.missedSlow.length}<p class="missed">I could not read everything just now ({[...s.missed, ...s.missedSlow].join(", ")}). <button class="lk" onclick={() => (s.reload.run(), s.slow())}>Try again</button></p>{/if}

  <Waits {s} {asks} />
  {#if app.cutOff}
    <div class="dwrap dtop">
      <section class="dsec" class:need={s.admin}>
        {#if s.admin}<Cut {app} title={t} check={app.malware} sensed={s.sensed} source={s.source} cut={s.cut} returning={s.returning} backups={!!app.lastBackup} offered={s.newer} onupdate={() => s.show("update")} onkeys={() => s.show("keys")} onbackups={() => s.show("backups")} onnavigate={s.onnavigate} onchange={s.reload.run} />
        {:else}<p class="ax-says">{s.cut?.approval.by === "policy:sensor" ? "The platform saw it do something no app does for its work" : s.cut?.approval.by === "policy:malware" ? "The platform found a malicious package in it" : "An admin decided to keep it apart"} and took it off the network. Its data is untouched; an admin decides when it comes back.</p>{/if}
      </section>
    </div>
  {/if}
  {#if app.firstSignIn.pending && (s.admin || s.mine) && app.url && !app.cutOff}
    <div class="dwrap dtop"><section class="dsec need"><SignIn {app} title={t} onsetup={s.finishSetup} /></section></div>
  {/if}

  <div class="dwrap dtop"><Picture {s} /></div>
  <div class="dgrid">
    <Offers {offers} about={t} />
    <AskBand title="Something wrong with {t}?" sub="Say it the way you noticed it. I look, and tell you what I found." placeholder="What did you notice?" about={t} suggest={[`Who uses ${t}?`, asks, `What did you do with ${t} last night?`]} />
    {#if app.adapted}<Adapted {app} admin={s.admin} me={s.me} onnavigate={s.onnavigate} onchange={s.reload.run} />{/if}
    {#if s.theirs.length || (!s.admin && s.wrong.length) || (s.wish && !s.mine && !s.onlineAsked)}
      <section class="dsec wide slim">
        {#if s.theirs.length}<Row icon="todo" title={s.theirs.length === 1 ? `${s.short(s.theirs[0]!)} waits for a decision` : `${s.theirs.length} changes wait for a decision`} note="For {deciders(s.theirs)}" href={s.theirs.length === 1 ? `/changes/${encodeURIComponent(s.theirs[0]!.name)}` : "/changes"} />{/if}
        {#if !s.admin && s.wrong.length}<Row icon="warn" title="Your admins see this too" note={s.wrong.length > 1 ? `${s.wrong.length} things are not right with it` : "You need to do nothing"} />{/if}
        {#if s.wish && !s.mine && !s.onlineAsked}<Row icon="globe" title="Looked for {s.wish.hosts[0]}{s.wish.hosts.length > 1 ? ` and ${s.wish.hosts.length - 1} more` : ''} on the internet" note="The internet is closed for it. Its owner decides whether it may reach it." />{/if}
      </section>
    {/if}

    <!-- Nobody opens a database on its own: the picture says which apps do. -->
    {#if !s.block}<People {s} />{/if}
    {#if !s.block || app.ports.length}<Ways {s} />{/if}
    <Version {s} />
    <Data {s} />
    <Protect {s} wide={!s.admin && !app.purpose} />
    <Notes {s} />
    {#if (s.admin || s.mine) && app.phase !== "Removing"}<End {s} />{/if}
    <Inside {s} />
    {#if s.recent}<Last text="Last here: {headline(s.recent, t)}, {ended(s.recent).label.toLowerCase()}, {ago(s.recent.createdAt)}" label={t} did={s.changes} />{/if}
  </div>

  <Sheets {s} />

  {#if s.note}
    {@const n = s.note}
    <p class="toast" class:bad={n.bad} role={n.bad ? "alert" : "status"}>
      <span>{n.text}{#if n.task} <a class="lk" href={itemPath("/agents", n.task)}>Follow Ops ›</a>{/if}</span>
      <button class="x" aria-label="Close" onclick={() => (s.note = null)}><Icon name="x" size={12} /></button>
    </p>
  {/if}
{/if}

<style>
  .missed {
    margin: var(--s3) var(--pad) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .slim {
    padding-top: var(--s3);
    padding-bottom: var(--s3);
  }
  /* What became of the last action, wherever on the page it started. */
  .toast {
    position: fixed;
    z-index: 60;
    bottom: var(--s6);
    left: calc(var(--nav-w) + (100vw - var(--nav-w)) / 2);
    translate: -50% 0;
    max-width: min(560px, calc(100vw - 2 * var(--s4)));
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0;
    padding: 10px 12px 10px 16px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    box-shadow: var(--shadow-sm);
    animation: rise 0.3s var(--ease) both;
  }
  .toast.bad {
    background: var(--bad);
    color: var(--white);
  }
  .toast .lk {
    color: inherit;
    text-decoration: underline;
  }
  .x {
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
    display: grid;
    place-items: center;
    padding: 4px;
  }
  @media (max-width: 720px) {
    .toast {
      left: 50%;
    }
  }
</style>
