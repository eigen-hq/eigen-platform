<script lang="ts">
  // Someone leaves (E-552, E-577): everything that hangs on them as lines,
  // and for what could get lost one question each, who reads their mail on
  // and which of their own apps the company keeps. Their computers lock with
  // them (E-898), unless one is their own. Then one tap: out at
  // once, gone after 20 days, and until then one tap brings them back. With
  // a day and time set, the platform does the same by itself then (E-627).
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { made } from "../../lib/deploy";
  import { imageKey, logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { bytes } from "../../lib/change";
  import { appsOf, firstName, initials, nameOf, nextReader, peopleOf, type User } from "../../lib/team";
  import { closings, fieldTime, whenAt } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { moment } from "../../shell/moment.svelte";
  import { ask } from "../../shell/ask.svelte";
  import type { TeamData } from "./data";
  import { titleOf, type Device } from "./devices";

  const PRIVATE = /^(gmail|googlemail|outlook|hotmail|live|msn|yahoo|ymail|icloud|me|mac|aol|gmx|web|t-online|freenet|mail|posteo|proton|protonmail|pm)\.[a-z]{2,3}(\.[a-z]{2})?$/;
  let { u, d, box, onback, onchanged, onnavigate }: { u: User; d: TeamData; box?: components["schemas"]["Mailbox"]; onback: () => void; onchanged: () => Promise<void>; onnavigate: (href: string) => void } = $props();
  const first = $derived(firstName(u));
  const opens = $derived(appsOf(u, d.apps, d.groups));
  // An address of the company at another mail service: a colleague has one there too, and it is no private one.
  const outside = $derived.by(() => {
    const at = (x: User) => x.email?.split("@")[1]?.toLowerCase();
    const home = at(u);
    return !box && !!home && !PRIVATE.test(home) && peopleOf(d.users).some((x) => x.username !== u.username && at(x) === home);
  });
  // What only they can open there, nobody opens after them: the app says so of itself.
  const sealed = $derived(opens.filter((a) => a.sealed));
  const own = $derived((u.ownApps ?? []).filter((a) => !a.assistant));
  // People read a shared mailbox with the login of their own.
  const readers = $derived(peopleOf(d.users).filter((x) => x.username !== u.username && x.active && !x.guest && d.boxes?.mailboxes.some((m) => m.name === x.username)));

  // A leave that is set already opens as it stands.
  const set = untrack(() => u.leave);
  const opened = Date.now();
  const picks = closings(opened);
  // Most people leave with a month: that stands there, and one press on another day changes it (E-1334). Who is locked out already goes now.
  const month = picks.find((t) => new Date(t + 864e5).getDate() === 1);
  let at = $state(set ? Date.parse(set.at) : untrack(() => u.active) ? month! : 0); // 0 is now
  let other = $state(!!set && !picks.includes(Date.parse(set.at)));
  // Time enough to share something: the first of those moments that is not today or tomorrow.
  const DAY = 864e5;
  const soon = [...picks, ...closings(opened + 7 * DAY)].find((t) => t > opened + 2 * DAY)!;
  const late = $derived(!!at && !(at > Date.now()) || Number.isNaN(at));
  function choose(t: number) {
    at = t;
    other = false;
  }

  // Somebody who reads on what still comes is the better start than nobody, where it is clear who (E-1334).
  const guess = set || !untrack(() => box) ? undefined : untrack(() => nextReader(u, readers, d.groups));
  let mail = $state<"stays" | "goes" | string>(set?.mailbox === "shared" ? `to/${set.reader}` : (set?.mailbox ?? untrack(() => (guess ? `to/${guess.username}` : "stays"))));
  // What is chosen counts, also when the mail server is away or the reader cannot read by now: the API says so.
  const readsOn = $derived(mail.startsWith("to/") ? mail.slice(3) : "");
  const reader = $derived(readers.find((x) => x.username === readsOn));
  // Read here, not with the page: only a goodbye asks for them.
  let computers = $state<Device[]>([]);
  let unread = $state(false);
  let theirs = $state<string[]>([]);
  let released: string[] = [];
  $effect(() => {
    const person = untrack(() => u.username); // once: what left the list still shows here
    api.GET("/v0/devices").then(must).then(
      (v) => (computers = v.devices.filter((c) => c.person === person && c.state !== "erased")),
      () => (unread = true),
    );
  });
  /** Their own computers leave the company's list first, so they stay open; a try after a failure goes on where it stopped. */
  async function release() {
    for (const id of theirs.filter((x) => !released.includes(x))) {
      must(await api.DELETE("/v0/devices/{id}", { params: { path: { id } } }));
      released.push(id);
    }
  }

  let busy = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let done = $state(false);

  async function run(key: string, work: () => Promise<void>) {
    busy = key;
    failed = null;
    try {
      await work();
    } catch (e) {
      failed = { error: e, again: () => run(key, work) };
      moment.show("sorry");
    } finally {
      busy = "";
    }
  }
  const path = () => ({ params: { path: { name: u.username } } });
  const leave = () =>
    run("leave", async () => {
      await release();
      if (readsOn) {
        // A try after a failure finds the mailbox shared already.
        if (d.boxes?.mailboxes.some((m) => m.name === u.username)) must(await api.POST("/v0/users/{name}/mailbox/share", { ...path(), body: { description: nameOf(u) } }));
        must(await api.PUT("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name: u.username, username: readsOn } }, body: { sends: false } }));
      }
      must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username }, query: mail === "goes" ? { mailbox: true } : {} } }));
      done = true;
      moment.show("happy");
      await onchanged();
    });
  const plan = () =>
    run("leave", async () => {
      await release();
      const mailbox = readsOn ? { mailbox: "shared" as const, reader: readsOn } : { mailbox: mail === "goes" ? ("goes" as const) : ("stays" as const) };
      must(await api.PUT("/v0/users/{name}/leave", { ...path(), body: { at: new Date(at).toISOString(), ...mailbox } }));
      moment.show("happy");
      await onchanged();
      onback();
    });
  const back = () =>
    run("back", async () => {
      must(await api.POST("/v0/users/{name}/unlock", path()));
      await onchanged();
      onback();
    });
  // Their own app stays the company's only once it is set up for the company (E-193).
  const keep = (app: string) => run(`keep/${app}`, async () => onnavigate(itemPath("/deploys", made(must(await api.POST("/v0/deploys", { body: { kind: "app", app } }))).name)));
