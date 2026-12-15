<script lang="ts">
  // One request a colleague made (E-496), as a sheet or under Changes: who
  // asks and in which words, and while an admin may decide it the yes, a
  // question back or a no, with what else could do the job one row below.
  // Once decided: its way from asked to ready, and where to look on.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { forWhom, open, pick, project, sourceOf, standing, wants, yes, type Request, type Source } from "../../lib/request";
  import { itemPath } from "../../lib/route";
  import { initials } from "../../lib/team";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import UpdateFlow from "../../ds/viz/UpdateFlow.svelte";

  type App = components["schemas"]["App"];
  type Instead = { catalog?: string; app?: string; source?: Source };

  // seen counts the page's reloads: each reads the request anew.
  let {
    id,
    apps,
    seen = 0,
    admin = true,
    nameFor = (u: string) => u,
    onchange,
  }: { id: string; apps: Map<string, App>; seen?: number; admin?: boolean; /** A person's name for their username. */ nameFor?: (username: string) => string; onchange: () => void } = $props();
  const who = (r: Request) => {
    const n = [...new Set(r.people.map((p) => nameFor(p.username)))];
    return n.length < 3 ? n.join(" and ") : `${n[0]} and ${n.length - 1} others`;
  };

  let r = $state.raw<Request | null>(null);
  let failed = $state<unknown>(null);
  let current = "";
  async function load() {
    const want = id;
    try {
      const got = must(await api.GET("/v0/requests/{id}", { params: { path: { id: want } } }));
      if (want === current) (r = got), (failed = null);
    } catch (e) {
      if (want === current) failed = e;
    }
  }
  $effect(() => {
    void seen;
    current = id;
    untrack(load);
  });

  // Something else than the plan, and what the API says a yes with it does.
  let instead = $state.raw<Instead | null>(null);
  let preview = $state.raw<Request | null>(null);
  let other = $state("");
  const plan = $derived(instead ? preview?.plan : r?.plan);
  const revision = $derived(instead ? preview?.revision : r?.revision);
  // Who gets in, as recommended until the admin picks; a plan that changed starts over.
  let picked = $derived.by(() => {
    void revision;
    return untrack(() => plan?.access.filter((a) => a.recommended).map((a) => a.id) ?? []);
  });
  const ready = $derived(!!plan && !plan.reading && (!plan.access.length || picked.length > 0));

  let busy = $state(false);
  let wrong = $state<{ error: unknown; again: () => void } | null>(null);
  let wanted = 0;
  async function choose(next: Instead | null) {
    const mine = ++wanted;
    instead = next;
    preview = null;
    wrong = null;
    if (!next || !r) return;
    const from = next.source;
    const query = from ? (from.kind === "git" ? { git: from.url } : { image: from.url }) : next.app ? { app: next.app } : { catalog: next.catalog };
    try {
      const got = must(await api.GET("/v0/requests/{id}", { params: { path: { id: r.id }, query } }));
      if (mine === wanted) preview = got;
    } catch (e) {
      if (mine !== wanted) return;
      wrong = { error: e, again: () => choose(next) };
      instead = null;
    }
  }
  function take() {
    const from = sourceOf(other);
    if (from) choose({ source: from });
  }

  // A question or a no needs words: the person reads them as they are.
  let saying = $state<"" | "ask" | "no">("");
  let text = $state("");
  let to = $state("");
  let box = $state<HTMLTextAreaElement>();
  const person = $derived(r?.people.find((p) => p.request === to) ?? r?.people[0]);
  function say(what: "ask" | "no", who = "", words = "") {
    saying = what;
    to = who;
    text = words;
    queueMicrotask(() => box?.focus());
  }

  async function decide(outcome: "yes" | "no" | "ask") {
    if (!r || !person) return;
    busy = true;
    wrong = null;
    try {
      must(
        await api.POST("/v0/requests/{id}/decision", {
          params: { path: { id: outcome === "ask" ? person.request : r.id } },
          body: outcome === "yes" ? { outcome, ...(revision ? { revision } : {}), ...(plan?.access.length ? { access: picked } : {}), ...(instead ? { instead } : {}) } : { outcome, text: text.trim() },
        }),
      );
      saying = "";
      text = "";
      instead = null;
    } catch (e) {
      wrong = { error: e, again: () => decide(outcome) };
    } finally {
      // It may have changed either way: show what it is now.
      await load();
      onchange();
      busy = false;
    }
  }

  const appMark = (name: string) => {
    const a = apps.get(name);
    return mark(a ? logoKeys(a) : [name]);
  };
  const tile = $derived(plan?.app ? appMark(plan.app) : r ? mark([project(r.product ?? r.title)]) : undefined);
  const others = $derived(r ? r.choices.filter((c) => c.name !== r!.plan?.app && !r!.same.some((x) => x.app === c.name)) : []);
  const via = (v?: string) => (v === "assistant" ? " through their assistant" : v?.startsWith("app/") ? ` in ${v.slice(4)}` : "");
  const day = (d: string) => new Date(`${d}T12:00:00`).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

  // The way of a request up to where it stands: the last step is where it is.
  const steps = $derived.by(() => {
    if (!r) return [];
    const asked = { icon: "chat" as const, title: "Asked", note: `${who(r)}, ${ago(r.createdAt)}` };
    const d = r.decision;
    if (r.state === "declined") return [asked, { icon: "x" as const, title: "Declined", note: d ? `by ${d.by}, ${ago(d.at)}` : "" }];
    if (r.state === "withdrawn") return [asked, { icon: "undo" as const, title: "Taken back", note: ago(r.changedAt) }];
    const yesd = { icon: "check" as const, title: "Approved", note: d ? `by ${d.by}, ${ago(d.at)}` : "" };
    if (r.state === "approved" || r.state === "setup") return [asked, yesd, { icon: "tools" as const, title: "Being set up", note: "the platform does it now" }];
    return [asked, yesd, { icon: "tools" as const, title: "Set up", note: "by the platform" }, { icon: "apps" as const, title: "Ready", note: r.app?.title || r.app?.name || "open for them" }];
  });
