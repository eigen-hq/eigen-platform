<script lang="ts">
  // What staff ask for, as one question for an admin (E-496): who, what for,
  // what a yes does. The rest (who gets in, what it gets, the room, what does
  // the job already) opens below, where something else can be picked instead.
  import { untrack } from "svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { mark } from "../lib/logos";
  import { facts, forWhom, names, pick, project, question, sourceOf, standing, wants, yes, type Request, type Source } from "../lib/request";
  import { itemPath } from "../lib/route";
  import Avatar from "../lib/ui/Avatar.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Grants from "./Grants.svelte";
  import RequestPeople from "./RequestPeople.svelte";

  type Instead = { catalog?: string; app?: string; source?: Source };

  let {
    request: r,
    apps,
    opened = false,
    ondecided,
  }: { request: Request; apps: Map<string, components["schemas"]["App"]>; opened?: boolean; ondecided: () => void } = $props();
  const uid = $props.id();
  let more = $state(untrack(() => opened));
  let busy = $state(false);
  let failed = $state("");
  let box = $state<HTMLTextAreaElement>();

  // Something else than the plan, and what the API says a yes with it does.
  let instead = $state.raw<Instead | null>(null);
  let preview = $state.raw<Request | null>(null);
  let other = $state("");
  const plan = $derived(instead ? preview?.plan : r.plan);
  const revision = $derived(instead ? preview?.revision : r.revision);
  const source = $derived(instead?.source);

  // Who gets in, as recommended until the admin picks; a reload keeps the
  // picks, a plan that changed starts over.
  let picked = $derived.by(() => {
    void revision;
    return untrack(() => plan?.access.filter((a) => a.recommended).map((a) => a.id) ?? []);
  });
  const ready = $derived(source ? true : !!plan && !plan.reading && (!plan.access.length || picked.length > 0));

  let wanted = 0;
  async function choose(next: Instead | null) {
    const mine = ++wanted;
    instead = next;
    preview = null;
    failed = "";
    if (!next || next.source) return;
    try {
      const got = must(await api.GET("/v0/requests/{id}", { params: { path: { id: r.id }, query: next.app ? { app: next.app } : { catalog: next.catalog } } }));
      if (mine === wanted) preview = got;
    } catch (e) {
      if (mine !== wanted) return;
      failed = e instanceof Error ? e.message : String(e);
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
  const person = $derived(r.people.find((p) => p.request === to) ?? r.people[0]!);
  function say(what: "ask" | "no", id = "", words = "") {
    saying = what;
    to = id;
    text = words;
    queueMicrotask(() => box?.focus());
  }

  async function decide(outcome: "yes" | "no" | "ask") {
    busy = true;
    failed = "";
    try {
      must(
        await api.POST("/v0/requests/{id}/decision", {
          params: { path: { id: outcome === "ask" ? person.request : r.id } },
          body: outcome === "yes" ? { outcome, ...(revision ? { revision } : {}), ...(plan?.access.length ? { access: picked } : {}), ...(instead ? { instead } : {}) } : { outcome, text: text.trim() },
        }),
      );
      saying = "";
      text = "";
      ondecided();
    } catch (e) {
      ondecided(); // it may have changed since: show what it is now
      if (instead && !instead.source) await choose(instead);
      failed = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  const first = $derived(r.people[0]!);
  const words = $derived(first.what || plan?.description || "");
  const tile = $derived(plan?.app ? (apps.get(plan.app) ?? { name: plan.app }) : undefined);
  const product = $derived(project(r.product ?? r.title));
  const weigh = $derived(facts(r, plan));
  const gets = $derived((plan?.gets ?? []).map((g) => ({ icon: g.wide ? ("globe" as const) : ("lock" as const), text: g.says, warn: g.wide })));
  // What could do it: the plan's own, then the catalog's others. What runs
  // already stands in its own line.
  const others = $derived(r.choices.filter((c) => c.name !== r.plan?.app && !r.same.some((x) => x.app === c.name)));
  const stands = $derived(standing(r));
</script>

<article class="slip" aria-label={question(r, plan)}>
  <div class="in">
    <div class="who">
      <Avatar name={first.username} size={30} />
      <span>
        <strong>{names(r)}</strong>
        <small>{r.waits ? wants(r) : stands.label}</small>
      </span>
    </div>
    <div class="what">
      {#if tile}<Logo app={tile} title={plan?.title} />{:else if mark([product])}<Logo keys={[product]} title={product} />{:else}<Logo app={{ name: "" }} title={r.title} icon="apps" />{/if}
      <span class="txt">
        <span class="head">{source ? `Set up ${project(source.url)}?` : question(r, plan)}</span>
        {#if words}<span class="why">{words}</span>{/if}
        {#if weigh.length}
          <span class="facts">{#each weigh as f (f.text)}<span class:warn={f.warn}><Icon name={f.icon} size={13} stroke={2} />{f.text}</span>{/each}</span>
        {/if}
      </span>
    </div>
    <div class="act">
      {#if !saying}
        {#if plan || source}<Button disabled={busy || !ready} onclick={() => decide("yes")}>{yes(source ? undefined : plan)}</Button>{:else}<Button disabled={busy} onclick={() => (more = true)}>Pick an app</Button>{/if}
        <Button kind="outline" disabled={busy} onclick={() => say("ask")}>Ask back</Button>
        <Button kind="outline" disabled={busy} onclick={() => say("no")}>Decline</Button>
        <Button kind="plain" aria-expanded={more} onclick={() => (more = !more)}>{more ? "Less" : "See details"}</Button>
      {/if}
    </div>
    {#if saying}
      <div class="wide say">
        {#if saying === "ask" && r.people.length > 1}
          <fieldset>
            <legend>Who should answer?</legend>
            {#each r.people as p (p.request)}<label><input type="radio" name="{uid}-to" value={p.request} checked={p === person} onchange={() => (to = p.request)} />{p.username}</label>{/each}
          </fieldset>
        {/if}
        <label class="field">{saying === "no" ? `Why not? ${names(r)} will read it.` : `What do you want to know from ${person.username}?`}
          <textarea bind:this={box} bind:value={text} maxlength={saying === "no" ? 1000 : 2000} rows="2" disabled={busy} placeholder={saying === "no" ? "e.g. We keep notes in BookStack. Try that first." : "e.g. How many people would use it?"}></textarea>
        </label>
        <div class="act">
          {#if saying === "no"}<Button kind="warn" disabled={busy || !text.trim()} onclick={() => decide("no")}>Decline</Button>{:else}<Button disabled={busy || !text.trim()} onclick={() => decide("ask")}>Send the question</Button>{/if}
          <Button kind="plain" disabled={busy} onclick={() => (saying = "")}>Not now</Button>
        </div>
      </div>
    {/if}
    {#if failed}<p class="fail wide" role="alert">{failed}</p>{/if}
    {#if r.failed}<p class="wide went"><Icon name="alert" size={14} stroke={2} /><span>The last try did not work out: {r.failed}</span></p>{/if}
    {#if more}
      <dl class="wide rest">
        <div><dt>Who asks</dt><dd><RequestPeople request={r} ask={(id) => say("ask", id)} /></dd></div>
        {#if r.same.length}
          <div>
            <dt>Does this already</dt>
            <dd class="stack">
              {#each r.same as s (s.app)}
                <div class="same">
                  <Logo app={apps.get(s.app) ?? { name: s.app }} title={s.title} size={28} />
                  <span><a href={itemPath("/apps", s.app)}>{s.title}</a><small>{s.open ? "They can open it already" : "It is closed to them"}</small></span>
                  {#if s.open}<Button kind="outline" size="sm" onclick={() => say("ask", "", `You can open ${s.title} already. Does it do what you need?`)}>Point them to it</Button>
                  {:else if instead?.app === s.app}<Button kind="plain" size="sm" onclick={() => choose(null)}>Back to what they asked for</Button>
                  {:else}<Button kind="outline" size="sm" onclick={() => choose({ app: s.app })}>Let them into this instead</Button>{/if}
                </div>
              {/each}
            </dd>
          </div>
        {/if}
        {#if r.found}
          <div>
            <dt>What Ops found</dt>
            <dd class="stack">
              <p>{r.found.summary}</p>
              {#each r.found.concerns as c (c)}<p class="con"><Icon name="alert" size={13} stroke={2} />{c}</p>{/each}
              {#if r.found.task}<a class="go" href={itemPath("/agents", r.found.task)}>How Ops got there<Icon name="right" size={13} stroke={2} /></a>{/if}
            </dd>
          </div>
        {/if}
        {#if r.kind === "app"}
          <div>
            <dt>What it would be</dt>
            <dd class="stack">
              {#if plan?.source || source}<p class="mono src">{(source ?? plan?.source)?.url}</p>{:else if plan?.description}<p>{plan.description}</p>{:else if !plan}<p>{instead ? "Looking at it" : "Nobody knows yet what would do this. Pick an app, or say where it comes from."}</p>{/if}
              {#if others.length || !r.plan}
                <div class="chips" role="group" aria-label="What to set up">
                  {#if r.plan}<button type="button" aria-pressed={!instead} onclick={() => choose(null)}>{r.plan.title}</button>{/if}
                  {#each others as c (c.name)}
                    <button type="button" aria-pressed={instead?.catalog === c.name} title={c.description} onclick={() => choose({ catalog: c.name })}><Logo app={{ name: c.name }} title={c.title} size={20} />{c.title}</button>
                  {/each}
                </div>
              {/if}
              <form class="from field" onsubmit={(e) => (e.preventDefault(), take())}>
                <label for="{uid}-from">From outside the catalog: a Git link or an image</label>
                <span><input id="{uid}-from" bind:value={other} placeholder="https://github.com/owner/app" autocomplete="off" spellcheck="false" /><Button kind="outline" size="sm" disabled={!sourceOf(other)} onclick={take}>Take this</Button></span>
              </form>
            </dd>
          </div>
        {/if}
        {#if source}
          <div><dt>What it gets</dt><dd>The platform reads it after your yes and prepares it. If it wants anything past itself, you are asked again before it runs.</dd></div>
          <div><dt>Who gets in</dt><dd>As they asked: {r.people.map((p) => `${p.username} ${forWhom(p)}`).join(", ")}.</dd></div>
        {/if}
        {#if gets.length}<div><dt>What it gets</dt><dd><Grants items={gets} /></dd></div>{/if}
        {#if plan?.room}<div><dt>Room</dt><dd class:con={!plan.room.fits}>{plan.room.says}</dd></div>{/if}
        {#if plan?.concerns.length}
          <div><dt>Good to know</dt><dd class="stack">{#each plan.concerns.filter((c) => c !== plan.room?.says) as c (c)}<p>{c}</p>{/each}</dd></div>
        {/if}
        {#if plan?.access.length}
          <div>
            <dt id="{uid}-in">Who gets in</dt>
            <dd class="stack" role="group" aria-labelledby="{uid}-in">
              {#each plan.access as a (a.id)}
                <label class="pick"><input type="checkbox" checked={picked.includes(a.id)} onchange={() => (picked = pick(picked, a.id))} /><span>{a.says}{#if a.opens?.length}<small>This also opens {a.opens.join(", ")} to them.</small>{/if}</span></label>
              {/each}
              {#if !picked.length}<p class="con">Pick who may open it.</p>{/if}
            </dd>
          </div>
        {/if}
        <!-- Read to the end, the yes is right here. -->
        {#if !saying && (plan || source)}<div><dt></dt><dd><Button disabled={busy || !ready} onclick={() => decide("yes")}>{yes(source ? undefined : plan)}</Button></dd></div>{/if}
      </dl>
    {/if}
  </div>
</article>

<style>
  /* Sized by the room it gets, as the approval slip. */
  .slip {
    container-type: inline-size;
    background: var(--color-surface);
  }
  .in {
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px 24px;
    padding: 20px 22px;
  }
  .who,
  .what {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }
  .what {
    gap: 14px;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-agent-ink);
  }
  .txt {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .head {
    display: block;
    font-size: 15px;
    font-weight: 500;
  }
  .why {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    margin-top: 2px;
    color: var(--color-text);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin-top: 8px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .facts > span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .facts .warn,
  .con {
    color: var(--color-warn-text);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    max-width: 236px;
  }
  .wide {
    grid-column: 2 / -1;
    margin: 0;
  }
  .say {
    display: grid;
    gap: 10px;
  }
  .say textarea {
    resize: vertical;
    font-family: inherit;
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin: 0;
    padding: 0;
    border: 0;
    font-size: 13px;
  }
  legend {
    float: left;
    margin-right: 16px;
    color: var(--color-text);
  }
  fieldset label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .went {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: 13px;
    color: var(--color-warn-text);
  }
  .went :global(svg) {
    flex: none;
    align-self: flex-start;
    margin-top: 3px;
  }
  /* A ledger of what there is to know, each line with its name on the left. */
  .rest {
    display: grid;
  }
  .rest > div {
    display: grid;
    grid-template-columns: 136px minmax(0, 1fr);
    gap: 4px 20px;
    padding: 14px 0;
    border-top: 1px solid var(--color-hairline);
  }
  .rest > div:last-child {
    padding-bottom: 0;
  }
  dt {
    padding-top: 1px;
    font-size: 13px;
    color: var(--color-muted);
  }
  dd {
    min-width: 0;
    margin: 0;
  }
  dd p {
    margin: 0;
    max-width: 68ch;
  }
  .stack {
    display: grid;
    gap: 8px;
    justify-items: start;
  }
  .con {
    display: flex;
    align-items: baseline;
    gap: 7px;
  }
  .src {
    font-size: 12.5px;
    overflow-wrap: anywhere;
  }
  .same {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .same span small,
  .pick small {
    display: block;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 8px;
    border: 1px solid var(--color-chip-line);
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-text);
    font-size: 13px;
  }
  .chips button:first-child:not(:has(:global(.logo))) {
    padding-left: 12px;
  }
  .chips button:hover {
    color: var(--color-ink);
  }
  .chips [aria-pressed="true"] {
    border-color: var(--color-ink);
    color: var(--color-ink);
    font-weight: 500;
  }
  .from {
    width: min(100%, 460px);
  }
  .from span {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .from input {
    flex: 1;
    min-width: 0;
  }
  .pick {
    display: flex;
    align-items: baseline;
    gap: 9px;
  }
  @container (max-width: 760px) {
    .in {
      grid-template-columns: minmax(0, 1fr);
    }
    .act {
      max-width: none;
    }
    .wide {
      grid-column: 1;
    }
    .rest > div {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
