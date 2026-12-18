<script lang="ts">
  // Who gets in, from where, and how much (E-545, E-578). The door is one
  // picture: who comes, and whether it lets them through. A person changes
  // it in words or with rules picked from what holds together; the picture
  // and the check answer for the draft before anything is set.
  import { untrack } from "svelte";
  import { api, ApiError, must } from "../../../../lib/api/client";
  import { obj, open as isOpen } from "../../../../lib/change";
  import { andList } from "../../../../lib/deploy";
  import Failure from "../../../../lib/ui/Failure.svelte";
  import type { IconName } from "../../../../ds/icons";
  import Mascot from "../../../../ds/Mascot.svelte";
  import Row from "../../../../ds/page/Row.svelte";
  import Seg from "../../../../ds/page/Seg.svelte";
  import { ask } from "../../../../shell/ask.svelte";
  import type { AppPage } from "../page.svelte";
  import Attack from "./Attack.svelte";
  import Check from "./Check.svelte";
  import Door, { type Arrival } from "./Door.svelte";
  import Editor from "./Editor.svelte";
  import Much from "./Much.svelte";
  import Places from "./Places.svelte";
  import { blank, origins, ruleWords, targetBody, targets, toForm, type Answer, type Form, type Rule } from "./rules";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const web = $derived(!!app.url);
  const ports = $derived(app.ports.map((p) => p.name));
  let view = $state<"door" | "much" | "places">("door");
  let places = $state<{ name?: string; addresses?: string[] }[]>([]);
  let groups = $state<string[]>([]);
  let failed = $state<unknown>(null);
  let refused = $state<unknown>(null);

  const now = $derived(s.rules?.rules ?? []);
  let draft = $state.raw<Rule[] | null>(null);
  const rules = $derived(draft ?? now);
  const differs = $derived(!!draft && JSON.stringify(draft) !== JSON.stringify(now));
  let edit = $state<{ at: number; form: Form } | null>(null);
  let part = $state("");
  let from = $state("world");
  let words = $state("");
  const asked = $derived(s.changes.find((c) => isOpen(c) && "rules" in obj(c.patch)));

  async function read() {
    failed = null;
    try {
      await Promise.all([
        s.readRules(),
        (async () => (places = must(await api.GET("/v0/places")).places ?? []))(),
        (async () => (groups = must(await api.GET("/v0/groups")).map((g) => g.name)))(),
      ]);
    } catch (e) {
      failed = e;
    }
  }
  read();

  // Who comes, and what the platform says of each: for the rules as they
  // are, and for the draft while there is one.
  const spots = $derived(origins(rules, places, web));
  const parts = $derived(targets(rules, ports, web));
  const shown = $derived(parts.some(([k]) => k === part) ? part : (parts[0]?.[0] ?? ""));
  let heard = $state.raw<{ is: Record<string, Answer>; was: Record<string, Answer> }>({ is: {}, was: {} });
  let turn = 0;
  const askDoor = async (key: string, tried?: Rule[]) =>
    Object.fromEntries(await Promise.all(spots.map(async (o) => [o.key, must(await api.POST("/v0/apps/{name}/rules/check", { params: { path: { name: s.name } }, body: { from: o.from, ...targetBody(key), ...(tried && { rules: tried }) } }))] as const)));
  async function look(key: string, tried?: Rule[]) {
    const mine = ++turn;
    try {
      const [is, was] = await Promise.all([askDoor(key, tried), tried ? askDoor(key) : Promise.resolve({})]);
      if (mine === turn) (heard = { is, was }), (refused = null);
    } catch (e) {
      // The platform refuses rules that contradict themselves before they are set.
      if (mine === turn) refused = e;
    }
  }
  $effect(() => {
    if (!s.rules || !spots.length) return;
    const key = shown, tried = differs ? rules : undefined;
    const t = setTimeout(() => untrack(() => void look(key, tried)), 60);
    return () => clearTimeout(t);
  });
  const arrivals = $derived<Arrival[]>(spots.map((o) => ({ ...o, answer: heard.is[o.key], was: differs ? heard.was[o.key] : undefined })));
  const says = $derived.by(() => {
    if (!arrivals.every((a) => a.answer)) return "Asking the door …";
    const ins = arrivals.filter((a) => a.answer!.allow), world = ins.find((a) => a.kind === "world"), some = ins.filter((a) => a.kind !== "mesh");
    const outs = arrivals.filter((a) => !a.answer!.allow).map((a) => a.title);
    if (world) return `Open from anywhere${outs.length ? ` but ${andList(outs)}` : ""}${world.answer!.signIn ? ", with an account" : ""}`;
    return some.length ? `Only from ${andList(some.map((a) => a.title))}` : ins.length ? "Only from the cell's own network" : "Nobody gets in";
  });

  const icon = (r: Rule): IconName => (r.direction === "out" ? "out" : r.effect === "deny" ? "x" : r.effect === "limit" ? "sliders" : r.effect === "check" ? "shield" : "login");
  const inn = $derived(rules.map((r, i) => ({ r, i })).filter((x) => x.r.direction !== "out"));
  const out = $derived(rules.map((r, i) => ({ r, i })).filter((x) => x.r.direction === "out"));
  // One rule that lets in is the whole list, so the next one lets in more.
  const only = $derived(inn.some(({ r }) => (r.effect === "allow" || r.effect === "signIn") && (!r.path || r.path === "/")) ? "Also" : "Only");
  const starts = $derived<[string, Form][]>([
    ...(web ? ([[`${only} from some countries`, blank({})], [`${only} for some people`, blank({ who: "groups" })]] as [string, Form][]) : []),
    [`${only} from an office`, blank({ places: places.slice(0, 1).map((p) => p.name!), target: web ? "" : `port:${ports[0]}` })],
    ["Keep someone out", blank({ effect: "deny", target: web ? "" : `port:${ports[0]}` })],
    ...(web ? ([["Another rule for a part of it", blank({ target: "/api" })], ["Slow visitors down", blank({ effect: "limit", perMinute: 120 })]] as [string, Form][]) : []),
  ]);
  const put = (at: number, r?: Rule) => ((draft = [...rules.slice(0, at), ...(r ? [r] : []), ...rules.slice(at + 1)]), (edit = null));

  async function save() {
    refused = null;
    try {
      await s.orThrow(async () => s.outcome(must(await api.PUT("/v0/apps/{name}/rules", { params: { path: { name: s.name } }, body: { rules, reason: rules.length ? "who gets in and where it connects, from the console" : "no rules of its own any more, from the console" } }))));
      s.close();
    } catch (e) {
      refused = e;
    }
  }
  // The person's own words, worked out by the agent: it tries its rules
  // with the same check before it proposes them.
  function say() {
    if (!words.trim()) return;
    ask.open(`Set who gets in to ${s.title}, with its reach rules: ${words.trim()}`, `who gets in to ${s.title}`, true);
    s.close();
  }
  const unread = $derived(failed && !(failed instanceof ApiError && failed.problem.code === "forbidden") ? failed : null);