</script>

{#if failed && !r}
  <Failure error={failed} doing="reading the request" onretry={load} />
{:else if !r}
  <p class="wait">Reading the request …</p>
{:else}
  {@const s = standing(r)}
  {@const deciding = open(r) && admin}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">{who(r)} {wants(r)}, {ago(r.createdAt)}</span>
      <span class="ap-z"><span class="zs {s.tone}"><i></i>{s.label}</span>{#if r.decision && !deciding}<span>{r.decision.by} said {r.decision.outcome}</span>{/if}</span>
    </div>
    <span class="ap-a">
      {#if deciding && !saying}
        <button class="b" disabled={busy} onclick={() => say("no")}>Decline</button>
        {#if plan}<button class="b p" disabled={busy || !ready} onclick={() => decide("yes")}>{yes(plan)}</button>{/if}
      {:else if r.state === "ready" && r.app?.url}
        <a class="b p" href={r.app.url} target="_blank" rel="noreferrer">Open<Icon name="go" size={14} /></a>
      {/if}
    </span>
  </div>

  {#if wrong}<Failure error={wrong.error} onretry={wrong.again} />{/if}
  {#if r.failed}<p class="said bad"><Icon name="warn" size={14} />The last try did not work out: {r.failed}</p>{/if}

  {#if saying}
    <form class="say" onsubmit={(e) => (e.preventDefault(), decide(saying === "no" ? "no" : "ask"))}>
      {#if saying === "ask" && r.people.length > 1}
        <div class="chips" role="group" aria-label="Who should answer">
          {#each r.people as p (p.request)}<button type="button" class:on={p === person} aria-pressed={p === person} onclick={() => (to = p.request)}>{nameFor(p.username)}</button>{/each}
        </div>
      {/if}
      <textarea bind:this={box} bind:value={text} maxlength={saying === "no" ? 1000 : 2000} rows="2" disabled={busy} aria-label={saying === "no" ? "Why not" : "Your question"} placeholder={saying === "no" ? `Why not? ${who(r)} will read it.` : `What do you want to know from ${person ? nameFor(person.username) : ""}?`}></textarea>
      <span class="acts"><button class="b p sm" disabled={busy || !text.trim()}>{saying === "no" ? "Decline" : "Send the question"}</button><button type="button" class="b sm" disabled={busy} onclick={() => (saying = "")}>Not now</button></span>
    </form>
  {/if}

  {#if !deciding}<UpdateFlow {steps} />{/if}

  <div class="blk two">
    {#each r.people as p (p.request)}
      <Row title={nameFor(p.username)} note="{forWhom(p)}{p.until ? `, needed by ${day(p.until)}` : ''}, {ago(p.at)}{via(p.via)}">
        {#snippet lead()}<span class="fa">{initials(nameFor(p.username))}</span>{/snippet}
        {#snippet trail()}{#if deciding && !saying}<button class="b sm" onclick={() => say("ask", p.request)}>Ask back</button>{/if}{/snippet}
      </Row>
      <div class="talk">
        {#if p.what}<p class="q">“{p.what}”</p>{:else}<p class="none">No words of their own.</p>{/if}
        {#each p.messages as m, i (i)}<p class:ours={m.from === "admin"}><b>{m.name}</b>{m.text}</p>{/each}
        {#if p.state === "question"}<p class="none">The answer is still to come.</p>{/if}
      </div>
    {/each}

    {#if deciding}
      {#each r.same as x (x.app)}
        <Row title="{x.title} does this already" note={x.open ? "they can open it now" : "it is closed to them"}>
          {#snippet lead()}<AppIcon title={x.title} mark={appMark(x.app)} size={32} />{/snippet}
          {#snippet trail()}
            {#if x.open}<button class="b sm" onclick={() => say("ask", "", `You can open ${x.title} already. Does it do what you need?`)}>Point them to it</button>
            {:else if instead?.app === x.app}<button class="b sm" onclick={() => choose(null)}>Back to their wish</button>
            {:else}<button class="b sm" onclick={() => choose({ app: x.app })}>Open this instead</button>{/if}
          {/snippet}
        </Row>
      {/each}
      {#if r.found}
        {@const f = r.found}
        <Row title="What Ops found" note={f.summary}>
          {#snippet lead()}<Mascot mood="neutral" size={32} ring />{/snippet}
          {#snippet trail()}{#if f.task}<a class="lk" href={itemPath("/agents", f.task)}>How ›</a>{/if}{/snippet}
        </Row>
        {#each f.concerns as c (c)}<Row icon="warn" title="Ops says" note={c} />{/each}
      {/if}
      {#if r.kind === "app"}
        <Row title={plan ? plan.title : "Nothing picked yet"} note={plan?.reading ? "the platform still reads it" : plan?.description || (plan?.source ? (plan.source.kind === "git" ? "from a Git repository" : "from a container image") : instead ? "looking at it …" : "pick what does it, or name where it comes from")}>
          {#snippet lead()}<AppIcon title={plan?.title ?? r!.title} mark={tile} size={32} />{/snippet}
        </Row>
        {#if others.length || !r.plan}
          <div class="pline chips" role="group" aria-label="What to set up">
            {#if r.plan}<button type="button" class:on={!instead} aria-pressed={!instead} onclick={() => choose(null)}>{r.plan.title}</button>{/if}
            {#each others as c (c.name)}
              <button type="button" class:on={instead?.catalog === c.name} aria-pressed={instead?.catalog === c.name} title={c.description} onclick={() => choose({ catalog: c.name })}><AppIcon title={c.title} mark={mark([c.name])} size={18} />{c.title}</button>
            {/each}
          </div>
        {/if}
        <form class="pline from" onsubmit={(e) => (e.preventDefault(), take())}>
          <input bind:value={other} placeholder="Or a Git link or an image from outside the catalog" aria-label="A Git link or an image from outside the catalog" autocomplete="off" spellcheck="false" />
          <button class="b sm" disabled={!sourceOf(other)}>Take this</button>
        </form>
      {/if}
      {@const wide = (plan?.gets ?? []).filter((g) => g.wide)}
      {@const inside = (plan?.gets ?? []).filter((g) => !g.wide)}
      {#if wide.length}<Row icon="globe" title="Reaches out" note={wide.map((g) => g.says).join(" · ")} />{/if}
      {#if inside.length}<Row icon="lock" title="Keeps to itself" note={inside.map((g) => g.says).join(" · ")} />{/if}
      {#if plan?.room}<Row icon="server" title={plan.room.fits ? "There is room" : "There is no room"} note={plan.room.says} />{/if}
      {#each (plan?.concerns ?? []).filter((c) => c !== plan?.room?.says) as c (c)}<Row icon="info" title="Good to know" note={c} />{/each}
      {#if plan?.access.length}
        {@const also = [...new Set(plan.access.filter((a) => picked.includes(a.id)).flatMap((a) => a.opens ?? []))]}
        <Row icon="team" title="Who gets in" note={!picked.length ? "pick who may open it" : also.length ? `this also opens ${also.join(", ")} to them` : "tap to change"} />
        <div class="pline chips" role="group" aria-label="Who gets in">
          {#each plan.access as a (a.id)}
            {@const on = picked.includes(a.id)}
            <button type="button" class:on aria-pressed={on} title={a.opens?.length ? `This also opens ${a.opens.join(", ")}` : undefined} onclick={() => (picked = pick(picked, a.id))}>{#if on}<Icon name="check" size={12} />{/if}{a.says}</button>
          {/each}
        </div>
      {/if}
    {:else}
      {#if r.decision?.why}<Row icon="chat" title={r.state === "declined" ? "Why not" : "Why"} note={r.decision.why} />{/if}
      {#if r.decision}<Row icon="check" title="Decided by {r.decision.by}" note={full(r.decision.at)} />{/if}
      {#if r.app && apps.has(r.app.name)}
        {@const a = r.app}
        <Row title={a.title || a.name} note="the app it became" href={itemPath("/apps", a.name)}>
          {#snippet lead()}<AppIcon title={a.title || a.name} mark={appMark(a.name)} size={32} />{/snippet}
          {#snippet trail()}<Icon name="go" size={14} />{/snippet}
        </Row>
      {/if}
      {#if r.deploy}
        <Row icon="tools" title="How it was set up" note="each step, with its checks" href={itemPath("/deploys", r.deploy)}>{#snippet trail()}<Icon name="go" size={14} />{/snippet}</Row>
      {:else if r.change}
        <Row icon="log" title="The change that carried it out" note="with its backup and checks" href={itemPath("/changes", r.change)}>{#snippet trail()}<Icon name="go" size={14} />{/snippet}</Row>
      {/if}
    {/if}
  </div>

  <Tech cells={[["Reference", r.id], ["Kind", r.kind], ...(plan?.source ? [["Source", plan.source.url] as [string, string]] : []), ["Changed", full(r.changedAt)]]} />
{/if}

<style>
  .wait {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .ap-h {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    margin: 0 0 var(--s3);
  }
  .ap-s {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .ap-n {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ap-z {
    display: flex;
    align-items: center;
    gap: 6px 12px;
    flex-wrap: wrap;
    font-size: var(--t-sm);
  }
  .ap-a {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .ap-a a.b {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    text-decoration: none;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }
  .zs.warn i {
    background: var(--warn);
  }
  .zs.neutral i {
    background: color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .zs.agent i {
    background: var(--link);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .said.bad :global(svg) {
    color: var(--warn);
  }
  .say {
    display: grid;
    gap: 8px;
    margin: 0 0 var(--s3);
  }
  .say textarea {
    resize: vertical;
    padding: 10px 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .acts {
    display: flex;
    gap: 6px;
  }
  .blk {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .blk :global(.prow .mt.neu) {
    background: var(--surface);
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
    color: var(--ink);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .talk {
    display: grid;
    gap: 6px;
    padding: 0 0 12px 44px;
    font-size: var(--t-sm);
  }
  .talk p {
    margin: 0;
    max-width: 60ch;
    white-space: pre-line;
    overflow-wrap: anywhere;
    color: var(--t2);
  }
  .talk .q,
  .talk .ours {
    color: var(--ink);
  }
  .talk b {
    margin-right: 8px;
    font-weight: 600;
    color: var(--mute);
  }
  .none {
    color: var(--mute);
  }
  .chips {
    gap: 6px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    padding: 4px 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 500;
    text-align: left;
    cursor: pointer;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .from input {
    flex: 1;
    min-width: 0;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
  }
  @media (max-width: 520px) {
    .ap-h {
      grid-template-columns: minmax(0, 1fr);
    }
    .ap-a {
      justify-content: flex-start;
    }
    .two :global(.prow) {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .two :global(.prow .tr) {
      grid-column: 2;
      justify-self: start;
    }
    .talk {
      padding-left: 0;
    }
  }
</style>
