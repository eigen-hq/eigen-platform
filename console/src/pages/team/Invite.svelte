<script lang="ts">
  // Someone new (E-552, E-577): one line, a name or a mail address, and
  // their badge fills in while one types; a tap on a group and the apps it
  // opens hang on it. One tap more and the link is on its way. A script's
  // account is the same badge with a key instead of a link. Someone from
  // outside (E-939) gets single apps on it, and the day it ends.
  import type { Snippet } from "svelte";
  import { api, must } from "../../lib/api/client";
  import { logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { andList } from "../../lib/deploy";
  import { plural } from "../../lib/text";
  import { appsOf, freeLogin, initials, letsIn, newPeople, newPerson, ordered, otherCompany, sameAs, untilWords, type User } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { moment } from "../../shell/moment.svelte";
  import type { TeamData } from "./data";
  import AppPick from "./AppPick.svelte";
  import Inside from "./Inside.svelte";
  import Secret from "./Secret.svelte";
  import Until from "./Until.svelte";

  let {
    d,
    script = false,
    outside = false,
    setup,
    next,
    onlook,
    onchanged,
  }: {
    d: TeamData;
    /** An account a script signs in with. */
    script?: boolean;
    /** Starts with someone from outside. */
    outside?: boolean;
    /** The first setup asks (E-652): for a colleague, who may run the cell too, or for an own account in place of the built-in one. */
    setup?: "colleague" | "you";
    /** What comes after it, instead of the next invite. */
    next?: Snippet;
    /** Their page opens in place of this one. */
    onlook?: (username: string) => void;
    onchanged: () => Promise<void>;
  } = $props();
  const ADMINS = "cell-admins";

  let line = $state("");
  let own = $state<{ name?: string; email?: string; login?: string }>({});
  // svelte-ignore state_referenced_locally
  let picked = $state<string[]>(setup === "you" ? [ADMINS] : []);
  // Whether they work here or come from outside, for single apps and maybe for a while.
  // svelte-ignore state_referenced_locally
  let chose = $state<"" | "here" | "outside">(outside ? "outside" : "");
  let opens = $state<string[]>([]);
  let until = $state(0);
  // An address of another company says it already (E-1337). It is only the start: what somebody chose, or tapped below, stays, so
  // that another address never turns one kind into the other behind their back.
  const other = $derived(script || setup || (line.match(/@/g) ?? []).length > 1 ? "" : otherCompany((own.email ?? newPerson(line).email).trim(), d.users, d.boxes?.domain));
  const from = $derived(chose || (picked.length ? "here" : opens.length || until || other ? "outside" : "here"));
  const guest = $derived(from === "outside");
  // Asked only once there is an address: shown before, people answer what the address says anyway (E-1339).
  const addressed = $derived(/[^\s@]@[^\s@,;<>]+\.[^\s@,;<>.]{2,}/.test(own.email ?? line));
  const may = $derived(letsIn(d.apps).sort((a, b) => (a.title || a.name).localeCompare(b.title || b.name)));
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let done = $state<{ username: string; mailed: boolean; until: string; secret?: { label: string; value: string; note: string } } | null>(null);

  // Several at once: a list of addresses pasted into the same line (E-1331).
  const crew = $derived.by(() => {
    if (script || guest || setup === "you") return [];
    const used = new Set(d.users.map((u) => u.username));
    return newPeople(line).map((p) => {
      const login = freeLogin(p.username, p.name, (x) => used.has(x));
      used.add(login);
      return { ...p, login };
    });
  });
  let sent = $state<{ name: string; until: string; secret?: { label: string; value: string; note: string } }[]>([]);
  let through = $state(false);
  const read = $derived(newPerson(line));
  const name = $derived((own.name ?? read.name).trim());
  const email = $derived((own.email ?? read.email).trim());
  const username = $derived(own.login ?? read.username);
  const taken = $derived(d.users.some((u) => u.username === username));
  const free = $derived(taken ? freeLogin(username, name, (x) => d.users.some((u) => u.username === x)) : "");
  // Until someone types their own, a taken sign-in name gives way to a free one.
  const login = $derived(taken && own.login === undefined ? free : username);
  const groups = $derived(ordered(d.groups));
  const gets = $derived(guest ? may.filter((a) => opens.includes(a.name)) : appsOf({ username, name, groups: picked, active: true } as User, d.apps, d.groups));
  // The badge has room for all the apps somebody could get: it stands above the line, which would move whenever they change (E-1362).
  const most = $derived(Math.max(may.length, appsOf({ username: "", name: "", groups: d.groups.map((g) => g.name), active: true } as User, d.apps, d.groups).length));
  const ends = $derived(until ? untilWords({ leave: { at: new Date(until).toISOString(), mailbox: "stays", by: "" } }) : "");
  // What is still to say before the button works; the invite of someone from outside goes to their own address.
  const lacks = $derived(!guest || !name ? "" : !email ? "Their mail address is still missing: the invite goes there." : !opens.length ? `Tap what ${name.split(/\s+/)[0]} needs.` : "");
  const first = $derived(name.split(/\s+/)[0] ?? "");
  const day = (iso?: string) => (iso ? new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" }) : "");

  // Said once it is done, for it is what people look up next: what they open, and whether it is what the others have.
  const same = $derived(done && !guest && !script ? sameAs(done.username, gets, d.users, d.apps, d.groups) : null);
  // By name, also where it is everyone: people look for the one they compare with (E-1332).
  const likeSaid = $derived(same ? andList(same.names.length > 3 ? [...same.names.slice(0, 2), plural(same.names.length - 2, "other")] : same.names) : "");
  // The badge shows them all; in words only as many as one reads.
  const opensSaid = $derived(gets.length > 6 ? plural(gets.length, "app") : andList(gets.map((a) => a.title || a.name)));

  // One after the other: whoever is in leaves the line, so a second try takes only the rest.
  async function sendAll() {
    busy = true;
    failed = null;
    const all = crew;
    let made = 0;
    try {
      for (const p of all) {
        const u = must(await api.POST("/v0/users", { body: { username: p.login, name: p.name, email: p.email, groups: picked, invite: true }, keepalive: true }));
        made++;
        if (u.invite) sent.push({ name: p.name, until: day(u.invite.expires) });
        else {
          const inv = must(await api.POST("/v0/users/{name}/invite", { params: { path: { name: u.username } } }));
          sent.push({ name: p.name, until: day(inv.expires), ...(inv.mailed ? {} : { secret: { label: `One-time password for ${p.name}`, value: inv.password ?? "", note: `Give it only to ${p.name}, with ${inv.link ?? "the cell's address"}. It works once.` } }) });
        }
      }
      through = true;
      moment.show("happy", `${sent.length} people are in`, setup ? undefined : "/team");
    } catch (err) {
      failed = err;
      line = all.slice(made).map((p) => `${p.name} <${p.email}>`).join(", ");
      moment.show("sorry");
    } finally {
      busy = false;
      await onchanged();
    }
  }
  async function send(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    if (crew.length) return void sendAll();
    busy = true;
    failed = null;
    try {
      const u = must(await api.POST("/v0/users", { body: { username: login, name, email: script ? undefined : email || undefined, ...(guest ? { guest: true, apps: opens, until: until ? new Date(until).toISOString() : undefined } : { groups: picked, machine: script || undefined }), invite: !script || undefined }, keepalive: true }));
      const path = { params: { path: { name: u.username } } };
      if (script) {
        const t = must(await api.POST("/v0/users/{name}/tokens", path));
        done = { username: u.username, mailed: false, until: "", secret: { label: `App password for ${u.name}`, value: t.token, note: "Shown only now." } };
      } else if (u.invite) done = { username: u.username, mailed: true, until: day(u.invite.expires) };
      else {
        // No mail reaches them: a one-time password to hand over, made now that somebody reads it.
        const inv = must(await api.POST("/v0/users/{name}/invite", path));
        done = { username: u.username, mailed: inv.mailed, until: day(inv.expires), ...(inv.mailed ? {} : { secret: { label: `One-time password for ${first}`, value: inv.password ?? "", note: `Give it only to ${first}, with ${inv.link ?? "the cell's address"}. It works once.` } }) };
      }
      moment.show("happy", setup === "you" ? "Your account is ready." : `${first} is in`, setup ? undefined : itemPath("/team", u.username));
      await onchanged();
    } catch (err) {
      failed = err;
      moment.show("sorry");
    } finally {
      busy = false;
    }
  }
  export function again() {
    done = null;
    sent = [];
    through = false;
    line = "";
    own = {};
    picked = [];
    opens = [];
    until = 0;
    chose = outside ? "outside" : "";
  }
</script>

{#if crew.length || sent.length}
  <ul class="crew" aria-label="Who comes in">
    {#each sent as p, i (i)}<li class="in"><span class="fa" data-i={initials(p.name)}><i><Icon name="check" size={10} /></i></span><b>{p.name}</b><small>{p.secret ? "gets a password from you" : `has a link until ${p.until}`}</small></li>{/each}
    {#if !through}{#each crew as p (p.email)}<li><span class="fa" data-i={initials(p.name)}></span><b>{p.name}</b><small>{p.email}</small></li>{/each}{/if}
  </ul>
{:else}
<div class="badge" class:done={!!done} class:blank={!name}>
  <span class="clip" aria-hidden="true"></span>
  <span class="fa" data-i={script || !name ? undefined : initials(name)}>{#if script}<Icon name="tools" size={26} />{:else if !name}<Icon name="user" size={26} />{/if}{#if done}<i><Icon name="check" size={14} /></i>{/if}</span>
  <b>{name || (script ? "A script" : "Someone new")}</b>
  <small>{guest ? `From outside${ends ? `, ${ends}` : ""}` : (done?.username ?? (name ? login : " "))}</small>
  <span class="as" style:--rows={done ? 0 : Math.ceil(Math.min(most, 13) / 7)} role={gets.length ? "img" : undefined} aria-label={gets.length ? `Opens ${plural(gets.length, "app")}` : undefined}>{#each gets.slice(0, 12) as a (a.name)}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={26} />{/each}{#if gets.length > 12}<em>+{gets.length - 12}</em>{/if}</span>
</div>

{/if}

{#if through}
  {#each sent as p, i (i)}{#if p.secret}<Secret {...p.secret} />{/if}{/each}
  {#if next}{@render next()}{:else}<div class="acts"><button type="button" class="b p" onclick={again}>Invite someone else</button></div>{/if}
{:else if done}
  {#if done.mailed}
    <div class="way" role="status"><Icon name="mail" size={20} /><Thread /><b>{email}</b><small>The link works until {done.until}.</small></div>
  {:else if done.secret}<Secret {...done.secret} />{/if}
  {#if gets.length && !script}
    <p class="opens">{first} opens {opensSaid}.{#if same?.all}{" "}Everyone else here opens exactly the same: {likeSaid}.{:else if same?.names.length}{" "}{same.names.length === 1 ? `${likeSaid} opens exactly the same.` : `${likeSaid} open exactly the same.`}{/if}</p>
    {#if guest}<div class="in-it"><Inside apps={gets} who={first} /></div>{/if}
  {/if}
  {#if next}{@render next()}{:else}<div class="acts"><button type="button" class="b p" onclick={again}>{script ? "Another one" : "Invite someone else"}</button><a class="b" href={itemPath("/team", done.username)} onclick={() => onlook?.(done!.username)}>{script ? `Look at ${first}` : `Open ${first}'s page`}</a></div>{/if}
{:else}
  <form onsubmit={send}>
    {#if failed}<Failure error={failed} />{/if}
    <!-- svelte-ignore a11y_autofocus -->
    <input class="big" bind:value={line} aria-label={script ? "What it is called" : "Name or mail address"} placeholder={script ? "Nightly report" : setup === "you" ? "Your name or mail address" : guest ? "Name or mail address" : "Name or mail address, or several"} autocomplete="off" autofocus />
    <!-- One line in the room kept for it, so nothing below moves: what the address will say, what it said, or the choice where it says nothing.
         Never the choice beside what is known already: it only gets pressed by mistake (E-1521). -->
    {#if script || setup || outside}{:else if other && guest && !chose}<p class="lacks" role="status">{other} is another company, so {first} comes in from outside and opens only what you tap. <button type="button" class="lk" onclick={() => (chose = "here")}>{first} works here</button></p>
    {:else}<div class="from"><span class:later={!addressed}><Seg label="Who it is" options={[["here", "Works here"], ["outside", "From outside"]]} bind:value={() => from, (v) => (chose = v)} /></span>{#if !addressed}<small>From outside too: I see it by the address.</small>{/if}</div>{/if}
    {#if setup === "colleague"}
      <div class="chips"><button type="button" class:on={picked.includes(ADMINS)} aria-pressed={picked.includes(ADMINS)} onclick={() => (picked = picked.includes(ADMINS) ? picked.filter((x) => x !== ADMINS) : [...picked, ADMINS])}>{#if picked.includes(ADMINS)}<Icon name="check" size={12} />{/if}Runs the cell with me</button></div>
    {/if}
    {#if guest}
      {#if may.length}
        <div class="lb"><b>Opens only</b><AppPick apps={may} picked={opens} who={first || "someone from outside"} onpick={(a, on) => (opens = on ? [...opens, a] : opens.filter((x) => x !== a))} /><Inside apps={may.filter((a) => opens.includes(a.name))} who={first} /></div>
        <div class="lb"><b>Until</b><Until at={until} onpick={(t) => (until = t)} /></div>
      {:else}<p class="none">There is no app yet to give someone access to. <a class="lk" href="/catalog">Find the first one</a></p>{/if}
    {:else if groups.length && setup !== "you"}
      <div class="chips" role="group" aria-label="Groups">
        {#each groups as g (g.name)}
          {@const on = picked.includes(g.name)}
          <button type="button" class:on aria-pressed={on} onclick={() => (picked = on ? picked.filter((x) => x !== g.name) : [...picked, g.name])}>{#if on}<Icon name="check" size={12} />{/if}{g.title}</button>
        {/each}
      </div>
    {/if}
    {#if name && !crew.length}
      <details open={(!!own.login && taken) || (guest && !read.email) || undefined}>
        <summary>{script ? login : email || (guest ? "Their mail address" : "No mail address: you hand over a password")}</summary>
        <div class="more">
          <label>Name<input bind:value={() => name, (v) => (own.name = v)} required autocomplete="off" /></label>
          {#if !script}<label>Mail address<input type="email" spellcheck="false" bind:value={() => email, (v) => (own.email = v)} autocomplete="off" /></label>{/if}
          <label>Sign-in name<input bind:value={() => login, (v) => (own.login = v)} required pattern={"[a-z0-9][a-z0-9._\\-]{1,62}"} autocomplete="off" spellcheck="false" />{#if taken && own.login !== undefined}<small class="bad">Someone has this one. {free} is free.</small>{/if}</label>
        </div>
      </details>
    {:else if !crew.length}
      <div class="soon"></div>
    {/if}
    <div class="acts"><button class="b p" disabled={busy || (!crew.length && (!name || login.length < 2)) || (taken && own.login !== undefined) || (guest && (!email || !opens.length))}>{busy ? "Inviting …" : crew.length ? `Invite ${crew.length} people` : guest ? `Give ${first || "them"} access` : script ? "Create the account" : setup === "you" ? "Create my account" : first ? `Invite ${first}` : "Invite"}</button></div>
    {#if lacks}<p class="lacks" role="status">{lacks}</p>{/if}
  </form>
{/if}

<style>
  /* Several at once, a line each. */
  .crew {
    display: grid;
    gap: 2px;
    margin: var(--s3) 0 var(--s4);
    padding: 0;
    list-style: none;
    max-height: 260px;
    overflow: auto;
  }
  .crew li {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    column-gap: 12px;
    align-items: center;
    padding: 6px 0;
    font-size: var(--t-sm);
  }
  .crew .fa {
    grid-row: 1 / 3;
    width: 32px;
    height: 32px;
    margin: 0;
    font-size: var(--t-cap);
  }
  .crew .fa i {
    width: 16px;
    height: 16px;
    box-shadow: 0 0 0 2px var(--surface);
  }
  .crew b {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .crew small {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .opens {
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
    line-height: 1.45;
    text-align: center;
    text-wrap: pretty;
  }
  .in-it {
    margin-top: 8px;
  }
  .badge {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 2px;
    width: min(100%, 260px);
    margin: var(--s4) auto var(--s5);
    padding: 34px var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    transition: box-shadow var(--d2) var(--ease);
  }
  /* It lights up as soon as it is somebody's. */
  :global(:root[data-lv]) .badge:not(.blank) {
    box-shadow: 0 0 64px -20px var(--g2), inset 0 1px color-mix(in oklch, var(--g2) 50%, transparent);
  }
  /* The slot the badge hangs from. */
  .clip {
    position: absolute;
    top: 12px;
    width: 44px;
    height: 8px;
    border-radius: var(--r-pill);
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .fa {
    position: relative;
    display: grid;
    place-items: center;
    width: 76px;
    height: 76px;
    margin-bottom: 8px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: 26px;
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .blank .fa {
    background: var(--surface);
    color: var(--mute);
  }
  .fa i {
    position: absolute;
    right: -4px;
    bottom: -2px;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--ok);
    color: var(--white);
    box-shadow: 0 0 0 3px var(--bg-page);
    animation: pop 0.5s var(--ease) both;
  }
  .badge b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    text-align: center;
    overflow-wrap: anywhere;
  }
  .badge small {
    min-height: 1.4em;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .as {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: center;
    align-content: flex-start;
    gap: 5px;
    min-height: calc(var(--rows) * 31px - 5px);
    margin-top: 10px;
  }
  .as em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .way {
    display: grid;
    grid-template-columns: auto 60px auto;
    align-items: center;
    justify-content: center;
    gap: 4px 12px;
    font-size: var(--t-sm);
  }
  .way small {
    grid-column: 1 / -1;
    text-align: center;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  form {
    display: grid;
    gap: var(--s3);
  }
  input {
    height: 40px;
    padding: 0 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    min-width: 0;
  }
  .big {
    height: 52px;
    padding: 0 18px;
    font-size: var(--t-lead);
    text-align: center;
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 34px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .from {
    display: grid;
    place-items: center;
  }
  .from > * {
    grid-area: 1 / 1;
  }
  .from .later {
    visibility: hidden;
  }
  .from small {
    font-size: var(--t-cap);
    line-height: 1.2;
    color: var(--mute);
    text-align: center;
  }
  .lb {
    display: grid;
    gap: 8px;
  }
  .lb b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .lacks,
  .none {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lacks,
  .none {
    text-align: center;
  }
  .none {
    font-size: var(--t-sm);
  }
  /* The line of the address, before there is one. */
  .soon {
    height: 1lh;
    font-size: var(--t-sm);
  }
  summary {
    font-size: var(--t-sm);
    color: var(--mute);
    text-align: center;
    cursor: pointer;
  }
  .more {
    display: grid;
    gap: 10px;
    margin-top: 10px;
  }
  label {
    display: grid;
    gap: 4px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .bad {
    color: var(--bad);
  }
  .acts {
    display: flex;
    justify-content: center;
    gap: 8px;
    margin-top: var(--s3);
  }
  .acts .b {
    height: 40px;
    padding: 0 20px;
    text-decoration: none;
  }
</style>
