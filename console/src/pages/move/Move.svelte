<script lang="ts">
  // A company's move from Microsoft 365 or Google Workspace (E-960): one
  // picture of what is still there and what is here, the one thing to do
  // now, and under it everyone who comes along. The API says where the move
  // stands and what is next; this page shows it and does it.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes } from "../../lib/change";
  import { Doing } from "../../lib/doing.svelte";
  import { mark } from "../../lib/logos";
  import { kindsOf, many, missingEntries, providerOf, reached, STOPS, type Give, type Provider, type Switchover } from "../../lib/switchover";
  import { dayIn, onDay as dated } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Passage from "../../ds/viz/Passage.svelte";
  import type { PageProps } from "../page";
  import Begin from "./Begin.svelte";
  import Connect from "./Connect.svelte";
  import Entries from "./Entries.svelte";
  import Who from "./Who.svelte";
  import { byWhom } from "../../lib/who";
  import Fence from "../../ds/page/Fence.svelte";

  let {}: PageProps = $props();

  let v = $state.raw<Switchover | null>(null);
  let company = $state("");
  let failed = $state<unknown>(null);
  const doing = new Doing();
  const m = $derived(v?.move);
  /** The last move is over, and they want another one. */
  let anew = $state(false);
  let sure = $state<"" | "switch" | "stop" | "finish">("");
  const p = $derived(m && providerOf(m.provider));

  async function load(from = api) {
    try {
      const [x, c] = await Promise.all([from.GET("/v0/switchover").then(must), company ? undefined : from.GET("/v0/company").then(must)]);
      if (!doing.busy) v = x;
      if (c) company = c.name;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // Close by while something happens that they watch.
  const near = $derived(!!m && ["connect", "look", "switch"].includes(m.stage) ? 3000 : m && m.stage !== "done" ? 6000 : 60_000);
  const reload = upToDate(load, { every: () => near });

  // Every step answers with the move as it is then.
  type Answer = { data?: Switchover; error?: unknown; response: Response };
  const act = (key: string, run: () => Promise<Answer>) =>
    doing.act(key, async () => {
      v = must(await run());
      sure = "";
      return "";
    });
  type Way = "code" | "link" | "key";
  const start = async (provider: Provider, way?: Way) => {
    if (await act("start", () => api.POST("/v0/switchover", { body: { provider, ...(way && { way }) } }))) anew = false;
  };
  const give = (body: Give) => act("give", () => api.PUT("/v0/switchover/access", { body }));
  const flip = (id: string, take: boolean) => act(id, () => api.PUT("/v0/switchover/people", { body: take ? { take: [id] } : { leave: [id] } }));
  const copy = () => act("copy", () => api.POST("/v0/switchover/copy"));
  const over = async () => (await act("switch", () => api.POST("/v0/switchover/switch"))) && moment.show("happy");
  const finish = () => act("finish", () => api.POST("/v0/switchover/finish"));
  const stop = () =>
    doing.act("stop", async () => {
      must(await api.DELETE("/v0/switchover"));
      sure = "";
      doing.said = {};
      v = must(await api.GET("/v0/switchover"));
      return "";
    });
  // Files need an app that keeps files; the one the platform names is one tap away.
  const install = (app: components["schemas"]["SwitchoverApp"]) =>
    doing.act("app", async () => {
      must(await api.POST("/v0/apps", { body: { catalog: app.name, reason: `for the files that come from ${m!.title}`, whenRoom: true } }));
      return m!.stage === "done" ? `${app.title} is on its way. Once it is there, start a new move: it brings the files.` : `${app.title} is on its way. The files follow by themselves once it is there.`;
    });

  const stop4 = $derived(m ? reached(m) : 0);
  const missing = $derived(m?.stage === "copy" && !!m.missing);
  /** It is over and something is still at the old place: first that, then the contract. */
  const rest = $derived(m?.stage === "done" && !m.stopped && !!m.next);
  const first = $derived(m ? missingEntries(m, "now") : []);
  const onDay = $derived(m?.records.filter((r) => r.when === "day") ?? []);
  const alone = $derived(m?.people.filter((x) => x.take && x.noInvite) ?? []);
  const dot = $derived(!m || m.stage === "connect" ? "none" : m.trouble || rest || (m.stage === "choose" && m.room?.fits === false) ? "warn" : "");
  const full = (t: string) => (/[.?!]$/.test(t) ? t : `${t}.`);
  const said = $derived(m && p ? `${m.title} on one side, ${company || "your cell"} on the other. ${kindsOf(m, v!.mail).map((k) => `${k.title}: ${k.note}`).join(". ")}. ${m.copying && m.percent ? `${m.percent} percent is here.` : ""}` : "");
  const busy = $derived(!!doing.busy);
  /** They want the entry at the domain ready before it is needed. */
  let early = $state(false);
  const chosen = $derived(m ? m.people.filter((x) => x.take).length + m.teams.filter((x) => x.take).length : 0);
</script>

{#snippet trouble(key: string, what: string)}{#if doing.tried[key]}<Failure error={doing.tried[key].error} doing={what} onretry={doing.tried[key].again} />{/if}{/snippet}

{#if failed && !v}
  <Head title="I could not read your move." dot="none" />
  <div class="dwrap dtop"><Failure error={failed} doing="loading the move" onretry={reload.run} /></div>
{:else if !v}
  <Waiting title="Looking where your company is" icon="cloud" />
{:else if !m || anew}
  <Begin found={v.found} mail={v.mail} {company} {busy} onstart={(x) => start(x)} />
  <div class="dwrap late">{@render trouble("start", "starting the move")}</div>
{:else}
  <Head title={full(m.says)} sub={m.what} {dot} />
  {#if m.stage !== "done"}
    <ol class="way" aria-label="The way of the move">
      {#each STOPS as s, i (s)}<li class:past={i < stop4} class:now={i === stop4} aria-current={i === stop4 ? "step" : undefined}><i></i><span>{s}</span></li>{/each}
    </ol>
  {/if}
  <div class="dgrid top">
    {#if m.trouble}<div class="wide1"><Failure error={new ApiError(m.trouble)} doing="the move from {m.title}" onretry={m.stage === "connect" ? () => start(m.provider) : undefined} /></div>{/if}

    {#if m.stage === "connect"}
      <Connect {m} {busy} onway={(w) => start(m.provider, w)} ongive={give} />
      {#each ["start", "give"] as k (k)}{#if doing.tried[k]}<div class="wide1">{@render trouble(k, `letting me in at ${m.title}`)}</div>{/if}{/each}
    {:else}
      <section class="dsec wide pic"><Fence>
        <Passage from={{ title: m.title, note: m.filesThere && (rest || m.stage === "trail") ? "the files are still there" : rest ? "some of it is still there" : m.stage === "done" && !m.stopped ? "no longer needed" : m.stage === "trail" ? "only late mail" : "everyone works there", marks: [{ title: m.title, mark: mark([p!.logo]) }] }} to={{ title: company || "Your cell", note: m.stage === "trail" || (m.stage === "done" && !m.stopped) ? "everyone works here" : m.copying && m.percent ? "is here already" : "yours" }} loads={m.stage === "look" ? kindsOf(m, v.mail).map((k) => ({ ...k, title: { people: "People", mail: "Mail", dates: "Calendars, contacts", files: "Files" }[k.key], note: "looking …", state: "rest" as const })) : kindsOf(m, v.mail)} percent={m.copying ? m.percent : undefined} done={m.stage === "done" && !m.stopped && !rest} label={said} />

        {#if m.stage === "choose"}
          <div class="go">
            <div class="act"><button class="b p big" disabled={busy || !chosen || m.room?.fits === false} onclick={copy}>{doing.busy === "copy" ? "Starting …" : "Start copying"}</button>{#if m.room?.fits === false}<a class="b big" href="/machines">Get more room</a>{/if}</div>
            <p class="small">{#if m.room}{m.room.fits ? `It needs about ${bytes(m.room.needs)}; ${bytes(m.room.free)} are free.` : ""}{/if} Nobody hears of it yet.</p>
          </div>
          {@render trouble("copy", "starting to copy")}
        {:else if m.stage === "copy" && m.here && m.proven}
          {#if sure === "switch"}
            <div class="ask">
              <b>Switch now? Then this happens:</b>
              <ol class="then"><li>I bring over what is new since a moment ago. That takes up to half an hour.</li><li>Everyone gets an invite in the mailbox they know, and works here from then on.</li>{#if onDay.length}<li>You change {onDay.length === 1 ? "one entry" : "a few entries"} at your domain, and new mail arrives here. Until then I bring it over.</li>{/if}</ol>
              {#if missing}<p class="small">What is still missing stays at {m.title}, and I go on bringing it over.</p>{:else if m.filesThere}<p class="small">The files stay at {m.title} for now. I bring them over once an app here keeps them.</p>{/if}
              <div class="act"><button class="b p" disabled={busy} onclick={over}>{doing.busy === "switch" ? "One moment …" : "Yes, switch now"}</button><button class="b" disabled={busy} onclick={() => (sure = "")}>Not yet</button></div>
            </div>
          {:else}
            <div class="go"><div class="act"><button class="b big" class:p={!missing} onclick={() => (sure = "switch")}>{missing ? "Switch anyway" : "Switch now"}</button></div>{#if !missing}<p class="small">You can also wait: everything stays up to date.</p>{/if}</div>
          {/if}
          {@render trouble("switch", "the switch")}
        {:else if m.stage === "trail" && m.next?.operation === "finishSwitchover" || m.arrives && m.stage === "trail"}
          {#if sure === "finish"}
            <div class="ask"><b>Finish the move now?</b><p class="small">Mail that still lands at {m.title} no longer comes over, and I take my access there away.{#if m.filesThere} The files stay there, so keep the contract until you have them.{/if}</p><div class="act"><button class="b p" disabled={busy} onclick={finish}>{doing.busy === "finish" ? "One moment …" : "Yes, finish it"}</button><button class="b" onclick={() => (sure = "")}>Not yet</button></div></div>
          {:else}
            <div class="go"><div class="act"><button class="b" class:p={m.next?.operation === "finishSwitchover"} onclick={() => (sure = "finish")}>Finish the move</button></div>{#if m.ends && m.arrives}<p class="small">You need not: it ends by itself {dated(m.ends)}.</p>{/if}</div>
          {/if}
          {@render trouble("finish", "finishing the move")}
        {/if}
      </Fence></section>

      {#if m.stage === "choose" && m.suggest && !doing.said.app}
        <Section icon="files" title="Files" statement="The files need an app that keeps them" caption="{m.suggest.title} does, and it shares them between people and teams. It takes a few minutes; you can go on meanwhile." wide>
          <div class="act"><button class="b p" disabled={busy} onclick={() => install(m.suggest!)}>{doing.busy === "app" ? "Starting …" : `Set up ${m.suggest.title}`}</button><a class="b" href="/catalog">See others</a></div>
          <p class="small">Without one, the files stay at {m.title}, and everything else comes along.</p>
          {@render trouble("app", `installing ${m.suggest.title}`)}
        </Section>
      {:else if (m.stage === "copy" || m.stage === "trail") && m.suggest && !doing.said.app}
        <Section icon="files" title="Files" statement="The files wait for an app that keeps them" caption="{m.suggest.title} does. They follow by themselves once it is there." wide>
          <div class="act"><button class="b p" disabled={busy} onclick={() => install(m.suggest!)}>{doing.busy === "app" ? "Starting …" : `Set up ${m.suggest.title}`}</button></div>
          {@render trouble("app", `installing ${m.suggest.title}`)}
        </Section>
      {/if}
      {#if doing.said.app && (!m.app || m.waitsFor)}<div class="wide1"><Notice>{doing.said.app}</Notice></div>{/if}

      {#if m.stage === "copy" && first.length && m.here && !missing}
        <Section icon="globe" title={m.domain ?? "Your domain"} statement="One entry at your domain, then you can switch" caption="It shows that {m.domain} is yours, so your mail is trusted from the first day, and it changes nothing else. It goes where your company pays for {m.domain}." wide><Entries {m} entries={first} later /></Section>
      {:else if m.stage === "trail" && onDay.length && !m.arrives}
        <Section icon="globe" title={m.domain ?? "Your domain"} statement="Send your mail here" caption="Change these where you manage {m.domain}. Nothing gets lost on the way: what still arrives at {m.title}, I bring over." wide need><Entries {m} entries={onDay} /></Section>
      {/if}

      {#if alone.length && m.switched}
        <Section icon="key" title="By hand" statement={alone.length === 1 ? `${alone[0]!.name} got no invite` : `${alone.length} people got no invite`} caption="There was no mailbox to send it to. Under Team you give {alone.length === 1 ? "this person" : "each of them"} a first password." wide><div class="act"><a class="b" href="/team">Open the team</a></div></Section>
      {/if}

      {#if m.stage === "done"}
        <Section icon="good" title="What now" statement={m.stopped ? "Everything is as it was" : rest ? "First what is still there, then the contract" : "Two things are left for you"} wide>
          {#if m.stopped}<p class="small">You can start again at any time. What is here already does not come twice.</p>
          {:else}
            <ol class="then">
              {#if rest && m.suggest}<li>Set up {m.suggest.title}: it keeps the files here. Then start a new move. It brings them over, and nothing comes twice.</li>
              {:else if rest}<li>Start a new move: it brings what is still at {m.title}, and nothing comes twice.</li>{/if}
              <li>Look at your contract with {m.title}, and end it when you are ready. Ask two or three people first whether they miss something.</li>
              {#if m.left}<li>Save your old invoices from there before the contract ends: you may need them for your taxes.</li>{:else}<li>Take away what I used there: I could not do it myself. {#if m.removeAt}<a class="lk" href={m.removeAt} target="_blank" rel="noopener noreferrer">Open the page at {m.provider === "google" ? "Google" : "Microsoft"}</a>{/if}</li>{/if}
            </ol>
          {/if}
          <div class="act">
            {#if rest && m.suggest && !doing.said.app}<button class="b p" disabled={busy} onclick={() => install(m.suggest!)}>{doing.busy === "app" ? "Starting …" : `Set up ${m.suggest.title}`}</button>{/if}
            <button class="b" class:p={rest && (!m.suggest || !!doing.said.app)} onclick={() => (anew = true)}>{m.stopped ? "Start again" : rest ? "Start a new move" : "Bring over another company"}</button>
          </div>
          {#if m.suggest}{@render trouble("app", `installing ${m.suggest.title}`)}{/if}
        </Section>
      {/if}

      {#if m.stage !== "look" && (m.people.length || m.teams.length)}
        <Section icon="team" title={m.stage === "choose" ? "Who comes along" : "Everyone"} statement={m.stage === "choose" ? `${many(chosen)} of ${many(m.people.length + m.teams.length)} come along` : m.stage === "done" ? "Who and what came along" : `${many(m.people.filter((x) => x.state === "here").length + m.teams.filter((x) => x.state === "here").length)} of ${many(chosen)} are here`} caption={m.stage === "choose" ? "I would take everyone who still works there. Turn off whoever should stay." : ""} wide>
          <Who {m} choose={m.stage === "choose"} busy={doing.busy} onflip={flip} />
          {#each [...m.people.map((x) => x.address), ...m.teams.map((x) => x.id)].filter((k) => doing.tried[k]) as k (k)}{@render trouble(k, "changing who comes along")}{/each}
        </Section>
      {/if}
      {#if m.stays.length && (m.stage === "choose" || m.stage === "copy")}
        <Section icon="info" title="Good to know" statement="What does not come along" caption="No move brings these. Better to know it now than to miss it later." wide>
          <ul class="stays">{#each m.stays as s}<li>{s}</li>{/each}</ul>
        </Section>
      {/if}
      <!-- What nobody needs today stands last and behind a press: it held people up who thought they had to (E-1338). -->
      {#if m.stage === "copy" && first.length && (!m.here || missing)}
        <Section icon="globe" title="For later" statement="Nothing to do at {m.domain} today" caption="Before you switch, your domain needs one entry. I remind you once everything is here." wide>
          {#if early}<Entries {m} entries={first} later />{:else}<button type="button" class="lk" onclick={() => (early = true)}>Get it ready now</button>{/if}
        </Section>
      {/if}
    {/if}

    {#if ["connect", "look", "choose", "copy"].includes(m.stage)}
      <div class="dlast">
        {#if sure === "stop"}
          <span>Stop the move? {m.copying ? "What is here stays here. " : ""}At {m.title} nothing changes, and I take my access away.</span>
          <span class="act"><button class="b" disabled={busy} onclick={stop}>{doing.busy === "stop" ? "Stopping …" : "Yes, stop it"}</button><button class="b" disabled={busy} onclick={() => (sure = "")}>Continue with it</button></span>
        {:else}<span>Started by {byWhom(m.by)}, {dayIn(m.started)}. You can close this page: it goes on by itself.</span><button type="button" class="lk" onclick={() => (sure = "stop")}>Stop the move</button>{/if}
        {@render trouble("stop", "stopping the move")}
      </div>
    {/if}
    {#if m.stage !== "connect"}<AskBand title="Is something not right?" placeholder="Where are Jana's old mails?" about="the move from {m.title}" suggest={m.stage === "choose" ? ["What do I tell my colleagues?", "How long will it take?"] : m.stage === "copy" ? ["When should we switch?", "What do I tell my colleagues?"] : ["A mail is missing", "What do I do with our old contract?"]} />{/if}
  </div>
{/if}

<style>
  .top {
    margin-top: var(--s5);
  }
  .late {
    margin-top: calc(-1 * (var(--s8) + 60px));
  }
  .wide1 {
    grid-column: 1 / -1;
  }
  .way {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 6px;
    margin: var(--s8) 0 0;
    padding: 0 var(--pad);
    list-style: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .way i {
    display: block;
    height: 3px;
    margin-bottom: 8px;
    border-radius: 2px;
    background: var(--hl3);
  }
  .way .past i {
    background: var(--ink);
  }
  .way .now i {
    background: linear-gradient(90deg, var(--g1, var(--ok)), var(--g2, var(--accent)));
  }
  .way .now {
    color: var(--ink);
    font-weight: 600;
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  /* With large text a long button wraps instead of leaving the page. */
  .act .b:not(.big) {
    height: auto;
    min-height: var(--h-m);
    padding-block: 6px;
    line-height: 1.2;
    white-space: normal;
  }
  .pic {
    padding: 12px;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding: var(--s4) var(--s2) var(--s2);
  }
  .small {
    margin: 0;
    font-size: var(--t-sm);
    text-wrap: pretty;
  }
  .small + .act,
  .then + .act {
    margin-top: var(--s4);
  }
  .ask .then + .act {
    margin-top: 0;
  }
  .act + .small {
    margin-top: var(--s3);
  }
  .go .small {
    margin: 0;
  }
  .ask {
    display: grid;
    gap: var(--s3);
    padding: var(--s5) var(--s2) var(--s2);
  }
  .ask > b {
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .then {
    display: grid;
    gap: 8px;
    margin: 0 0 var(--s2);
    padding-left: 20px;
    max-width: 68ch;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
  }
  .then li::marker {
    color: var(--mute);
    font-weight: 600;
  }
  .stays {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 var(--s8);
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
  }
  .stays li {
    padding: 12px 0;
  }
  .stays li {
    border-top: 1px solid var(--hl);
  }
  @media (max-width: 720px) {
    .way {
      padding: 0 var(--s4);
    }
  }
  @container sec (max-width: 640px) {
    .stays {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
