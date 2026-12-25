<script lang="ts">
  // What stands under an agent's words in the conversation (E-561): what it
  // understood, how its change went, the evidence as blocks, the ways to go
  // on, and whatever waits for a person (a change, a setting it proposed, a
  // right, a to-do), each answered right here. How it got there and every
  // step it took are one click deeper.
  import { tick } from "svelte";
  import { api, must, signedIn } from "../../lib/api/client";
  import { ended, goes, headline, type Change } from "../../lib/change";
  import { looked } from "../../lib/looking";
  import type { Step } from "../../lib/thread";
  import { copyable, pageName } from "../../lib/guide";
  import { LANG } from "../../lib/languages";
  import { inline, plain, type Known } from "../../lib/prose";
  import { prefs } from "../../lib/prefs.svelte";
  import { rightDoes, type Right } from "../../lib/rights";
  import { itemPath } from "../../lib/route";
  import { findingState, looseChanges, optionKey, receiptWord } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { localTimes, stamp } from "../../lib/time";
  import { personName } from "../../lib/who";
  import CopyValue from "../../lib/ui/CopyValue.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import ModelRoom from "../../lib/ui/ModelRoom.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import Acts from "./Acts.svelte";
  import Asked from "./Asked.svelte";
  import Blocks from "./Blocks.svelte";
  import AppIcon from "../AppIcon.svelte";
  import Changed from "./Changed.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { onlyOwn, running, type Followed } from "./follow.svelte";
  import { credentialLabel, onlyStep, proposalTitle, shownValue, stepKind, stepSays, stepText, valueText, planSteps, type PlanStep, type Proposal } from "./proposal";
  import CallRule from "./CallRule.svelte";
  import type { components } from "../../lib/api/schema";
  import { asks } from "../../shell/nav";

  type Todo = components["schemas"]["Todo"];

  let {
    f,
    admin = false,
    closed = false,
    text = "",
    at,
    steps: did = [],
    from,
    took = "",
    onabout,
    onreply,
  }: {
    f: Followed;
    admin?: boolean;
    /** Nobody replies here: the task read what only its asker reads. */
    closed?: boolean;
    /** The answer's words, to copy or hear. */
    text?: string;
    /** Where in the transcript it stands, to say whether it helped. */
    at?: number;
    /** What it did for this answer, since when, and how long that took. */
    steps?: Step[];
    from?: string;
    took?: string;
    /** Starts the reply box with these words. */
    onabout: (text: string) => void;
    /** Sends a reply at once, as a click on an option does. */
    onreply: (text: string) => Promise<void>;
  } = $props();

  // Who talks here also rates and hears an answer; support only reads along.
  const theirs = asks(signedIn()?.role ?? "none");
  const t = $derived(f.t!);
  const ans = $derived(running(t) ? null : t.answer);
  const byName = $derived(new Map(f.apps.map((a) => [a.name, a])));
  const known = $derived<Known[]>([
    ...f.apps.map((a) => ({ text: f.title(a.name), kind: "app" as const, name: a.name })),
    ...(onlyOwn() ? [] : f.changes).map((c) => ({ text: c.name, kind: "change" as const, name: c.name })),
  ]);
  // A sentence after a colon: "I took it as: you want", but an acronym keeps its case. In German it may start with a noun: it stays as written.
  const lowerFirst = (s: string) => (LANG === "en" && /^[A-Z][a-z]/.test(s) ? s[0]!.toLowerCase() + s.slice(1) : s);

  // How it got there and the technical record: open for people who chose detail.
  let why = $state<boolean>();
  let tech = $state<boolean>();
  const whyOpen = $derived(why ?? prefs.tech);
  const techOpen = $derived(tech ?? false);
  let hit = $state(0);
  async function toStep(n: number) {
    why = tech = true;
    hit = n;
    await tick();
    document.getElementById(`${t.name}-step-${n}`)?.scrollIntoView({ behavior: "smooth", block: "center" });
  }
  const scope = $derived((ans?.affected?.length ?? 0) + (ans?.healthy?.length ?? 0) + (ans?.unchecked?.length ?? 0));

  const siteOf = (url: string) => new URL(url).hostname.replace(/^www\./, "");

  const saw = $derived(looked(did, f.title));
  const how = $derived(!!ans?.findings?.length || scope > 0 || !!t.steps?.length || saw.length > 0);
  // What it took the task for stands with the answer where something follows
  // from it: a choice, a change, a yes. For a plain question it is one tap away.
  const told = $derived((ans?.findings ?? []).filter((x) => x.status !== "ruledOut"));
  const matters = $derived(!!ans?.options?.length || !!t.proposal || looseChanges(t).length > 0 || t.rights.some((r) => r.state === "open") || t.todos.some((d) => d.state === "open"));

  // One thing decided at a time per key, with its failure in its place.
  let busy = $state("");
  let failed = $state<{ key: string; error: unknown } | null>(null);
  async function act(key: string, run: () => Promise<unknown>) {
    busy = key;
    failed = null;
    try {
      await run();
      await f.load();
    } catch (e) {
      failed = { key, error: e };
    } finally {
      busy = "";
    }
  }

  // A change the agent proposed: yes or no right here, the details on its page.
  const decide = (c: Change, yes: boolean) =>
    act(`change/${c.name}`, async () =>
      must(
        await (yes
          ? api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } })
          : api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } })),
      ),
    );

  // A setting the agent proposed (E-202): approved with the credentials it
  // needs, which go only to the setting, or rejected with a reply. So also a
  // call of an outside tool (E-203), which goes once.
  let creds = $state<Record<string, string>>({});
  // Calls of a plan an admin lets run by themselves from now on (E-608), by
  // proposal and step from 1 ("3/2"): a revised plan starts with none ticked.
  let learn = $state<Record<string, { on: boolean; open: string[] }>>({});
  const decideProposal = (p: Proposal, yes: boolean) =>
    act(`proposal/${p.step}`, async () => {
      if (yes) {
        const credentials: Record<string, string> = {};
        for (const k of p.credentials) if (creds[k]) credentials[k] = creds[k];
        const trust = Object.entries(learn)
          .filter(([k, l]) => l.on && k.startsWith(`${p.step}/`))
          .map(([k, l]) => ({ step: Number(k.slice(k.indexOf("/") + 1)), open: l.open }));
        must(await api.POST("/v0/tasks/{name}/proposal/approve", { params: { path: { name: t.name } }, body: { step: p.step, credentials, ...(trust.length ? { trust } : {}) } }));
      } else must(await api.POST("/v0/tasks/{name}/reply", { params: { path: { name: t.name } }, body: { text: "Rejected.", proposal: p.step } }));
      creds = {};
      learn = {};
    });
  const stepApp = (st: PlanStep) => f.title(st.call?.app ?? st.tool?.app ?? "");
  // A model the agent proposes to run in the cell: where its copies fit now (E-281).
  let room = $state<{ step: number; room: components["schemas"]["ModelRoom"] } | null>(null);
  $effect(() => {
    const p = t.proposal;
    if (p?.operation !== "setCellModel" || typeof p.values.memory !== "string" || room?.step === p.step) return;
    const query = { memory: p.values.memory, model: `cell-${String(p.values.name)}` };
    api
      .GET("/v0/models/room", { params: { query } })
      .then((r) => (room = { step: p.step, room: must(r) }))
      .catch((e: unknown) => console.error("where a model fits did not load; the approval checks it", e));
  });

  // A right the agent asked for (E-462).
  const answerRight = (r: Right, answer: "task" | "always" | "no") =>
    act(`right/${r.id}`, async () => must(await api.POST("/v0/tasks/{name}/rights/{id}", { params: { path: { name: r.task, id: r.id } }, body: { answer } })));
  const takeBack = (r: Right) => act(`right/${r.id}`, async () => must(await api.DELETE("/v0/tasks/{name}/rights/{id}", { params: { path: { name: r.task, id: r.id } } })));
  const RIGHT_ENDED: Record<string, string> = { task: "given for this task", always: "given for good", refused: "refused", taken: "taken back", ended: "ended with the task" };

  // Something only a person can do for the task (E-461).
  let declining = $state(0);
  let reason = $state("");
  const answerTodo = (d: Todo, outcome: "done" | "declined") =>
    act(`todo/${d.id}`, async () => {
      const why = outcome === "declined" ? reason.trim() : "";
      must(await api.POST("/v0/tasks/{name}/todos/{id}/answer", { params: { path: { name: d.task, id: d.id } }, body: { outcome, ...(why ? { reason: why } : {}) } }));
      declining = 0;
      reason = "";
    });

  const changed = $derived(running(t) || !from ? [] : f.didIn(from));
  // A change that is part of what was done in one go goes back with it.
  const among = $derived(new Set(f.did.flatMap((a) => a.parts!.flatMap((p) => p.targets))));
  const loose = $derived(looseChanges(t).filter((n) => !among.has(`change/${n}`)));
  const steps = $derived(t.steps ?? []);
  // The raw record: each call with what it got back, what was said and thought.
  type Raw = { at: string; who: string; text: string } | { at: string; who: "call"; name: string; args: string; output: string | null };
  const raw = $derived.by(() => {
    const out: Raw[] = [];
    const calls = new Map<string, Extract<Raw, { who: "call" }>>();
    for (const { at, item: it } of f.entries ?? []) {
      const text = (it.parts ?? []).flatMap((p) => (p.attachment ? [] : [p.text])).join("\n");
      if (it.type === "message") out.push({ at, who: it.role !== "user" ? "The agent" : it.name ? (it.name === "cell-operator" ? "News from the platform" : it.name) : "What it was asked", text });
      else if (it.type === "reasoning") out.push({ at, who: "Thinking", text: it.text || "Kept by the model's provider, not readable." });
      else if (it.type === "compaction") out.push({ at, who: "The agent's own summary so far", text: it.text ?? "" });
      else if (it.type === "function_call") {
        const c = { at, who: "call" as const, name: it.name ?? "", args: it.arguments ?? "", output: null };
        calls.set(it.callId ?? "", c);
        out.push(c);
      } else {
        const c = calls.get(it.callId ?? "");
        if (c) c.output = it.output ?? "";
        else out.push({ at, who: "The agent", text: it.output ?? "" });
      }
    }
    return out;
  });