</script>

{#snippet row(r: Rule, i: number)}
  {@const form = toForm(r)}
  <Row icon={icon(r)} title={ruleWords(r, s.names)} note={r.why ?? ""}>
    {#snippet trail()}
      {#if s.admin}
        {#if form}<button class="lk" onclick={() => (edit = { at: i, form })}>Change ›</button>{:else if ask.can}<button class="lk" onclick={() => (words = `change "${ruleWords(r, s.names)}" so that `)}>Change in words ›</button>{/if}
        <button class="lk" onclick={() => put(i)}>Take away</button>
      {/if}
    {/snippet}
  </Row>
{/snippet}
{#snippet editor()}
  {#if edit}<div class="edit"><Editor start={edit.form} others={rules.filter((_, i) => i !== edit!.at)} names={s.names} {groups} places={places.map((p) => p.name!)} {ports} {web} ondone={(r) => put(edit!.at, r)} oncancel={() => (edit = null)} onplaces={() => (view = "places")} /></div>{/if}
{/snippet}

<div class="rc">
  <div class="tabs"><Seg bind:value={view} options={[["door", "The door"], ["much", "How much"], ["places", "Places"]]} label="Part of the door" /></div>
  {#if view === "much"}<Much {s} />
  {:else if view === "places"}<Places admin={s.admin} title={(a) => s.others.find((x) => x.name === a)?.title || a} onchange={read} />
  {:else if unread}<Failure error={unread} doing="reading who gets in to {s.title}" onretry={read} />
  {:else if !s.rules}<p class="ax-note">Asking the door …</p>
  {:else}
    {#if app.cutOff || app.firstSignIn.pending}<p class="wait"><b>{app.cutOff ? "It is cut off: nobody gets in now." : "Only the cell's admins get in until its setup is done."}</b> This is how the door stands after that.</p>{/if}
    {#if s.attack}<Attack {s} />{/if}
    {#if asked}<p class="wait"><b>New rules wait for a yes.</b> Until then the door stays as it is here.</p>{/if}
    <div class="top">
      <h3>{differs ? "How it would be" : says}</h3>
      {#if parts.length > 1}<Seg bind:value={() => shown, (v) => (part = v)} options={parts} label="Part of the app" />{/if}
    </div>
    <Door {arrivals} app={{ title: s.title, mark: s.mark }} part={shown ? (parts.find(([k]) => k === shown)?.[1] ?? "") : ""} names={s.names} checked={!!s.attack} picked={from} onpick={(o) => (from = o.key)} />
    {#if refused}<Failure error={refused} doing="trying rules for who gets in to {s.title}" />{/if}
    {#if differs}
      <div class="bar" role="status"><span><b>This is a draft.</b> Nothing changes until you propose it and someone approves it.</span><span class="ax-acts"><button class="b p" disabled={s.asking || !!refused} onclick={save}>Propose</button><button class="b" onclick={() => ((draft = null), (edit = null))}>Never mind</button></span></div>
    {/if}

    <h3 class="ax-h">Ask the door</h3>
    <Check app={s.name} title={s.title} names={s.names} {spots} {parts} {web} rules={differs && !refused ? rules : undefined} part={shown} onpart={(p) => (part = p)} bind:from />

    <h3 class="ax-h">What it lets through</h3>
    {#if s.admin && ask.can}
      <form class="say" onsubmit={(e) => (e.preventDefault(), say())}>
        <Mascot mood={words ? "listen" : "neutral"} size={28} ring />
        <input bind:value={words} autocomplete="off" enterkeyhint="send" placeholder="Say it: only from Germany and our office, the API only for our partner" aria-label="Say who may get in" />
        <button class="b p" disabled={!words.trim()}>Work it out</button>
      </form>
    {/if}
    {#if inn.length}
      <div class="ax-card">
        {#each inn as x (x.r.name)}{@render row(x.r, x.i)}{/each}
      </div>
    {:else if !edit}<p class="ax-note">No rules of its own: it opens as its sign-in and its groups say.</p>{/if}
    {#if edit && edit.form.dir === "in"}{@render editor()}
    {:else if s.admin}<span class="ax-chips add">{#each starts as [label, form] (label)}<button type="button" onclick={() => (edit = { at: rules.length, form })}>{label}</button>{/each}</span>{/if}

    <h3 class="ax-h">Where it goes itself</h3>
    <div class="ax-card">
      {#each out as x (x.r.name)}{@render row(x.r, x.i)}{:else}<Row icon="out" title={s.online ? "To the internet, as it needs" : "Nowhere outside the cell"} note="No rule of its own">{#snippet trail()}<button class="lk" onclick={() => s.show("outside")}>What it reaches ›</button>{/snippet}</Row>{/each}
    </div>
    {#if edit && edit.form.dir === "out"}{@render editor()}
    {:else if s.admin}<span class="ax-chips add"><button type="button" onclick={() => (edit = { at: rules.length, form: blank({ dir: "out" }) })}>Only to some servers</button><button type="button" onclick={() => (edit = { at: rules.length, form: blank({ dir: "out", effect: "deny" }) })}>Never to somewhere</button></span>{/if}

    {#if web && !s.attack}<h3 class="ax-h">If it gets too much</h3><Attack {s} />{/if}
    <details class="raw">
      <summary>As the cell holds it</summary>
      {#each s.rules.lines ?? [] as l (l.target)}<p>{l.text}</p>{#if l.raw?.length}<pre>{l.raw.join("\n")}</pre>{/if}{/each}
      <p>{s.rules.order}</p>
    </details>
  {/if}
</div>

<style>
  .rc {
    container: sec / inline-size;
    min-width: 0;
  }
  .tabs {
    margin-bottom: var(--s4);
  }
  .tabs :global(.seg2),
  .top :global(.seg2) {
    background: var(--bg-page);
    padding: 4px;
    font-size: var(--t-cap);
    flex-wrap: wrap;
  }
  .tabs :global(.seg2 button),
  .top :global(.seg2 button) {
    padding: 4px 12px;
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
    margin: var(--s4) 0 var(--s3);
  }
  .tabs + .top {
    margin-top: 0;
  }
  .top h3 {
    margin: 0;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
  }
  .wait {
    margin: 0 0 var(--s3);
    padding: 10px 16px;
    border-radius: var(--r-md);
    box-shadow: inset 0 0 0 1.5px var(--warn);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .wait b {
    color: var(--ink);
  }
  .bar {
    position: sticky;
    bottom: 0;
    z-index: 2;
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
    margin-top: 8px;
    padding: 10px 16px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.4;
    animation: fadein 0.25s var(--ease) both;
  }
  .bar .b {
    background: color-mix(in oklch, var(--bg-page) 18%, transparent);
    color: var(--bg-page);
  }
  .bar .b.p {
    background: var(--bg-page);
    color: var(--ink);
  }
  .say {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 44px;
    margin-bottom: 8px;
    padding: 4px 6px;
    border-radius: var(--r-pill);
    border: 1.5px solid transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, linear-gradient(transparent, transparent) border-box;
  }
  .say:focus-within {
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  .say input {
    flex: 1;
    min-width: 0;
    height: 32px;
    border: 0;
    outline: 0;
    background: none;
    text-overflow: ellipsis;
  }
  .say input::placeholder {
    color: var(--mute);
    opacity: 1;
  }
  .add,
  .edit {
    margin-top: 8px;
  }
  .raw {
    margin-top: var(--s5);
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.45;
  }
  .raw summary {
    width: max-content;
    cursor: pointer;
  }
  .raw p {
    margin: 8px 0 0;
  }
  pre {
    margin: 4px 0 0;
    padding: 8px 12px;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-size: 11px;
  }
</style>
