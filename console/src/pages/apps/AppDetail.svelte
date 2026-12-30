<script lang="ts">
  // One app (E-552, E-578): how it stands in a sentence, what waits for the
  // person, a bar with what people come to do, then what runs now, who uses
  // it and what is backed up (E-1340). Everything one looks up or sets now
  // and then is a row with how it stands (About) and opens one click deeper
  // (Sheets). Pausing and removing stand last. The state and every action
  // are in page.svelte.ts, the rules for the layout in docs/ui-rules.md.
  import { untrack } from "svelte";
  import { misfits } from "../../lib/adapted";
  import { deciders, ended, headline } from "../../lib/change";
  import { mb } from "../../lib/container";
  import { isUp, startsAgain } from "../../lib/home";
  import { itemPath } from "../../lib/route";
  import { ask } from "../../shell/ask.svelte";
  import { ago } from "../../lib/time";
  import { lower } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import { holdsAll } from "@cell/ui/holds";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import { dots } from "../../shell/dots.svelte";
  import type { PageProps } from "../page";
  import About from "./app/About.svelte";
  import Adapted from "./app/Adapted.svelte";
  import Cut from "./app/Cut.svelte";
  import Data from "./app/Data.svelte";
  import Deeds from "./app/Deeds.svelte";
  import End from "./app/End.svelte";
  import Inside from "./app/Inside.svelte";
  import { AppPage } from "./app/page.svelte";
  import People from "./app/People.svelte";
  import Sheets from "./app/Sheets.svelte";
  import SignIn from "./app/SignIn.svelte";
  import Version from "./app/Version.svelte";
  import Waits from "./app/Waits.svelte";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Built from "./app/Built.svelte";

  let props: PageProps & { name: string } = $props();
  const s = untrack(() => new AppPage(props));
  const app = $derived(s.app);
  const t = $derived(s.title);

  // It only raises the area's mark: Your apps sets it from every app.
  $effect(() => {
    if (s.dot === "bad") dots.set("/apps", "bad");
    else if (s.waiting.length && dots.get("/apps") !== "bad") dots.set("/apps", "wait");
    else if (s.working && !dots.get("/apps")) dots.set("/apps", "warn");
  });

  const asks = $derived.by(() => {
    if (!app) return "";
    if (app.cutOff) return `What could ${t} have read before it was disconnected?`;
    if (s.certWait && !s.certCalm) return `Why does ${t} get no certificate?`;
    if (startsAgain(app)) return `Why is ${t} starting again?`;
    if (!s.certCalm && !s.paused && (s.wrong.length || !isUp(app))) return `Why does ${t} fail?`;
    if (app.adapted && misfits(app.adapted.state)) return `Do our changes to ${t} still fit the new version?`;
    return `${t} is slow today`;
  });

  // What I would do here, each by a rule from what the cell measured.
  const offers = $derived<(Offer | false)[]>(
    !app || !s.admin || app.cutOff || app.owner || app.copyOf || app.firstSignIn.pending || s.paused || !s.up || s.updating
      ? []
      : [
          s.use?.signedIn === 0 && s.pausable && !s.pauseAsked && Date.now() - Date.parse(s.use.installedAt ?? "") > 30 * 864e5 && {
            key: `app/${s.name}/unused`,
            say: `Nobody used ${t} in 30 days.`,
            why: `Paused, it keeps everything${s.use.memory ? ` and frees about ${mb(s.use.memory)} of memory` : ""}.`,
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
  <div class="dwrap dtop"><Failure error={s.failed} doing="loading the app {s.name}" onretry={() => s.load()} /></div>
{:else if !app}
  <Waiting title="Looking at {s.name}" />
{:else}
  <Head title={s.sentence} sub={s.sub} acting={s.acting} dot={s.dot} about={t} hold="app/{s.name}/head" ready={s.whole} />
  {#if s.missed.length || s.missedSlow.length}<p class="missed">I could not read everything just now. <button class="lk" onclick={() => (s.reload.run(), s.slow())}>Try again</button></p>{/if}

  <Deeds {s} />
  <Waits {s} {asks} />
  {#if app.cutOff}
    <div class="dwrap dtop">
      <section class="dsec" class:need={s.admin}><Fence>
        {#if s.admin}<Cut {app} title={t} check={app.malware} sensed={s.sensed} source={s.source} cut={s.cut} returning={s.returning} backups={!!app.lastBackup} offered={s.newer} onupdate={() => s.show("update")} onkeys={() => s.show("keys")} onbackups={() => s.show("backups")} onnavigate={s.onnavigate} onchange={s.reload.run} />
        {:else}<p class="ax-says">{s.cut?.approval.by === "policy:sensor" ? "The platform saw it do something no app does for its work" : s.cut?.approval.by === "policy:malware" ? "The platform found a malicious package in it" : "An admin decided to keep it apart"} and took it off the network. Its data is untouched; an admin decides when it comes back.</p>{/if}
      </Fence></section>
    </div>
  {/if}
  {#if app.firstSignIn.pending && (s.admin || s.mine) && app.url && !app.cutOff}
    <div class="dwrap dtop"><section class="dsec need"><Fence><SignIn {s} /></Fence></section></div>
  {/if}

  <div class="dgrid first" {@attach holdsAll(`app/${s.name}`, s.whole)}>
    <Offers {offers} about={t} />
    <section class="dsec wide"><Fence>
      <div class="how"><h2>How it is built</h2>{#if s.sees && !phone.current}<button class="lk" onclick={() => s.show("wiring")}>Everything it works with ›</button>{/if}</div>
      <Built {s} bare={phone.current} />
    </Fence></section>
    {#if app.adapted}<Adapted {app} read={s.adaptation} admin={s.admin} me={s.me} onnavigate={s.onnavigate} onchange={s.reload.run} />{/if}
    {#if s.theirs.length || (!s.admin && s.wrong.length) || (s.wish && !s.mine && !s.onlineAsked)}
      <section class="dsec wide slim"><Fence>
        {#if s.theirs.length}<Row icon="todo" title={s.theirs.length === 1 ? `${s.short(s.theirs[0]!)} waits for a decision` : `${s.theirs.length} changes wait for a decision`} note="For {deciders(s.theirs)}" href={s.theirs.length === 1 ? `/changes/${encodeURIComponent(s.theirs[0]!.name)}` : "/changes"} />{/if}
        {#if !s.admin && s.wrong.length}<Row icon="warn" title="Your admins see this too" note={s.wrong.length > 1 ? `${s.wrong.length} things are not right with it` : "You need to do nothing"} />{/if}
        {#if s.wish && !s.mine && !s.onlineAsked}<Row icon="globe" title="Looked for {s.wish.hosts[0]}{s.wish.hosts.length > 1 ? ` and ${s.wish.hosts.length - 1} more` : ''} on the internet" note="Closed for it; its owner decides" />{/if}
      </Fence></section>
    {/if}

    <Version {s} />
    <!-- Without an AI, the way to one already stands above, beside what is wrong. -->
    {#if ask.brain || !app.trouble}<AskBand title="Something wrong with {t}?" placeholder="What did you notice?" about={t} suggest={[`Who uses ${t}?`, asks, `What did you do with ${t} last night?`]} />{/if}
    <!-- Nobody opens a database on its own: its picture says which apps do. -->
    {#if !s.block}<People {s} />{/if}
    <Data {s} />
    <About {s} />
    {#if (s.admin || s.mine) && app.phase !== "Removing"}<End {s} />{/if}
    <Inside {s} />
    {#if s.recent}<Last text="{headline(s.recent, t)}, {lower(ended(s.recent).label)}, {ago(s.recent.createdAt)}" label={t} changes={s.changes} title={() => t} admin={s.admin} onundone={s.reload.run} />{/if}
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
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .how {
    display: flex;
    justify-content: space-between;
    gap: var(--s3);
  }
  .how .lk {
    align-self: start;
    font-size: var(--t-sm);
  }
  .dgrid.first {
    margin-top: var(--s6);
  }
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