</script>

{#snippet failure(key: string)}
  {#if failed?.key === key}<Failure error={failed.error} />{/if}
{/snippet}

{#snippet words(text: string)}
  {#each inline(text, []) as x, i (i)}{#if x.t === "code"}{#if copyable(x.v)}<CopyValue value={x.v} />{:else}<code class="mono">{x.v}</code>{/if}{:else if x.t === "bold"}<strong>{#each x.parts as p, j (j)}{"v" in p ? p.v : ""}{/each}</strong>{:else}{x.v}{/if}{/each}
{/snippet}

{#snippet changeRow(n: string)}
  {@const c = f.changes.find((x) => x.name === n) ?? null}
  {#if c?.mayDecide && !closed}
    <div class="tk-card">
      <div class="tk-ch"><Icon name="todo" size={15} /><b>{headline(c, f.title(c.app))}</b></div>
      {#if c.removal}<p class="mn">{goes(c)}</p>{/if}
      <div class="btns">
        <button type="button" class="b sm p" disabled={!!busy} onclick={() => decide(c, true)}>{busy === `change/${c.name}` ? "One moment" : "Yes, do it"}</button>
        <button type="button" class="b sm" disabled={!!busy} onclick={() => decide(c, false)}>No</button>
        {#if !onlyOwn()}<a class="b sm q" href={itemPath("/changes", n)}>Details</a>{/if}
      </div>
      {@render failure(`change/${c.name}`)}
    </div>
  {:else}
    {@const e = c ? ended(c) : null}
    <svelte:element this={onlyOwn() ? "div" : "a"} class="tk-row" href={onlyOwn() ? undefined : itemPath("/changes", n)}>
      <Icon name={e?.tone === "ok" ? "check" : e?.tone === "bad" ? "warn" : "log"} size={15} />
      <span>{c ? headline(c, f.title(c.app)) : n}</span>
      {#if e}<small>{e.label}</small>{:else if c?.phase === "WaitingForApproval"}<small>waits for an admin</small>{/if}
    </svelte:element>
  {/if}
{/snippet}

{#snippet offer(p: Proposal, st: PlanStep, i: number)}
  {#if st.offer && admin && !closed && !p.sent && !p.ended}
    {@const k = `${p.step}/${i + 1}`}
    {@const first = st.offer.open ?? []}
    {#if st.offer.never}
      <!-- An app that asks by itself says so with its question. -->
      {#if !st.tool?.asks}<small class="pw">Asks you each time: {st.offer.never}.</small>{/if}
    {:else if st.offer.by}
      {#if learn[`${p.step}/${st.offer.by}`]?.on}<small class="pw">The rule under step {st.offer.by} covers this one too.</small>{/if}
    {:else}
      <CallRule
        {st}
        title={stepApp(st)}
        bind:on={() => learn[k]?.on ?? false, (on) => (learn[k] = { open: learn[k]?.open ?? first, on })}
        bind:open={() => learn[k]?.open ?? first, (open) => (learn[k] = { on: learn[k]?.on ?? false, open })}
        busy={!!busy}
      />
    {/if}
  {/if}
{/snippet}

{#snippet understood()}
  <p class="tk-u">
    <span>I took it as:</span>
    <Prose inline text={lowerFirst(ans?.understood ?? "")} {known} apps={byName} steps={steps.length} onstep={toStep} />
    {#if !closed}<button type="button" class="lk" onclick={() => onabout(`You understood: "${plain(ans?.understood ?? "")}". I mean: `)}>Not quite?</button>{/if}
  </p>
{/snippet}

{#if ans?.understood && matters}{@render understood()}{/if}

{#if ans?.receipt}
  {@const r = ans.receipt}
  <p class="tk-rc {r.outcome}">
    <Icon name={r.outcome === "worked" ? "check" : r.outcome === "didNotWork" ? "warn" : "info"} size={15} />
    <span>{r.outcome === "worked" ? "It worked, I checked after the change." : r.outcome === "didNotWork" ? "It did not do what it should, I checked after the change." : "Too early to tell whether it worked."}</span>
    {#if !onlyOwn()}<a class="lk" href={itemPath("/changes", r.change)}>{receiptWord[r.outcome]}: {r.change}</a>{/if}
  </p>
{/if}

{#if ans?.blocks?.length}
  <div class="tk-blocks">
    <Blocks task={t.name} blocks={ans.blocks} here={location.pathname} onstep={toStep} onabout={closed ? undefined : onabout} />
  </div>
{/if}

{#if ans?.sources?.length}
  <!-- Where the web says so (E-945): pages the agent read, by the platform's record. -->
  <ul class="tk-src" aria-label="Read on">
    {#each ans.sources as x}
      <li><a href={x.url} target="_blank" rel="noopener noreferrer" title={x.url}><Icon name="globe" size={13} /><span>{x.title}</span>{#if siteOf(x.url) !== x.title}<small>{siteOf(x.url)}</small>{/if}</a></li>
    {/each}
  </ul>
{/if}

{#if t.kind === "round" && told.length}
  <!-- A letter says what was found and repaired, not only what to decide (E-891). -->
  <ul class="tk-told">{#each told as x, i (i)}<li><Icon name="check" size={13} /><span><Prose inline text={x.claim} {known} apps={byName} steps={steps.length} onstep={toStep} /></span></li>{/each}</ul>
{/if}

{#if ans?.options?.length}
  <div class="tk-opts">
    {#each ans.options as o, i (optionKey(o, i))}
      <div class="tk-o" class:rec={o.recommended}>
        <div class="ot">
          <b><Prose inline text={o.title} {known} apps={byName} steps={steps.length} onstep={toStep} /></b>
          {#if o.recommended && ans.options.length > 1}<span class="pick">My pick</span>{/if}
        </div>
        {#if o.why}<p class="why"><Prose inline text={o.why} {known} apps={byName} steps={steps.length} onstep={toStep} /></p>{/if}
        {#if o.effort || o.done || o.risk}
          <p class="cost">{[o.effort, o.done && `done when ${o.done.charAt(0).toLowerCase()}${o.done.slice(1)}`, o.risk && `${o.risk} risk`].filter(Boolean).join(" · ")}</p>
        {/if}
        {#if o.change}
          {@render changeRow(o.change)}
        {:else if !closed}
          {@const go = `Go with option ${i + 1}: ${o.title}`}
          <div class="btns"><button type="button" class="b sm" class:p={o.recommended} disabled={!!busy} onclick={() => act(go, () => onreply(go))}>{busy === go ? "Sending" : "Go with this"}</button></div>
          {@render failure(go)}
        {/if}
      </div>
    {/each}
  </div>
{/if}

{#if t.proposal}
  {@const p = t.proposal}
  {@const call = p.operation === "callMCPTool"}
  {@const key = `proposal/${p.step}`}
  {@const one = onlyStep(p)}
  <div class="tk-card">
    {#if one}
      <div class="tk-ch one">{#if stepApp(one)}<AppIcon title={stepApp(one)} size={22} />{:else}<Icon name="team" size={15} />{/if}<b>{@render words(stepSays(one))}</b></div>
      {#if one.means}<p class="mn">{localTimes(one.means)}</p>{/if}
    {:else}
      <div class="tk-ch"><Icon name={call ? "globe" : p.operation === "setCellModel" ? "spark" : p.operation === "runPlan" ? "team" : "key"} size={15} /><b>{proposalTitle[p.operation]}</b></div>
    {/if}
    {#if p.operation === "runPlan"}
      {#if typeof p.values.summary === "string" && p.values.summary}<p class="why">{@render words(p.values.summary)}</p>{/if}
      {#if one}
        {#if one.why}<p class="why">{@render words(one.why)}</p>{/if}
        {#if stepText(one)}<Asked text={stepText(one)} />{/if}
        {@render offer(p, one, 0)}
      {:else}
        <ol class="tk-plan">
          {#each planSteps(p) as st, i (i)}
            <li>
              <span>{@render words(stepSays(st))}</span>{#if stepKind(st)}<small>{stepKind(st)}</small>{/if}{#if st.means}<span class="mn">{localTimes(st.means)}</span>{/if}{#if st.why}<small class="pw">{@render words(st.why)}</small>{/if}
              {#if stepText(st)}<Asked text={stepText(st)} />{/if}
              {@render offer(p, st, i)}
            </li>
          {/each}
        </ol>
        {#if !p.ended}<p class="cap">The steps run in this order, as you, and stop at the first that fails.</p>{/if}
      {/if}
    {:else}
      <dl class="tk-dl">
        {#each Object.entries(p.values).filter(([k, v]) => shownValue(p, k, v)) as [k, v] (k)}
          <div><dt>{k}</dt><dd class="mono">{valueText(k, v)}</dd></div>
        {/each}
      </dl>
    {/if}
    {#if p.operation === "setCellModel" && room?.step === p.step && !p.sent && !p.ended}
      <p class="cap">Where a copy fits now</p>
      <ModelRoom room={room.room} asked={typeof p.values.replicas === "number" ? p.values.replicas : 1} />
    {/if}
    {#if p.credentials.length && !closed && !p.sent && !p.ended}
      <div class="tk-creds">
        {#each p.credentials as k (k)}
          <label>
            <span class="cap2">{credentialLabel[k] ?? k}</span>
            {#if k === "privateKey"}
              <textarea rows="3" bind:value={creds[k]} autocomplete="off" spellcheck="false"></textarea>
            {:else if k === "accessKey"}
              <input bind:value={creds[k]} autocomplete="off" spellcheck="false" />
            {:else}
              <input type="password" bind:value={creds[k]} autocomplete="new-password" />
            {/if}
          </label>
        {/each}
      </div>
      <p class="cap">{p.credentials.includes("privateKey") ? "One of them is enough. " : ""}What you enter goes only to the setting. I never see it.</p>
    {/if}
    {#if p.sent}
      <p class="cap">{p.operation === "runPlan" ? "This has begun, and nothing of it is done twice. Did it stop on the way? Write to me: I look at what is done and finish the rest." : "The call went out and does not go again. I hear what came back with your next reply."}</p>
      {#if p.outcome}<dl class="tk-dl"><div><dt>outcome</dt><dd class="mono">{p.outcome}</dd></div></dl>{/if}
    {:else if p.ended}
      <p class="cap">I took this back: {p.ended}. Nothing is left to decide.</p>
    {:else if call}
      <p class="cap">The call goes once, with the cell's token for that server. It may change things outside the cell, which the cell cannot undo.</p>
    {/if}
    {#if closed}
      <p class="cap">Only {personName(t.requester.name)} decides this: the task read what only they read.</p>
    {:else if !p.sent && !p.ended}
      <div class="btns">
        <button type="button" class="b sm p" disabled={!!busy || running(t)} onclick={() => decideProposal(p, true)}>{busy === key ? "Applying" : "Yes, do it"}</button>
        <button type="button" class="b sm" disabled={!!busy || running(t)} onclick={() => decideProposal(p, false)}>No</button>
        {#if running(t)}<span class="cap">Decide once I have answered.</span>{/if}
      </div>
    {/if}
    {@render failure(key)}
  </div>
{/if}

{#each t.rights.filter((r) => r.state === "open") as r (r.id)}
  <div class="tk-card">
    <div class="tk-ch"><Icon name="key" size={15} /><b>{@render words(r.what)}</b></div>
    {#if r.why}<p class="why">{@render words(r.why)}</p>{/if}
    <p class="cap">May I: {rightDoes(r, f.title)}{r.taskApp !== r.app ? `. This conversation is about ${r.taskApp ? f.title(r.taskApp) : "the whole cell"}.` : ""}</p>
    {#if closed || !admin}
      <p class="cap">An admin answers this.</p>
    {:else}
      <div class="btns">
        <button type="button" class="b sm p" disabled={!!busy} onclick={() => answerRight(r, "task")}>Yes, for this</button>
        <button type="button" class="b sm" disabled={!!busy} onclick={() => answerRight(r, "always")}>Always</button>
        <button type="button" class="b sm" disabled={!!busy} onclick={() => answerRight(r, "no")}>No</button>
      </div>
    {/if}
    {@render failure(`right/${r.id}`)}
  </div>
{/each}
{#if t.rights.some((r) => r.state !== "open")}
  <ul class="tk-ended">
    {#each t.rights.filter((r) => r.state !== "open") as r (r.id)}
      <li>
        <Icon name={r.state === "task" || r.state === "always" ? "key" : "x"} size={14} />
        <span>{rightDoes(r, f.title)}: {RIGHT_ENDED[r.state] ?? r.state}{r.by && r.state !== "ended" ? ` by ${r.by}` : ""}</span>
        {#if r.state === "task" && admin}<button type="button" class="b sm q" disabled={!!busy} onclick={() => takeBack(r)}>Take back</button>{:else if r.state === "always"}<a class="lk" href="/agents">Change</a>{/if}
      </li>
    {/each}
  </ul>
  {#each t.rights.filter((r) => r.state !== "open") as r (r.id)}{@render failure(`right/${r.id}`)}{/each}
{/if}

{#each t.todos.filter((d) => d.state === "open" || d.state === "done") as d (d.id)}
  <div class="tk-card">
    <div class="tk-ch"><Icon name="todo" size={15} /><b>{@render words(d.title)}</b></div>
    <p class="why">{@render words(d.why)}</p>
    {#if d.steps.length}<ol class="tk-plan">{#each d.steps as s, i (i)}<li><span>{@render words(s)}</span></li>{/each}</ol>{/if}
    <p class="cap">For {d.who}.{#if d.state === "open" && d.note}{" "}I checked: {@render words(d.note)}{/if}</p>
    {#if d.page}<a class="lk" href={d.page}>{d.page.startsWith("/guide") ? "How, in the guide" : `Open ${pageName(d.page)}`}</a>{/if}
    {#if d.state === "done"}
      <span class="okm"><Icon name="check" size={14} />{d.by} did it, I am checking</span>
    {:else if closed}
      <p class="cap">Only who asked answers this.</p>
    {:else if declining === d.id}
      <label class="tk-why"><span class="cap2">Why not? Optional, I go on without it</span><input bind:value={reason} maxlength={400} placeholder="For example: we move that domain next week." /></label>
      <div class="btns">
        <button type="button" class="b sm p" disabled={!!busy} onclick={() => answerTodo(d, "declined")}>Leave it out</button>
        <button type="button" class="b sm" onclick={() => (declining = 0)}>Keep it</button>
      </div>
    {:else}
      <div class="btns">
        <button type="button" class="b sm p" disabled={!!busy} onclick={() => answerTodo(d, "done")}>{busy === `todo/${d.id}` ? "Telling the agent" : "I did this"}</button>
        <button type="button" class="b sm" onclick={() => (declining = d.id)}>We will not do this</button>
      </div>
    {/if}
    {@render failure(`todo/${d.id}`)}
  </div>
{/each}
{#if t.todos.some((d) => d.state === "closed" || d.state === "declined")}
  <ul class="tk-ended">
    {#each t.todos.filter((d) => d.state === "closed" || d.state === "declined") as d (d.id)}
      <li><Icon name={d.state === "closed" ? "check" : "x"} size={14} /><span>{plain(d.title)}{d.state === "closed" ? "" : `, left out by ${d.by}`}{d.note ? `: ${plain(d.note)}` : ""}</span></li>
    {/each}
  </ul>
{/if}

{#each changed as go (go[0]!.id)}<Changed {go} title={f.title} onback={() => f.load()} />{/each}

{#if loose.length && !running(t)}
  <div class="tk-list">
    <span class="cap2">{ans?.options?.length ? "Other changes I proposed" : "Changes I proposed"}</span>
    {#each loose as n (n)}{@render changeRow(n)}{/each}
  </div>
{/if}

{#if f.toAgent && !running(t)}
  <p class="cap">The agent of <a class="lk" href={itemPath("/agents", t.parent ?? "")}>{t.parent}</a> answers this, and a question for you shows there. Reply here only to decide in its place.</p>
{/if}

{#if !running(t) && (text || how)}
  <div class="tk-foot">
    {#if text}<Acts {text} aloud={theirs} {at} task={theirs && !t.readOnly ? t : undefined} onagain={closed ? undefined : onreply} />{/if}
    {#if how}
      <button type="button" class="tk-how" class:open={whyOpen} aria-expanded={whyOpen} onclick={() => (why = !whyOpen)}>
        <span>How I got there</span>{#if saw.length && took}<small>{plural(saw.length, "step")}, {took}</small>{/if}<Icon name="caret" size={12} />
      </button>
    {/if}
  </div>
{/if}

{#if whyOpen && !running(t) && how}
<div class="tk-why2">
  {#if ans?.understood && !matters}{@render understood()}{/if}
  {#if saw.length}
    <ul class="tk-saw" aria-label="What I looked at">{#each saw as x, i}<li style:--i={i}><Icon name="check" size={11} />{x}</li>{/each}</ul>
  {/if}
  {#if ans?.findings?.length || scope}
  <ul class="tk-find">
    {#each ans?.findings ?? [] as x, i (i)}
      <li class={x.status}>
        <span class="st">{findingState[x.status]}</span>
        <span class="cl">
          <Prose inline text={x.claim} {known} apps={byName} steps={steps.length} onstep={toStep} />
          {#if x.quote}<q class="mono">{x.quote}</q>{/if}
          {#each x.steps ?? [] as n, j (j)}<button type="button" class="stp mono" onclick={() => toStep(n)}>step {n}</button>{/each}
          {#if !closed}<button type="button" class="lk" onclick={() => onabout(`About "${plain(x.claim)}": `)}>Ask about this</button>{/if}
        </span>
      </li>
    {/each}
    {#each ans?.affected ?? [] as w, i (i)}
      <li class="affected"><span class="st">Affected</span><span class="cl"><Prose inline text={w} {known} apps={byName} /></span></li>
    {/each}
    {#each ans?.healthy ?? [] as h, i (i)}
      <li class="healthy">
        <span class="st">Works</span>
        <span class="cl"><Prose inline text={h.what} {known} apps={byName} />{#each h.steps ?? [] as n, j (j)}<button type="button" class="stp mono" onclick={() => toStep(n)}>step {n}</button>{/each}</span>
      </li>
    {/each}
    {#each ans?.unchecked ?? [] as w, i (i)}
      <li class="unchecked"><span class="st">Not checked</span><span class="cl"><Prose inline text={w} {known} apps={byName} /></span></li>
    {/each}
  </ul>
  {/if}
  {#if steps.length}<button type="button" class="lk2 tk-t" aria-expanded={techOpen} onclick={() => (tech = !techOpen)}>{techOpen ? "Hide technical detail" : "Show for technicians"}</button>{/if}

{#if techOpen && steps.length}
  <div class="tk-tech">
    <span class="cap2">Every step: {steps.length} API {steps.length === 1 ? "call" : "calls"}, recorded before they were served</span>
    <ol>
      {#each steps as st, i (i)}
        <li id="{t.name}-step-{i + 1}" class:hit={hit === i + 1}><span class="n mono">{i + 1}</span><time class="mono" datetime={st.at}>{stamp(st.at)}</time><code class="mono">{st.call}</code></li>
      {/each}
    </ol>
    <span class="cap2">What it was given</span>
    <pre class="mono" class:wrap={t.kind !== "package"}>{t.input || "nothing"}</pre>
    {#if f.entriesFailed}
      <p class="cap">The record is not readable now: {f.entriesFailed}</p>
    {:else if raw.length}
      <span class="cap2">The record, with the model</span>
      <ol class="raw">
        {#each raw as e, i (i)}
          <li>
            <time class="mono" datetime={e.at}>{stamp(e.at)}</time>
            {#if e.who === "call" && "name" in e}
              <details><summary><code class="mono">{e.name}</code> <span class="mono args">{e.args}</span>{#if e.output === null} <small>waiting</small>{/if}</summary>{#if e.output !== null}<pre class="mono wrap">{e.output || "empty"}</pre>{/if}</details>
            {:else if "text" in e}
              <span><b>{e.who}</b> {e.text}</span>
            {/if}
          </li>
        {/each}
      </ol>
    {/if}
  </div>
{/if}
</div>
{/if}
