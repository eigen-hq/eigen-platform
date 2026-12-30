<script lang="ts">
  // One install (E-186, E-410): one sentence on where it stands, the app on
  // its way from station to station, and the one thing that waits for the
  // person as a question with its answers. Under it the packer's
  // conversation while it prepares; what is inside opens with the technical
  // details, down to every variable and file.
  import { tick, untrack } from "svelte";
  import { page as projectPage, repo as repoOf } from "../../lib/adapted";
  import { again, ended, failure, given, missing, outside, startable, UPDATES, type PhaseKey } from "../../lib/deploy";
  import { mark, serviceKeys, sourceMark, stackOf, type Mark as M } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { initials } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { ApiError, signedIn } from "../../lib/api/client";
  import { ask } from "../../shell/ask.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Mark from "../../lib/ui/Mark.svelte";
  import { moment } from "../../shell/moment.svelte";
  import type { AppState } from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Talk from "../../ds/talk/Talk.svelte";
  import Again from "./Again.svelte";
  import Approve from "./Approve.svelte";
  import Asks from "./Asks.svelte";
  import Creds from "./Creds.svelte";
  import Failed from "./Failed.svelte";
  import Here from "./Here.svelte";
  import Inside from "./Inside.svelte";
  import { Install } from "./install.svelte";
  import Journey from "./Journey.svelte";
  import Room from "./Room.svelte";
  import Setup from "./Setup.svelte";
  import Station from "./Station.svelte";
  import Stopped from "./Stopped.svelte";
  import Todo from "./Todo.svelte";
  import { imageName, WORDS } from "./words";
  import Fence from "../../ds/page/Fence.svelte";

  let { name, me = "", onnavigate }: { name: string; me?: string; onnavigate: (href: string) => void } = $props();
  const s = untrack(() => new Install(name, me, onnavigate));
  const d = $derived(s.d);

  const domain = location.hostname.startsWith("console.") ? location.hostname.slice("console.".length) : "";
  const cell = domain || location.hostname;
  const at = $derived(d ? ago(d.history.at(-1)?.at ?? d.createdAt) : "");
  const latest = $derived(d?.history.at(-1));
  const takes = $derived(d?.adapts?.take ? d.adapts.take.slice(0, 20) : "");
  // The packer's conversation lies open while it works or asks; else it is one tap away.
  let workOpen = $state(location.hash === "#work");
  const talks = $derived(workOpen || d?.stage === "Build" || s.question);
  async function toWork() {
    workOpen = true;
    await tick();
    document.getElementById("work")?.scrollIntoView({ behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth", block: "start" });
  }

  let opened = $state<PhaseKey | null>(null);
  const shown = $derived(s.steps.find((p) => p.key === opened));
  let rerun = $state(false);
  let writing = $state(false);
  let yaml = $state("");
  let inside = $state<Inside>();
  let tech = $state(false);

  // It became ready while the person watched: that is worth a smile.
  let seen = "";
  $effect(() => {
    const stage = d?.stage ?? "";
    if (stage === "Ready" && seen && seen !== "Ready") moment.show("happy", `${s.title} runs.`, d?.url);
    seen = stage;
  });

  // The page's one sentence, in the person's words.
  const VERB: Record<string, string> = { read: "fetch", understand: "read", prepare: "prepare", try: "try", install: "install", check: "start", run: "keep running" };
  const head = $derived.by((): string => {
    if (!d) return "";
    const t = s.title;
    if (s.bad) return `I stopped ${t} in time.`;
    if (d.waitsFor === "no-room") return `${t} waits for free memory.`;
    if (d.waitsFor === "no-ai") return `${t} waits for an AI.`;
    if (s.prepares) return `I am preparing ${t}.`;
    const n = missing(d).length;
    switch (d.stage) {
      case "Queued":
      case "Reading":
        if (d.awaitsImage) return `I am waiting for the new ${t}.`;
        return `${t} is on its way.`;
      case "Understood":
        return d.start ? `I am starting ${t}.` : s.taken ? `${t} needs another name.` : `Who is ${t} for?`;
      case "Build":
        return d.task ? `I am preparing ${t}.` : `The cell builds ${t}.`;
      case "WaitingForYou":
        return n ? `${t} needs ${n === 1 ? "a value" : `${n} values`} from you.` : d.asks?.length ? `${t} wants to reach outside.` : "I have a question for you.";
      case "WaitingForApproval":
        return s.own ? (takes ? `${takes} with your changes is ready.` : "Your changed copy is ready.") : d.start?.switch === "Now" ? `${t} is ready to switch.` : s.update ? `${t} is ready to update.` : `${t} is ready to install.`;
      case "Start":
        return s.update ? `I am updating ${t}.` : `I am installing ${t}.`;
      case "Try":
        return `I am trying ${t} on a copy.`;
      case "Check":
        return `I am checking that ${t} answers.`;
      case "Ready":
        return `${t} runs.`;
      case "Failed":
        return d.fit && d.fit.result !== "Fits" ? `${failure(d, s.broke)}.` : `I could not ${VERB[s.broke?.key ?? ""] ?? "set up"} ${t}.`;
      case "Cancelled":
        return `${t} was cancelled.`;
    }
  });
  const tile = $derived<AppState>(!d || d.stage === "Ready" ? "" : s.bad ? "need" : s.waits || d.stage === "Failed" ? "ask" : d.stage === "Cancelled" ? "sleep" : "upd");
  const from = $derived(d ? sourceMark(d.input.kind, d.input.url) : undefined);
  const source = $derived(!d ? "" : d.input.kind === "git" ? (d.input.url ?? "").replace(/^https?:\/\/[^/]+\//, "").replace(/\.git$/, "") : d.input.kind === "image" ? imageName(d.input.url) : given(d));
  // The logos of what was found in it: its services, else what it is written in.
  const parts = $derived.by((): M[] => {
    const own = (d?.detected?.scan?.services ?? []).map((x) => mark(serviceKeys(x))).filter((m) => !!m);
    return (own.length ? own : stackOf([...s.used.keys()]).map((x) => x.mark)).filter((m, i, all) => all.findIndex((x) => JSON.stringify(x) === JSON.stringify(m)) === i);
  });
  const IS: Record<string, string> = { compose: "A Compose file", dockerfile: "A Dockerfile", image: "A finished image", manifest: "An App manifest", language: "Source code without a Dockerfile" };
  const hasInside = $derived(!!d && (!!d.detected?.scan?.services?.length || !!d.source || !!d.detected?.scan?.variables?.length || !!d.purpose || (!!d.found && !startable(d))));
  const by = $derived(d ? (s.users.find((u) => u.username === d.requester.name)?.name ?? d.requester.name) : "");
</script>

{#snippet connect()}<button class="b p" onclick={() => ask.connect(() => void s.load())}>Connect an AI</button>{/snippet}

{#if !d && s.failed instanceof ApiError && s.failed.problem.code === "not-found"}
  <Head title="This install no longer exists." />
  <div class="dwrap dtop"><a class="b p gone" href="/deploys">All installs</a></div>
{:else if !d && s.failed}
  <Head title="This deploy did not open." />
  <div class="dwrap dtop"><Failure error={s.failed} doing="loading the deploy {name}" onretry={() => s.load()} /></div>
{:else if !d}
  <Waiting title="Opening the install" />
{:else}
  <Head title={head} />

  <div class="dwrap dtop stack">
    {#if s.error}<Failure error={s.error} doing="this step" onretry={() => (s.error = null)} />{/if}
    {#if s.prepareProblem}<Failure error={s.prepareProblem} doing="preparing {s.title} by itself; set it up below" />{/if}
    {#if s.failed}<Failure error={s.failed} doing="reading the deploy again" onretry={() => s.load()} />{/if}

    <section class="dsec way" aria-label="The way of {s.title}"><Fence>
      <Journey title={s.title} logo={s.logo} {tile} phases={s.steps} {from} {parts} waits={!!d.waitsFor} lasted={s.lasted} onopen={(k) => (opened = k)} />
      {#if d.stage === "Ready"}
        <div class="yay">
          <Mascot mood="happy" size={52} ring />
          {#if d.url}<a class="b p" href={d.url} target="_blank" rel="noopener noreferrer">Open it<Icon name="go" size={14} /></a>{/if}
          {#if d.app}<a class="b" href={itemPath("/apps", d.app)}>Its page</a>{/if}
        </div>
      {/if}
      <!-- A release's image is often built after its tag (E-637). -->
      {#if d.awaitsImage && !ended(d)}
        <p class="img">Its version <b>{d.awaitsImage.split(":").at(-1)}</b> is out, but the image is still being built. I look every minute for up to an hour; until then {s.title} stays on its version.</p>
      {/if}
      {#if d.adapts}
        <div class="own">
          <span><b>{d.fit?.commitCount ?? "Your"}</b><small>{d.fit?.commitCount ? `your ${d.fit.commitCount === 1 ? "commit" : "commits"}, ${plural(d.fit.fileCount ?? 0, "file")}` : "changes"}</small></span>
          <i>+</i>
          <span><b>{takes || d.fit?.version || "its newest"}</b><small>{repoOf(d.adapts.project).path}</small></span>
          {#if d.start?.appUID}<a class="lk" href="{itemPath('/apps', d.start.name)}#changes">How they stand ›</a>{:else}<a class="lk" href={projectPage(d.adapts.project)} target="_blank" rel="noopener noreferrer">Project ›</a>{/if}
        </div>
      {/if}
    </Fence></section>

    <!-- The one thing that waits for the person. -->
    {#if d.waitsFor === "no-room" && d.room}<Room {d} title={s.title} onfreed={() => s.load()} />{/if}
    {#if d.waitsFor === "no-ai"}
      {@const admin = signedIn()?.role === "admin"}
      <Todo question="I have to find out how {s.title} runs, and I need an AI for that." sub={admin ? "" : "Your admins know about it. As soon as there is one, this goes on by itself."} buttons={admin ? connect : undefined} />
    {/if}
    {#if d.malware && !ended(d) && (d.malware.open || d.malware.replacement || d.malware.decision)}
      {@const m = d.malware}
      <Stopped {d} title={s.title} logo={s.logo} check={m} busy={s.busy} onreplace={s.replace} onaccept={s.accept} onfile={d.source && inside ? (p) => inside?.showFile(p) : undefined} onwork={() => onnavigate(itemPath("/agents", m.replacement!.task))} oncancel={s.cancel} />
    {/if}
    {#if d.stage === "Failed" && s.broke && !s.next}
      <Failed {d} phase={s.broke} task={s.packer} busy={s.busy} onagain={(note) => s.again(note ? { note } : {})} onask={s.askOps} onwork={d.task ? toWork : undefined} oncompany={outside(d) ? s.toCompany : undefined} />
    {/if}
    {#if s.asks}<Asks asks={d.asks!} title={s.title} busy={s.busy} when={at} ondecide={s.allow} />{/if}
    {#if s.question}
      <Todo when={at} question={d.question!}>{#snippet buttons()}<button class="b p" onclick={toWork}>Answer it</button>{/snippet}</Todo>
    {/if}
    {#if s.creds}<Creds keys={d.credentials} busy={s.busy} when={at} onenter={s.enter} />{/if}
    {#if s.approval}<Approve {s} when={at} {cell} onservices={() => inside?.openServices()} />{/if}
    {#if startable(d) && !s.bad && !s.prepares}
      <Setup {d} {me} logo={s.logo} users={s.users} groups={s.groups} {cell} busy={s.busy} taken={s.taken} onstart={s.start} />
    {:else if s.adjusting && d.start && d.stage === "WaitingForApproval"}
      <Setup {d} {me} logo={s.logo} users={s.users} groups={s.groups} {cell} busy={s.busy} taken={s.taken} current={d.start} oncancel={() => (s.adjusting = false)} onstart={s.adjust} />
    {/if}
    {#if !s.approval && !ended(d) && !d.start?.follows && !s.update}
      <Here ids={d.purpose?.capabilities.map((j) => j.capability) ?? []} text={d.input.url ?? d.proposedName ?? ""} except={d.start?.name ?? d.app} />
    {/if}

    {#if d.task}
      <section class="dsec work" id="work" aria-label="My work on it"><Fence>
        {#if talks}
          <div class="ch"><span class="ct"><Icon name="robot" /><h2>My work on it</h2></span><a class="lk" href={itemPath("/agents", d.task)}>Open the task ›</a></div>
          {#key d.task}<Talk task={d.task} at="page" />{/key}
        {:else}
          <button type="button" class="wk" aria-expanded="false" onclick={toWork}><Mascot mood={d.stage === "Failed" ? "sorry" : "happy"} size={36} ring /><b>My work on it</b>{#if s.packer?.stepCount}<small>{plural(s.packer.stepCount, "step")}</small>{/if}<span class="lk">Open ›</span></button>
        {/if}
      </Fence></section>
    {/if}
    {#if s.treeFailed}<Failure error={s.treeFailed} doing="loading its files" onretry={() => ((s.tree = null), s.treeTry++)} />{/if}
  </div>

  <div class="dgrid">
    <section class="dsec wide" aria-label="This install"><Fence>
      <div class="from">
        <span class="fa" data-i={initials(by)}></span>
        <span class="ft"><b>{by}</b><small>{ago(d.createdAt)}</small></span>
        <span class="ln"><Thread state="rest" /></span>
        <span class="fs">{#if from}<Mark mark={from} size={18} />{:else}<Icon name="files" size={18} />{/if}<b>{source}</b></span>
        <span class="fb">
          {#if s.next}<a class="b p" href={itemPath("/deploys", s.next.name)}>It ran again ›</a>{:else if again(d) !== "none" && !(d.stage === "Failed" && ["read", "text"].includes(again(d)))}<button class="b" disabled={s.busy} onclick={() => (rerun = true)}><Icon name="reset" size={14} />Run again</button>{/if}
          {#if d.stage === "WaitingForYou" && d.start && !s.bad}<button class="b" onclick={() => (writing = true)}>Write its manifest yourself</button>{/if}
          {#if !ended(d)}<button class="b" disabled={s.busy} onclick={s.cancel}>Cancel deploy</button>{/if}
        </span>
      </div>
      <Tech
        cells={[
          ["Given", given(d)],
          ...(d.input.ref ? [["Branch, tag or commit", d.input.ref] as [string, string]] : []),
          ...(d.commit ? [["Commit", d.commit.slice(0, 10)] as [string, string]] : []),
          ...(d.detected ? [["It is", `${IS[d.detected.kind] ?? d.detected.kind}${d.detected.port ? `, port ${d.detected.port}` : ""}`] as [string, string]] : []),
          ...(d.image ? [["Image", d.image] as [string, string]] : []),
          ...(d.start ? [["Started by", `${d.start.by}, as ${d.start.mode === "personal" ? `a personal app of ${d.start.owner ?? d.start.by}` : "a company app"}`] as [string, string]] : []),
          ...(d.start?.follows ? [["Runs again", d.start.follows] as [string, string]] : []),
          ["Deploy", d.name],
        ]}
        onshow={(on) => (tech = on)}
      />
    </Fence></section>
    <!-- What it is made of is for technicians: it opens with the facts above it. -->
    {#if hasInside}
      <Inside bind:this={inside} {d} shown={tech} name={s.slug} entries={s.tree?.files ?? null} truncated={s.tree?.truncated} used={s.used} {domain} onadd={s.adds && !s.busy ? s.addService : undefined} />
    {/if}
    {#if d.stage !== "Failed"}<AskBand title="Something about {s.title}?" sub="" placeholder="Ask about {s.title} …" about="the deploy {d.name} of {s.title}" suggest={["What does it need from the cell?", d.stage === "Ready" ? "Who can open it?" : "Who can open it once it runs?"]} />{/if}
    {#if latest}<Last text="{(s.update && UPDATES[latest.stage]) || WORDS[latest.stage] || latest.stage}, {ago(latest.at)}" href={d.change ? itemPath("/changes", d.change) : "/changes"} label={s.title} />{/if}
  </div>
{/if}

{#if shown && d}<Station {s} phase={shown} onwork={toWork} onclose={() => (opened = null)} />{/if}
{#if rerun && d}<Again {s} onclose={() => (rerun = false)} />{/if}
{#if writing && d}
  <Sheet title="Write its manifest yourself" icon="files" wide onclose={() => (writing = false)}>
    <form class="mf" onsubmit={async (e) => (e.preventDefault(), (await s.manifest(yaml)) && ((yaml = ""), (writing = false)))}>
      <textarea bind:value={yaml} rows="14" spellcheck="false" aria-label="App manifest" placeholder={"apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata:\n  name: " + s.slug + "\nspec: ..."}></textarea>
      {#if s.error}<Failure error={s.error} doing="installing this manifest" />{/if}
      <div><button class="b p" type="submit" disabled={s.busy || !yaml.trim()}>Install this manifest</button></div>
    </form>
  </Sheet>
{/if}

<style>
  .gone {
    text-decoration: none;
  }
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
  }
  .stack > :global([aria-live]:empty) {
    display: none;
  }
  .work {
    scroll-margin-top: var(--s5);
  }
  .work :global(.tk),
  .work :global(.talk) {
    margin-top: var(--s3);
  }
  .wk {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .wk b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .wk small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .wk .lk {
    margin-left: auto;
    font-size: var(--t-sm);
  }
  .yay {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    gap: 10px;
    margin-top: var(--s5);
    animation: rise 0.4s var(--ease) both;
  }
  .yay .b {
    height: 40px;
    padding: 0 20px;
    gap: 6px;
    text-decoration: none;
  }
  .img {
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-align: center;
  }
  .own {
    display: flex;
    align-items: center;
    gap: var(--s3);
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .own span {
    display: grid;
    min-width: 0;
  }
  .own b {
    font-size: var(--t-lead);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .own small,
  .ft small {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .own > i {
    font-style: normal;
    font-size: var(--t-title);
    color: var(--mute);
  }
  .own .lk {
    margin-left: auto;
    font-size: var(--t-sm);
    white-space: nowrap;
  }
  .from {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 12px;
  }
  .fa {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--tint2);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .ft {
    display: grid;
  }
  .from b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .ln {
    display: flex;
    flex: 0 1 48px;
  }
  @container sec (max-width: 560px) {
    .ln {
      display: none;
    }
  }
  .fs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .fb {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-left: auto;
  }
  .fb .b {
    height: 32px;
    padding: 0 14px;
    gap: 6px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .mf {
    display: grid;
    gap: var(--s3);
  }
  .mf textarea {
    width: 100%;
    padding: 12px 14px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--edge);
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: var(--t-sm);
    resize: vertical;
    outline: 0;
  }
  .mf textarea:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
</style>
