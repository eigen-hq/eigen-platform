<script lang="ts">
  // Who works here (E-680): everyone at once, as they stand in a mail or a
  // list. Each one shows up at the door while the person types, and comes in
  // with their invite; what no mail brings is ready to hand over.
  import { tick } from "svelte";
  import { signOut } from "../../lib/api/auth";
  import { atDoor, guests, listed, note, unasked, type Guest } from "../../lib/onboard";
  import { initials, staffOf, uninvited } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { say } from "@cell/ui/keyboard";
  import { setup } from "../../shell/setup.svelte";
  import type { TeamData } from "../team/data";
  import Invite from "../team/Invite.svelte";
  import type { Onboard } from "./onboard.svelte";
  import { toClipboard } from "../../lib/clipboard";

  type Sent = Guest & { mailed: boolean; link: string; password: string; failed?: unknown };
  let { on, title = $bindable(), me, door = $bindable(), inside = $bindable(), said, onnext }: { on: Onboard; title?: HTMLElement; me: string; /** Those named so far, and those who are in: the picture shows them. */ door: Guest[]; inside: string[]; said: string; onnext: () => void } = $props();
  const ADMINS = "cell-admins";

  // svelte-ignore state_referenced_locally
  let text = $state(on.names);
  $effect(() => on.name(text));
  // Back after the page was closed halfway: who has no invite yet is still here.
  // svelte-ignore state_referenced_locally
  const back = on.named.length > 0;
  let runs = $state<string[]>([]);
  let sent = $state<Sent[]>([]);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  const all = $derived(guests(text, on.users));
  const coming = $derived(all.filter((g) => !g.here));
  $effect(() => {
    door = atDoor(sent, coming);
  });
  // An account and no invite: the one-time password was never read, or a script made it.
  const without = $derived(busy ? [] : staffOf(on.users).filter((u) => uninvited(u) && u.username !== me && !sent.some((s) => s.username === u.username)).map((u): Guest => ({ name: u.name, email: u.email ?? "", username: u.username, here: true })));
  const company = $derived(on.called);
  const called = (g: Guest) => g.name.split(/\s+/)[0] ?? g.name;
  const joined = $derived(sent.filter((s) => !s.failed));
  const went = $derived(!joined.length ? "" : joined.every((s) => s.mailed) ? (joined.length === 1 ? "The invite is on its way." : "The invites are on their way.") : joined.length === 1 ? "The invite is ready." : "The invites are ready.");
  // Whom the page makes of what was typed shows while they type; said once they pause.
  $effect(() => {
    if (!all.length) return;
    const who = `${all.length === 1 ? "One person" : `${all.length} people`}: ${listed(all.map((g) => (g.here ? `${g.name} is here already` : g.name)))}.`;
    const t = setTimeout(() => say(who), 900);
    return () => clearTimeout(t);
  });

  async function invite(list: Guest[]) {
    busy = true;
    failed = null;
    const rest = unasked(text, on.users, list);
    for (const g of list) {
      const was = sent.find((s) => s.username === g.username);
      try {
        const inv = await on.letIn(g, runs.includes(g.username) ? [ADMINS] : []);
        const got: Sent = { ...g, here: false, mailed: inv.mailed, link: inv.link ?? "", password: inv.password ?? "" };
        sent = was ? sent.map((s) => (s === was ? got : s)) : [...sent, got];
        inside = [...inside, g.username];
      } catch (e) {
        const got: Sent = { ...g, mailed: false, link: "", password: "", failed: e };
        sent = was ? sent.map((s) => (s === was ? got : s)) : [...sent, got];
        await on.readPeople().catch(() => {}); // only the answer may be lost: the next try then finds the account and sends the invite
      }
    }
    text = rest;
    busy = false;
    scrollTo({ top: 0 }); // where they come in, and what is next
    await tick();
    title?.focus({ preventScroll: true });
    if (went) say(went);
    void setup.load().catch(() => {}); // the end says what is still open; it looks again by itself
  }
  const hand = $derived(sent.filter((s) => !s.mailed && !s.failed));
  const byMail = $derived(sent.filter((s) => s.mailed));
  const refused = $derived(sent.filter((s) => s.failed));

  let copied = $state("");
  async function copy(s: Sent) {
    try {
      await toClipboard(note(s, company, s.link, s.password));
      copied = s.username;
    } catch {
      copied = `!${s.username}`; // the values stand there to select
    }
  }
  const star = (n: string) => (runs = runs.includes(n) ? runs.filter((x) => x !== n) : [...runs, n]);
  async function put(state: "later" | "skipped") {
    busy = true;
    try {
      await on.put("people", state);
      onnext();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }

  // Someone signed in with the built-in account gets one of their own first.
  let skip = $state(false);
  let mine = $state(false);
  const nobody = $derived(!skip && me === "admin" && (mine || !on.users.some((u) => u.active && !u.machine && u.username !== "admin")));
  const team = $derived({ users: on.users, groups: on.groups, apps: on.apps } satisfies TeamData);
</script>

{#if nobody}
  <p class="over">{said || "Before the others come:"}</p>
  <h1 bind:this={title} tabindex="-1">Who are you?</h1>
  <p class="why">You are signed in with the account the installation created. Create one in your own name: it runs the cell too, and the record then says who did what.</p>
  <div class="dsec">
    <Invite d={team} setup="you" onchanged={async () => { mine = true; await on.readPeople(); }}>
      {#snippet next()}<p class="note">Sign out here and come back with your own account. The setup goes on where you left it.</p><div class="act"><button class="b p" onclick={() => signOut().catch((e) => (failed = e))}>Sign out now</button><button class="b" onclick={() => (skip = true)}>Go on for now</button></div>{/snippet}
    </Invite>
  </div>
  {#if !mine}<div class="act"><button class="b big" onclick={() => (skip = true)}>Later</button></div><p class="note">Until then, nobody can tell later who changed what.</p>{/if}
{:else}
  <p class="over">{#if back && !sent.length}Where you left off: {listed(on.named.map(called))} {on.named.length === 1 ? "has" : "have"} no invitation yet.{:else if said && !sent.length}<Icon name="check" size={14} />{said}{:else if !sent.length}Now the people.{:else if joined.length}<Icon name="check" size={14} />{went}{:else}Nobody is in yet.{/if}</p>
  <h1 bind:this={title} id="names-who" tabindex="-1">{sent.length && !coming.length ? (!joined.length ? "That did not go through." : joined.length > 3 ? `${joined.length} people can come in.` : `${listed(joined.map(called))} can come in.`) : `Who works at ${company || "your company"}?`}</h1>
  <p class="why" id="names-how">{sent.length ? "Name the next ones, or go on. You add people at any time." : "Paste everyone at once, as they stand in a mail or a list. Each signs in once for every app."}</p>

  <form onsubmit={(e) => (e.preventDefault(), invite(coming))}>
    <label class="vh" for="names">Names or mail addresses</label>
    <!-- svelte-ignore a11y_autofocus -->
    <div class="names tell"><textarea id="names" aria-describedby="names-who names-how" bind:value={text} rows={Math.min(12, Math.max(sent.length ? 2 : 4, text.split("\n").length))} placeholder={sent.length ? "Someone else?" : "Jana Mueller <jana@example.com>\ntom@example.com\nLea Brandt"} spellcheck="false" autofocus></textarea></div>
    {#if all.length}
      <ul class="who">
        {#each all as g (g.username)}
          <li class:here={g.here}>
            <span class="f" data-i={initials(g.name)} aria-hidden="true"></span>
            <span class="n"><b>{g.name}</b><small>{g.here ? "is here already" : (g.email || `signs in as ${g.username}`)}</small></span>
            {#if !g.here}<button type="button" class="star" aria-pressed={runs.includes(g.username)} onclick={() => star(g.username)}><Icon name={runs.includes(g.username) ? "check" : "key"} size={12} />Runs the cell too<span class="vh">: {g.name}</span></button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if coming.length || busy}
      <div class="act"><button class="b p big" disabled={busy}>{busy ? "Inviting …" : `Invite ${coming.length === 1 ? called(coming[0]!) : coming.length === 2 ? "both" : `all ${coming.length}`}`}</button></div>
      {#if !runs.length && !on.users.some((u) => u.username !== me && u.username !== "admin" && u.groups.includes(ADMINS))}<p class="note">I recommend that one of them runs the cell with you. Then it never depends on you alone.</p>{/if}
    {/if}
  </form>

  {#if without.length}
    <div class="dsec without">
      <p class="lead"><b>{without.length > 3 ? `${without.length} people have` : `${listed(without.map(called))} ${without.length === 1 ? "has" : "have"}`} an account and no invitation.</b> Until it comes, they do not know of it.</p>
      <button type="button" class="b" onclick={() => invite(without)}>Invite {without.length === 1 ? called(without[0]!) : without.length === 2 ? "both" : `all ${without.length}`}</button>
    </div>
  {/if}
  {#if byMail.length}<p class="done"><Icon name="mail" size={16} /><span>{byMail.length > 3 ? `${byMail.length} invites are in their mail and work` : `${listed(byMail.map(called))}: the invite is in their mail and works`} for seven days.</span></p>{/if}
  {#if hand.length}
    <div class="dsec">
      <p class="lead"><b>Hand {hand.length === 1 ? "this" : "these"} over yourself.</b> {on.mailStarts ? "Your mail server is still starting." : `I cannot send mail to ${hand.length === 1 ? "this person" : "them"} yet.`} {hand.length === 1 ? "The" : "Each"} password works once and shows only now.</p>
      <ul class="hand">
        {#each hand as s (s.username)}
          <li><span class="n"><b>{s.name}</b><small>{s.username}</small></span><code>{s.password}</code><button type="button" class="b sm" onclick={() => copy(s)}><Icon name={copied === s.username ? "check" : "copy"} size={13} />{copied === s.username ? "Copied" : copied === `!${s.username}` ? "Select it instead" : "Copy a message"}<span class="vh">: {s.name}</span></button></li>
        {/each}
      </ul>
    </div>
  {/if}
  {#each refused as s (s.username)}<Failure error={s.failed} doing="inviting {s.name}" onretry={() => invite([s])} />{/each}

  <div class="act">
    {#if joined.length}<button class="b big" class:p={!coming.length} disabled={busy} onclick={onnext}>Continue</button>
    {:else if !coming.length}
      <button class="b big" disabled={busy} onclick={() => put("later")}>Later</button>
      <button class="lk" disabled={busy} onclick={() => put("skipped")}>I work alone</button>
    {/if}
  </div>
{/if}
{#if failed}<Failure error={failed} doing="the first setup" />{/if}

<style>
  form {
    margin-top: var(--s5);
  }
  /* The edge is the box's, so a long list ends before it, not on it. */
  .names {
    padding: var(--s4) var(--s5);
    cursor: text;
  }
  textarea {
    display: block;
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    font-size: var(--t-lead);
    line-height: 1.6;
    resize: none;
  }
  textarea:focus-visible {
    outline: 0;
  }
  .who,
  .hand {
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .who li,
  .hand li {
    display: grid;
    align-items: center;
    gap: 12px;
    padding: 8px 0;
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  .who li {
    grid-template-columns: 36px minmax(0, 1fr) auto;
    animation: rise 0.35s var(--ease) both;
  }
  .hand li {
    grid-template-columns: minmax(0, 1fr) auto auto;
  }
  .who li:first-child,
  .hand li:first-child {
    border-top: 0;
  }
  .f {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .here {
    opacity: 0.55;
  }
  .n {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-body);
  }
  .n small {
    overflow: hidden;
    text-overflow: ellipsis;
    color: var(--mute);
  }
  .star {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: var(--h-s);
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: transparent;
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--t2);
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  .star:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    color: var(--ink);
  }
  .star[aria-pressed="true"] {
    background: var(--ink);
    box-shadow: none;
    color: var(--bg-page);
  }
  .dsec {
    animation: rise 0.45s var(--ease) both;
  }
  .without {
    display: grid;
    justify-items: start;
    gap: 12px;
    margin-top: var(--s4);
  }
  .lead {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.5;
    color: var(--t2);
  }
  .lead b {
    color: var(--ink);
  }
  code {
    font-family: var(--font-mono);
    font-size: var(--t-sm);
    user-select: all;
  }
  .done {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
    line-height: 20px;
    color: var(--t2);
  }
  .done > :global(svg) {
    flex: none;
    height: 20px;
  }
  @media (max-width: 720px) {
    .hand li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .hand code {
      grid-row: 2;
    }
  }
</style>