</script>

{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
<div class="bye" class:done>
  <span class="face"><i data-i={initials(nameOf(u))}></i><b>{done ? `${first} is out` : `${first} is leaving`}</b></span>
  <ul>
    {#if !done}
      <li>
        <span class="wr"></span>
        <span class="it">
          <b><Icon name="clock" size={16} />When</b>
          <span class="pk" role="group" aria-label="When {first} leaves">
            <button type="button" class:on={!at && !other} aria-pressed={!at && !other} disabled={!!busy} onclick={() => choose(0)}>Now</button>
            {#each picks as t (t)}<button type="button" class:on={at === t && !other} aria-pressed={at === t && !other} disabled={!!busy} onclick={() => choose(t)}>{whenAt(t, opened)}</button>{/each}
            <button type="button" class:on={other} aria-pressed={other} disabled={!!busy} onclick={() => ((other = true), (at ||= picks[0]!))}>Another time</button>
          </span>
          {#if other}<input class="in" type="datetime-local" value={fieldTime(untrack(() => at))} min={fieldTime(opened)} disabled={!!busy} aria-label="Day and time" aria-invalid={late} oninput={(e) => (at = Date.parse(e.currentTarget.value))} />{/if}
        </span>
      </li>
    {/if}
    <li>
      <span class="wr cut"></span>
      <span class="it"><span class="ap">{#each opens.slice(0, 7) as a (a.name)}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={26} />{/each}{#if opens.length > 7}<em>+{opens.length - 7}</em>{/if}</span><small>{at ? "All closed at that moment" : "Closed at once"}</small></span>
    </li>
    {#if box}
      <li>
        <span class="wr" class:cut={mail === "goes"}></span>
        <span class="it">
          <b><Icon name="mail" size={16} />{box.used ? bytes(box.used) : "Empty mailbox"}</b>
          {#if done}<small>{reader ? `${firstName(reader)} reads it on` : mail === "goes" ? "Goes too" : "Stays, nobody reads it"}</small>
          {:else}
            <span class="pk" role="group" aria-label="What happens to the mail">
              {#each readers as r (r.username)}<button type="button" class:on={reader === r} aria-pressed={reader === r} disabled={!!busy} onclick={() => (mail = `to/${r.username}`)}><i class="fa" data-i={initials(nameOf(r))}></i>{firstName(r)} reads it on</button>{/each}
              <button type="button" class:on={mail === "stays"} aria-pressed={mail === "stays"} disabled={!!busy} onclick={() => (mail = "stays")}>Just keep it</button>
              <button type="button" class:on={mail === "goes"} class:bad={mail === "goes"} aria-pressed={mail === "goes"} disabled={!!busy} onclick={() => (mail = "goes")}>Goes too</button>
            </span>
          {/if}
        </span>
      </li>
    {/if}
    {#if opens.length}
      <li>
        <span class="wr"></span>
        <span class="it">
          <b><Icon name="files" size={16} />What {first} made in the apps</b>
          <small>Stays there, with everyone it is shared with. {done ? `What only ${first} could open is closed now. Is something missing? Bring ${first} back to share it.` : `What only ${first} can open is closed for everyone then, so ${first} shares it ${at ? "by that day" : "first"}.`}</small>
          {#if ask.can && ask.brain}<span class="pk"><button type="button" onclick={() => ask.open(`${nameOf(u)} is leaving. Who should take over their files and open work, and what do we have to do for it?`, "Team")}>Plan the handover with me</button></span>{/if}
        </span>
      </li>
    {/if}
    {#each sealed as a (a.name)}
      <li>
        <span class="wr cut"></span>
        <span class="it">
          <b><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={26} />{first}'s own part of {a.usedFor || a.title || a.name}</b>
          <small>Only {first} can unlock it. {done ? `Is something in it missing? Bring ${first} back to share it.` : `Nobody opens it once ${first} is gone, not even an admin. What the company needs from it, ${first} shares there ${at ? "by that day" : "first"}.`}</small>
          {#if !done && !at && !other}<span class="pk"><button type="button" disabled={!!busy} onclick={() => ((at = soon), (other = !picks.includes(soon)))}>Give {first} until {whenAt(soon, opened)}</button></span>{/if}
        </span>
      </li>
    {/each}
    {#if outside}
      <li>
        <span class="wr"></span>
        <span class="it"><b><Icon name="mail" size={16} />{u.email}</b><small>This mailbox is not on the cell. Close it, or send its mail on to a colleague, where your company has its mail.</small></span>
      </li>
    {/if}
    {#each computers as c (c.id)}
      {@const own = theirs.includes(c.id)}
      <li>
        <span class="wr" class:cut={!own}></span>
        <span class="it">
          <b><Icon name="desktop" size={16} />{titleOf(c)}</b>
          {#if c.state === "lost"}<small>Reported lost, stays locked</small>
          {:else if !done}
            <span class="pk" role="group" aria-label="What happens to {titleOf(c)}">
              <button type="button" class:on={!own} aria-pressed={!own} disabled={!!busy} onclick={() => (theirs = theirs.filter((x) => x !== c.id))}>Locks itself</button>
              <button type="button" class:on={own} aria-pressed={own} disabled={!!busy} onclick={() => own || (theirs = [...theirs, c.id])}>It is {first}'s own</button>
            </span>
          {/if}
          {#if c.state !== "lost"}<small>{#if !own && done}Locks itself once it is on. When you have it back, say so on <a href="/devices">Devices</a>{:else}{!own ? "Nobody gets into it until you have it back" : done ? "Off the company's list, stays open" : `Leaves the company's list ${at ? "today" : "now"} and stays open`}{/if}</small>{/if}
        </span>
      </li>
    {/each}
    {#if unread}
      <li><span class="wr cut"></span><span class="it"><b><Icon name="desktop" size={16} />Computers</b><small>We could not look whether {first} has one. If so, it locks itself.</small></span></li>
    {/if}
    {#each done ? [] : own as a (a.name)}
      <li>
        <span class="wr cut"></span>
        <span class="it own"><AppIcon title={a.title} mark={mark([a.image ? imageKey(a.image) : "", a.name].filter(Boolean))} size={32} /><span><b>{a.title}</b><small>Goes too, with its data</small></span><button class="b sm" disabled={!!busy} onclick={() => keep(a.name)}>Keep it for the company</button></span>
      </li>
    {/each}
  </ul>
</div>
{#if done}
  <div class="acts"><button class="b" disabled={!!busy} onclick={back}><Icon name="undo" size={14} />Bring {first} back</button><small>20 days to change your mind.</small></div>
{:else if at || other}
  <div class="acts"><button class="b p" disabled={!!busy || late} onclick={plan}>{busy === "leave" ? "Setting the date …" : "Set the date"}</button><button class="b" disabled={!!busy} onclick={onback}>Not yet</button><small role="status">{late ? (Number.isNaN(at) ? "Choose a day and a time." : "That time is over.") : `Closes by itself ${whenAt(at)}, gone 20 days later.${reader ? ` ${firstName(reader)} reads the mail on.` : ""}${own.length ? ` ${own.length === 1 ? "The own app goes" : "Own apps go"} then, for good.` : ""}`}</small></div>
{:else}
  <div class="acts"><button class="b p" disabled={!!busy} onclick={leave}>{busy === "leave" ? "Saying goodbye …" : `Remove ${first}`}</button><button class="b" disabled={!!busy} onclick={onback}>Not yet</button><small>Out at once, gone after 20 days.{reader ? ` ${firstName(reader)} reads the mail on.` : ""}{own.length ? ` ${own.length === 1 ? "The own app goes" : "Own apps go"} now, for good.` : ""}</small></div>
{/if}

<style>
  .bye {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 0 var(--s3);
    padding: var(--s5) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .face {
    display: grid;
    justify-items: center;
    gap: 10px;
    width: 96px;
    text-align: center;
  }
  .face i {
    display: grid;
    place-items: center;
    width: 72px;
    height: 72px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-style: normal;
    font-size: 24px;
    font-weight: 600;
    transition: opacity var(--d3) var(--ease), background var(--d3) var(--ease);
  }
  .done .face i {
    background: none;
    border: 2px dashed var(--line);
    color: var(--mute);
  }
  .face b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  ul {
    display: grid;
    gap: var(--s4);
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
  }
  .wr {
    height: 2px;
    background: var(--ink);
  }
  .wr.cut {
    background: linear-gradient(90deg, var(--mute) 0 34%, transparent 34% 66%, var(--mute) 66%);
  }
  .it {
    display: grid;
    gap: 8px;
    min-width: 0;
  }
  .it b {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .own {
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  small a {
    color: var(--link);
  }
  .ap {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px;
  }
  .ap em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pk {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .pk button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .pk button:has(.fa) {
    padding-left: 4px;
  }
  .pk .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .pk .bad {
    background: var(--bad);
    color: var(--white);
  }
  .in {
    justify-self: start;
    max-width: 100%;
    height: 40px;
    padding: 0 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .fa {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: color-mix(in oklch, currentColor 14%, transparent);
    font-style: normal;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s4);
  }
  @container sheet (max-width: 520px) {
    .bye {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
      gap: var(--s4);
    }
    ul {
      width: 100%;
    }
    li {
      grid-template-columns: 20px minmax(0, 1fr);
    }
    .own {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .own .b {
      grid-column: 1 / -1;
    }
  }
</style>
