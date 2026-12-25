<script lang="ts">
  // One request a colleague made (E-496, E-577), as a sheet or under
  // Changes: the people, the thing they want and what comes with it as one
  // picture that follows every pick, their words, and the yes, the no or a
  // question back with what each does. Once decided: its way from asked to
  // ready, and where to look on.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { visit } from "../../lib/visit";
  import { forWhom, open, pick, project, sourceOf, standing, yes, type Request, type Source } from "../../lib/request";
  import { itemPath } from "../../lib/route";
  import { initials, nameOf, peopleOf, type User } from "../../lib/team";
  import { ago, dayIn } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { quoted } from "../backups/backups";
  import Prose from "../../lib/ui/Prose.svelte";
  import { groupName } from "../../lib/groupname";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Kit from "../../ds/viz/Kit.svelte";
  import { reaches, roomOf, thingsOf } from "./gets";

  type App = components["schemas"]["App"];
  type Instead = { catalog?: string; app?: string; source?: Source };

  // seen counts the page's reloads: each reads the request anew.
  let {
    id,
    apps,
    seen = 0,
    admin,
    users,
    onchange,
  }: { id: string; apps: Map<string, App>; seen?: number; admin: boolean; /** The accounts, where the page has them; read here otherwise. */ users?: User[]; onchange: () => void } = $props();

  let r = $state.raw<Request | null>(null);
  let read = $state.raw<User[]>([]);
  let failed = $state<unknown>(null);
  let current = "";
  async function load(from = api) {
    const want = id;
    try {
      const got = must(await from.GET("/v0/requests/{id}", { params: { path: { id: want } } }));
      if (want === current) (r = got), (failed = null);
    } catch (e) {
      if (want === current) failed = e;
    }
  }
  // The page makes one per request ({#key}), so the first read is this request's first.
  const reload = visit(load);
  $effect(() => reload.stop);
  $effect(() => {
    void seen;
    current = id;
    untrack(reload.run);
  });
  // Without the accounts the usernames stand in for the names.
  $effect(() => {
    if (!users) api.GET("/v0/users").then((x) => (read = x.data ?? []), () => (read = []));
  });
  const all = $derived(users ?? read);
  const nameFor = (username: string) => all.find((u) => u.username === username)?.name || username;
  const firstOf = (username: string) => nameFor(username).split(/\s+/)[0]!;
  const askers = $derived([...new Set(r?.people.map((p) => p.username) ?? [])]);
  const who = $derived(askers.length < 3 ? askers.map(firstOf).join(" and ") : `${firstOf(askers[0]!)} and ${askers.length - 1} others`);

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

  // Whom each way in lets in, as faces; the word beside them says it short.
  const staff = $derived(peopleOf(all).filter((u) => u.active && !u.machine && !u.guest));
  function way(a: { id: string; says: string }): { name: string; short?: string; icon: IconName; people: string[] } {
    const [k, g = ""] = a.id.split(/:(.*)/s);
    if (k === "everyone") return { name: "Everyone", icon: "team", people: staff.map(nameOf) };
    if (k === "people") return { name: `Only ${who}`, short: who, icon: "user", people: askers.map(nameFor) };
    if (k === "join") return { name: askers.length > 1 ? `${who} join ${groupName(g)}` : `${who} joins ${groupName(g)}`, icon: "user", people: askers.map(nameFor) };
    if (k === "group") return { name: groupName(g), icon: "team", people: staff.filter((u) => u.groups.includes(g)).map(nameOf) };
    return { name: a.says, icon: "user", people: [] };
  }
  const ways = $derived((plan?.access ?? []).filter((a) => picked.includes(a.id)));
  const inside = $derived([...new Set(ways.flatMap((a) => way(a).people))]);
  const also = $derived([...new Set(ways.flatMap((a) => a.opens ?? []))]);
  const gotIn = $derived(ways.length === 1 ? way(ways[0]!).name : ways.length ? ways.filter((a) => a.id !== "people" || !ways.some((x) => x.id.startsWith("join:"))).map(way).map((w) => w.short ?? w.name).join(", ") : plan?.access.length ? "Nobody yet" : who);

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
  function say(what: "ask" | "no", whom = "", words = "") {
    saying = what;
    to = whom;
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
      if (outcome === "yes") moment.show("happy", `${plan?.title ?? r.title} is on its way`);
      saying = "";
      text = "";
      instead = null;
    } catch (e) {
      wrong = { error: e, again: () => decide(outcome) };
      moment.show("sorry");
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
  const via = (v?: string) => (v === "assistant" ? ", through their assistant" : v?.startsWith("app/") ? `, in ${v.slice(4)}` : "");
  const until = $derived(r?.people.map((p) => p.until).filter(Boolean).sort()[0]);
  const day = (d: string) => new Date(`${d}T12:00:00`).toLocaleDateString("en", { day: "numeric", month: "long" });
  const full = (iso: string) => new Date(iso).toLocaleString("en-GB", { weekday: "short", day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });
  // What a yes does, in words at the button.
  const does = $derived(
    !plan ? ""
    : plan.way === "access" ? `${inside.length > 1 ? "They open" : `${who} opens`} it from the next sign-in.`
    : plan.way === "share" ? "I set up one for the company. Theirs stays as it is."
    : `I set it up and tell ${who}. Undo removes it.`,
  );

  // The way of a request up to where it stands: the last stop is where it is.
  const stops = $derived.by((): { icon: IconName; title: string; note: string; now?: boolean }[] => {
    if (!r) return [];
    const asked = { icon: "chat" as const, title: "Asked", note: ago(r.createdAt) };
    const d = r.decision;
    if (r.state === "declined") return [asked, { icon: "x", title: "Declined", note: d ? ago(d.at) : "" }];
    if (r.state === "withdrawn") return [asked, { icon: "undo", title: "Taken back", note: ago(r.changedAt) }];
    if (open(r)) return [asked, { icon: "todo", title: r.state === "question" && !r.preparing ? "Waits for an answer" : standing(r).label, note: "", now: true }];
    const going = r.state === "approved" || r.state === "setup";
    return [asked, { icon: "check", title: "Approved", note: d ? ago(d.at) : "" }, { icon: "tools", title: going ? "Setting up" : "Set up", note: "", now: going }, ...(going ? [] : [{ icon: "apps" as const, title: "Ready", note: ago(r.changedAt) }])];
  });
</script>

{#if failed && !r}
  <Failure error={failed} doing="reading the request" onretry={() => load()} />
{:else if !r}
  <p class="wait">Reading the request …</p>
{:else}
  {@const deciding = open(r) && admin}
  <div class="rq">
    {#if deciding && plan}
      <Kit title={plan.title} logo={tile} address={plan.title} people={inside} who={gotIn} things={thingsOf(plan)} copied={plan.way !== "access" && plan.gets.some((g) => !g.wide)} />
    {:else if deciding}
      <div class="what"><span class="fs">{#each askers.slice(0, 3) as u (u)}<i class="fa" data-i={initials(nameFor(u))}></i>{/each}</span><Thread state="rest" dashed /><span class="q"><Icon name={instead ? "search" : "apps"} size={26} /></span></div>
    {:else}
      <div class="what">
        <span class="fs">{#each askers.slice(0, 3) as u (u)}<i class="fa" data-i={initials(nameFor(u))}></i>{/each}</span><Thread state={r.state === "ready" ? "works" : "rest"} dashed={r.state !== "ready"} />
        <AppIcon title={r.app?.title ?? r.plan?.title ?? r.title} mark={r.app ? appMark(r.app.name) : tile} size={76} state={r.state === "approved" || r.state === "setup" ? "new" : ""} />
      </div>
      <ol>{#each stops as s, i (s.title)}<li class:now={s.now} class:no={s.icon === "x" || s.icon === "undo"}>{#if i}<span class="wr"><Thread state={s.now ? "works" : "rest"} /></span>{/if}<i><Icon name={s.icon} size={18} /></i><b>{s.title}</b><small>{s.note}</small></li>{/each}</ol>
    {/if}

    {#if wrong}<Failure error={wrong.error} onretry={wrong.again} />{/if}
    {#if r.failed}<Failure error={quoted("The last try did not work out.", r.failed)} doing="carrying out this request" />{/if}

    <div class="talk">
      {#each r.people as p (p.request)}
        <div class="m">
          <i class="fa" data-i={initials(nameFor(p.username))}></i>
          <div><small>{firstOf(p.username)}, {forWhom(p)}{via(p.via)}, {ago(p.at)}</small>{#if p.what}<q>{p.what}</q>{/if}</div>
          {#if deciding && !saying}<button class="b sm" onclick={() => say("ask", p.request)}>Ask back</button>{/if}
        </div>
        {#each p.messages as m, i (i)}<div class="m" class:ours={m.from === "admin"}><i class="fa" data-i={initials(nameFor(m.name))}></i><div><small>{firstOf(m.name)}</small><q>{m.text}</q></div></div>{/each}
        {#if p.state === "question"}<div class="m"><i class="fa" data-i={initials(nameFor(p.username))}></i><div><q class="wt" aria-label="{firstOf(p.username)} has not answered yet"><i></i><i></i><i></i></q></div></div>{/if}
      {/each}
      {#if r.decision?.why}<div class="m ours"><i class="fa" data-i={initials(nameFor(r.decision.by))}></i><div><small>{firstOf(r.decision.by)}</small><q>{r.decision.why}</q></div></div>{/if}
      {#if deciding && r.found}
        <div class="m"><Mascot mood="happy" size={40} ring /><div><small>What Ops found</small><q><Prose inline text={r.found.summary} /></q>{#each r.found.concerns as c (c)}<q class="but"><Prose inline text={c} /></q>{/each}</div>{#if r.found.task}<a class="b sm" href={itemPath("/agents", r.found.task)}>How</a>{/if}</div>
      {/if}
    </div>

    {#if deciding}
      {#each r.same as x (x.app)}
        <div class="same">
          <AppIcon title={x.title} mark={appMark(x.app)} size={40} /><b>{x.title} does this already</b>
          {#if x.open}<button class="b sm" onclick={() => say("ask", "", `You can open ${x.title} already. Does it do what you need?`)}>Point them to it</button>
          {:else if instead?.app === x.app}<button class="b sm" onclick={() => choose(null)}>Back to their wish</button>
          {:else}<button class="b sm" onclick={() => choose({ app: x.app })}>Open this instead</button>{/if}
        </div>
      {/each}

      {#if r.kind === "app"}
        <div class="or" role="group" aria-label="What to set up">
          {#if r.plan}<button type="button" class:on={!instead} aria-pressed={!instead} onclick={() => choose(null)}><AppIcon title={r.plan.title} mark={r.plan.app ? appMark(r.plan.app) : mark([project(r.product ?? r.title)])} size={40} /><span>{r.plan.title}</span></button>{/if}
          {#each others as c (c.name)}<button type="button" class:on={instead?.catalog === c.name} aria-pressed={instead?.catalog === c.name} title={c.description} onclick={() => choose({ catalog: c.name })}><AppIcon title={c.title} mark={mark([c.name])} size={40} /><span>{c.title}</span></button>{/each}
          <details open={!r.plan && !others.length ? true : undefined}>
            <summary>Something else</summary>
            <form onsubmit={(e) => (e.preventDefault(), take())}>
              <input bind:value={other} placeholder="A Git link or an image" aria-label="A Git link or an image from outside the catalog" autocomplete="off" spellcheck="false" />
              <button class="b sm" disabled={!sourceOf(other)}>Take this</button>
            </form>
          </details>
        </div>
      {/if}

      {#if plan}
        {#if plan.access.length}
          <div class="ways" role="group" aria-label="Who gets in">
            {#each plan.access as a (a.id)}
              {@const w = way(a)}
              {@const on = picked.includes(a.id)}
              <button type="button" class:on aria-pressed={on} onclick={() => (picked = pick(picked, a.id))}>
                <span class="fs">{#each w.people.slice(0, 4) as n (n)}<i class="fa" data-i={initials(n)}></i>{:else}<i class="fa"><Icon name={w.icon} size={14} /></i>{/each}{#if w.people.length > 4}<em>+{w.people.length - 4}</em>{/if}</span>{w.name}
              </button>
            {/each}
          </div>
        {/if}
        {#if also.length}<p class="warn"><Icon name="info" size={14} />This also opens {also.join(", ")} to {who}.</p>{/if}
        {#if plan.room}
          {@const bars = roomOf(plan.room.says)}
          {#if plan.room.fits && bars.length}
            <div class="room">{#each bars as x (x.what)}<span><small>{x.what === "memory" ? "Memory" : "Disk"}</small><Bar pct={x.share * 100} label="{x.takes} of {x.free} {x.what} free" /><small>{x.takes} of {x.free}</small></span>{/each}</div>
          {:else if !plan.room.fits}<p class="warn bad"><Icon name="server" size={14} />{plan.room.says}</p>{/if}
        {/if}
        {#each [...reaches(plan), ...plan.concerns.filter((c) => c !== plan.room?.says)] as c (c)}<p class="warn"><Icon name="info" size={14} />{c}</p>{/each}
      {/if}

      {#if saying}
        <form class="say" onsubmit={(e) => (e.preventDefault(), decide(saying === "no" ? "no" : "ask"))}>
          {#if saying === "ask" && r.people.length > 1}
            <div class="to" role="group" aria-label="Who should answer">{#each r.people as p (p.request)}<button type="button" class:on={p === person} aria-pressed={p === person} onclick={() => (to = p.request)}>{firstOf(p.username)}</button>{/each}</div>
          {/if}
          <textarea bind:this={box} bind:value={text} maxlength={saying === "no" ? 1000 : 2000} rows="2" disabled={busy} aria-label={saying === "no" ? `Why not? ${who} will read it` : "Your question"} placeholder={saying === "no" ? `Why not? ${who} will read it.` : `What do you want to know, ${person ? firstOf(person.username) : ""}?`}></textarea>
          <span class="acts"><button class="b p" disabled={busy || !text.trim()}>{saying === "no" ? "Decline" : "Send the question"}</button><button type="button" class="b" disabled={busy} onclick={() => (saying = "")}>Not now</button></span>
        </form>
      {:else}
        <div class="go">
          {#if plan}<button class="b p" disabled={busy || !ready} onclick={() => decide("yes")}>{busy ? "…" : plan.reading ? "Still reading it" : yes(plan)}</button>{/if}
          <button class="b" disabled={busy} onclick={() => say("no")}>No</button>
          <span>{plan ? (ready ? does : plan.reading ? "" : "Pick who gets in.") : instead ? "Looking at it …" : "Pick what does it."}{#if until}{" "}<b>Needed by {dayIn(until)}.</b>{/if}</span>
        </div>
      {/if}
    {:else}
      <div class="go">
        {#if r.state === "ready" && r.app?.url}<a class="b p" href={r.app.url} target="_blank" rel="noreferrer">Open<Icon name="go" size={14} /></a>{/if}
        {#if r.app && apps.has(r.app.name)}<a class="b" href={itemPath("/apps", r.app.name)}>Its page</a>{/if}
        {#if r.deploy}<a class="b" href={itemPath("/deploys", r.deploy)}>How it was set up</a>{:else if r.change}<a class="b" href={itemPath("/changes", r.change)}>The change</a>{/if}
      </div>
    {/if}

    <Tech cells={[["Reference", r.id], ["Kind", r.kind], ...(plan?.source ? [["Source", plan.source.url] as [string, string]] : []), ...(r.decision ? [["Decided", `${r.decision.outcome} by ${r.decision.by}, ${full(r.decision.at)}`] as [string, string]] : []), ["Changed", full(r.changedAt)]]} />
  </div>
{/if}

<style>
  .wait {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .rq {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
  }
  .fs {
    display: inline-flex;
    align-items: center;
  }
  .fs em {
    margin-left: 4px;
    font-style: normal;
    font-size: var(--t-cap);
    opacity: 0.7;
  }
  .fa {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    flex: none;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    color: var(--ink);
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .what {
    display: grid;
    grid-template-columns: auto minmax(40px, 110px) auto;
    align-items: center;
    justify-content: center;
    gap: 14px;
    padding: var(--s8) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .what .fa {
    width: 60px;
    height: 60px;
    font-size: var(--t-lead);
    box-shadow: 0 0 0 3px var(--bg-page);
  }
  .what .fa + .fa {
    margin-left: -16px;
  }
  ol .wr {
    position: absolute;
    right: calc(50% + 28px);
    width: calc(100% - 56px);
    top: 21px;
    display: flex;
  }
  .q {
    display: grid;
    place-items: center;
    width: 76px;
    height: 76px;
    border-radius: 17px;
    background: var(--surface);
    color: var(--mute);
  }
  ol {
    display: flex;
    justify-content: space-between;
    margin: 0;
    padding: 0 var(--s4);
    list-style: none;
  }
  ol li {
    position: relative;
    flex: 1;
    display: grid;
    justify-items: center;
    gap: 4px;
    text-align: center;
  }
  ol i {
    display: grid;
    place-items: center;
    width: 42px;
    height: 42px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  ol .now i {
    background: var(--surface);
    color: var(--ink);
    box-shadow: 0 0 0 4px color-mix(in oklch, var(--g2) 30%, transparent);
  }
  ol .no i {
    background: var(--bg-page);
    color: var(--mute);
  }
  ol b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  ol small,
  .m small,
  .room small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .talk {
    display: grid;
    gap: var(--s3);
  }
  .m {
    display: flex;
    align-items: flex-end;
    gap: 10px;
  }
  .m > div {
    display: grid;
    gap: 4px;
    justify-items: start;
    min-width: 0;
  }
  .m small {
    padding: 0 14px;
  }
  .m .b {
    flex: none;
    align-self: flex-end;
    margin: 0 0 5px;
    text-decoration: none;
  }
  .m q {
    max-width: 56ch;
    padding: 10px 14px;
    border-radius: 18px 18px 18px 4px;
    background: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.45;
    quotes: none;
    white-space: pre-line;
    overflow-wrap: anywhere;
  }
  /* The answer is still to come. */
  .m .wt {
    display: flex;
    gap: 5px;
    padding: 14px;
  }
  .wt i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--mute);
  }
  .m .but {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  .ours {
    flex-direction: row-reverse;
  }
  .ours > div {
    justify-items: end;
  }
  .ours q {
    border-radius: 18px 18px 4px 18px;
    background: var(--ink);
    color: var(--bg-page);
  }
  .same {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1.5px var(--warn);
    font-size: var(--t-sm);
  }
  .same b {
    flex: 1 1 140px;
    font-weight: 600;
  }
  .or,
  .ways,
  .to {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .or > button {
    display: grid;
    justify-items: center;
    gap: 6px;
    width: 92px;
    padding: 12px 4px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    font-size: var(--t-cap);
    font-weight: 600;
    cursor: pointer;
  }
  .or > button.on {
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  details {
    flex: 1 1 180px;
    font-size: var(--t-sm);
  }
  summary {
    color: var(--mute);
    cursor: pointer;
  }
  details form {
    display: flex;
    gap: 6px;
    margin-top: 8px;
  }
  input,
  textarea {
    flex: 1;
    min-width: 0;
    padding: 8px 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .ways button,
  .to button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 40px;
    padding: 4px 16px 4px 6px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .to button {
    min-height: 32px;
    padding: 4px 14px;
  }
  .ways .fa {
    width: 28px;
    height: 28px;
    font-size: var(--t-mark);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .ways .fa + .fa {
    margin-left: -4px;
  }
  .ways .on,
  .to .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ways .on .fa {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .room {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 8px var(--s5);
  }
  .room > span {
    display: grid;
    grid-template-columns: auto minmax(40px, 1fr) auto;
    align-items: center;
    gap: 10px;
  }
  .warn {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0;
    font-size: var(--t-sm);
  }
  .warn :global(svg) {
    flex: none;
    color: var(--warn-ink);
    translate: 0 2px;
  }
  .warn.bad :global(svg) {
    color: var(--bad);
  }
  .say {
    display: grid;
    gap: 8px;
  }
  textarea {
    resize: vertical;
  }
  .acts {
    display: flex;
    gap: 6px;
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .go .b {
    height: 40px;
    padding: 0 20px;
    text-decoration: none;
  }
  .go > span {
    flex: 1 1 200px;
    padding-left: 6px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .go b {
    font-weight: 600;
    color: var(--warn-ink);
  }
</style>
