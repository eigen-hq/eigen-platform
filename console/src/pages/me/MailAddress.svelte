<script lang="ts">
  // Where I write you (E-785), one click deeper from Settings: the places a
  // person's mail can go, the one it goes to on the thread from the agent,
  // and one tap to change it. Their mailbox in the cell takes over at once;
  // an address elsewhere is theirs once they type the code mailed to it.
  import { ApiError } from "../../lib/api/client";
  import { digits, atMailbox, mailService, same, setMailAddress, type MailAddress } from "../../lib/mailaddress";
  import { mark } from "../../lib/logos";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Wires from "../../ds/viz/Wires.svelte";

  let { v, admin, warned, channels, onchange }: { v: MailAddress; admin: boolean; /** They get the cell's warnings. */ warned: boolean; /** How many other places warnings reach. */ channels: number; onchange: (v: MailAddress) => void } = $props();

  const here = $derived(atMailbox(v));
  // Their address outside the cell: the one in use, else the one they may take back.
  const outside = $derived(here ? "" : v.address);

  let typed = $state<string | null>(null);
  let code = $state("");
  let again = $state(false);
  let sure = $state(false);
  let busy = $state(false);
  let said = $state<{ text: string; undo?: string } | null>(null);
  let failed = $state<{ error: unknown; doing: string } | null>(null);

  async function put(address: string, doing: string, done: (n: MailAddress) => string, given?: string) {
    if (busy) return;
    busy = true;
    failed = null;
    said = null;
    try {
      const n = await setMailAddress(address, given);
      onchange(n);
      code = "";
      sure = false;
      if (n.waiting) {
        again = given === undefined && same(typed ?? "", address) && again;
        return;
      }
      typed = null;
      said = { text: done(n), undo: n.before };
      moment.show("happy");
    } catch (error) {
      code = "";
      failed = { error, doing };
      moment.show("sorry");
    } finally {
      busy = false;
    }
  }
  // What is wrong with what was typed stands where it was typed.
  const TYPED = ["wrong-code", "code-expired", "code-just-sent", "no-mail-address", "not-your-mailbox", "address-in-use", "shared-address"];
  const near = $derived(failed?.error instanceof ApiError && TYPED.includes(failed.error.problem.code) ? failed.error.problem : undefined);
  const now = (n: MailAddress) => (n.address ? `Done. I write to ${n.address} from now on.` : "Done. I have no mail address of yours any more.");
  const useMailbox = () => put(v.mailbox!, "writing to your mailbox", now);
  const takeOut = () => put("", "taking your address out", now);
  const back = (address: string) => put(address, "going back", (n) => `I write to ${n.address} again.`);
  function ask(e: SubmitEvent) {
    e.preventDefault();
    if (typed?.trim()) put(typed.trim(), "changing your address", now);
  }
  function type(e: Event & { currentTarget: HTMLInputElement }) {
    code = e.currentTarget.value = digits(e.currentTarget.value);
    if (code.length === 6) confirm();
  }
  const confirm = () => v.waiting && put(v.waiting.address, "checking the code", now, code);
  const focus = (el: HTMLInputElement) => el.focus();
  // Escape closes the field, not the sheet.
  const stop = (e: KeyboardEvent) => e.key === "Escape" && (e.stopPropagation(), (typed = null), (dropped = v.waiting?.address ?? ""));
  // A code they do not want to type after all.
  let dropped = $state("");
  const waiting = $derived(v.waiting && v.waiting.address !== dropped ? v.waiting : undefined);
</script>

{#if said}
  <p class="said" role="status"><Icon name="check" size={14} /><span>{said.text}</span>{#if said.undo}{@const before = said.undo}<button class="lk" disabled={busy} onclick={() => back(before)}>Undo</button>{/if}</p>
{/if}

<div class="pic">
  <Wires wires={[{ from: "me", to: "box", state: here ? "works" : "rest" }, { from: "me", to: "out", state: outside ? "works" : "rest" }]} />
  <span class="face" data-at="me"><Mascot mood={waiting ? "listen" : v.address ? "happy" : "worry"} size={56} ring /></span>
  <ul>
    {#if v.mailbox}
      <li class:on={here} data-at="box">
        <span class="ic"><Icon name="mx" size={20} /></span>
        <span class="nm"><b>Your mailbox here</b><small>{v.mailbox}</small></span>
        {#if here}<span class="now"><Icon name="check" size={14} />Mail goes here</span>
        {:else}<button class="b p" disabled={busy} onclick={useMailbox}>Write me here</button>{/if}
      </li>
    {:else if v.makesMailboxes && admin}
      <li class="none" data-at="box">
        <span class="ic"><Icon name="mx" size={20} /></span>
        <span class="nm"><b>A mailbox of your own here</b><small>Then private mail stays private</small></span>
        <a class="b" href="/mail">Create one ›</a>
      </li>
    {/if}
    {#if outside}
      {@const logo = mark([mailService(outside)])}
      <li class="on" data-at="out">
        {#if logo}<AppIcon title={outside} mark={logo} size={40} />{:else}<span class="ic"><Icon name="mail" size={20} /></span>{/if}
        <span class="nm"><b>{outside}</b><small>Mail goes here</small></span>
        <button class="b" disabled={busy} onclick={() => (v.mailbox ? takeOut() : (sure = true))}>Take it out</button>
      </li>
      {#if sure}
        <li class="ask" role="alert">
          <p>{warned ? (channels ? "Then warnings reach you in your channels only." : "Then no warning reaches you outside the console.") : "Then I can only answer you in here."}{v.assistant ? " Your assistant sleeps until you give me another one." : ""} If you forget your password, an admin hands you a new one.</p>
          <span><button class="b p" disabled={busy} onclick={takeOut}>Take it out</button><button class="b" onclick={() => (sure = false)}>Keep it</button></span>
        </li>
      {/if}
    {/if}
    {#if waiting}
      <li class="code" data-at={outside ? undefined : "out"}>
        <label for="mail-code" role={near ? "alert" : undefined}><b>{near?.error ?? "I sent you a code"}</b><small>{near?.detail ?? `It is in the inbox of ${waiting.address}`}</small></label>
        <input id="mail-code" class:no={near} aria-invalid={!!near} value={code} oninput={type} onkeydown={stop} use:focus inputmode="numeric" autocomplete="one-time-code" placeholder="000000" readonly={busy} />
        <span class="more">
          {#if again}<small>A new one is on its way.</small>{:else}<button class="lk" disabled={busy} onclick={() => ((again = true), (typed = waiting.address), put(waiting.address, "sending a new code", now))}>Nothing there? Send a new code</button>{/if}
          <button class="lk" disabled={busy} onclick={() => ((dropped = waiting.address), (typed = ""), (failed = null))}>Another address</button>
        </span>
      </li>
    {:else if typed !== null}
      <li class="new" data-at={outside ? undefined : "out"}>
        <form onsubmit={ask}>
          <label for="mail-new"><b>{near?.error ?? "Another address"}</b></label>
          {#if near?.detail}<small role="alert">{near.detail}</small>{/if}
          <span><input id="mail-new" class:no={near} aria-invalid={!!near} type="email" spellcheck="false" bind:value={typed} onkeydown={stop} use:focus required autocomplete="email" placeholder="you@example.com" /><button class="b p" disabled={busy || !typed.trim()}>{busy ? "…" : v.sendsMail ? "Send me a code" : "Use it"}</button></span>
        </form>
      </li>
    {:else}
      <li class="add" data-at={outside ? undefined : "out"}>
        <button onclick={() => ((typed = ""), (dropped = ""), (said = null), (failed = null))}><span class="ic"><Icon name="plus" size={18} /></span><b>{v.address || v.mailbox ? "Another address" : "Add your mail address"}</b></button>
      </li>
    {/if}
  </ul>
</div>
{#if failed && !near}<Failure error={failed.error} doing={failed.doing} />{/if}

<ul class="facts" aria-label="What changes with it">
  <li><Icon name="lock" size={16} /><span><b>Your sign-in stays</b>Name and password as before</span></li>
  <li><Icon name="apps" size={16} /><span><b>Your apps come along</b>They know the new address at your next sign-in</span></li>
  <li><Icon name="key" size={16} /><span><b>Password forgotten?</b>{here || !v.address ? "An admin hands you a new one" : "The sign-in page sends you a link here"}</span></li>
</ul>

<style>
  .said {
    display: flex;
    align-items: baseline;
    gap: 8px;
    margin: 0 0 var(--s4);
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  .pic {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--s5) clamp(28px, 9cqw, 56px);
    margin-bottom: var(--s4);
  }
  ul {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .pic li:not(.add, .ask) {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 12px;
    min-height: 68px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .pic li.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ic {
    flex: none;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
  }
  .on .ic {
    background: var(--ink);
    color: var(--bg-page);
  }
  .nm {
    flex: 1 1 116px;
    min-width: 0;
    display: grid;
    gap: 2px;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .now {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .add button {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 8px 14px;
    border: 1.5px dashed var(--line);
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .add button:hover {
    background: var(--tint-ink);
  }
  .add .ic {
    background: var(--bg-page);
    color: var(--ink);
  }
  .ask {
    display: grid;
    gap: 10px;
    padding: 0 14px 6px;
    font-size: var(--t-sm);
  }
  .ask p {
    margin: 0;
    line-height: 1.45;
    text-wrap: pretty;
  }
  .ask span {
    display: flex;
    gap: 6px;
  }
  form {
    width: 100%;
    display: grid;
    gap: 8px;
  }
  form > span {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  input {
    height: 40px;
    min-width: 0;
    padding: 0 14px;
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
  }
  form input {
    flex: 1 1 180px;
  }
  form .b {
    height: 40px;
  }
  .code label {
    flex: 1 1 150px;
    display: grid;
    gap: 2px;
  }
  /* Six digits, spread like the ones in the mail. */
  .code input {
    flex: none;
    width: 172px;
    height: 48px;
    font-size: var(--t-title);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    letter-spacing: 0.24em;
    text-align: center;
  }
  input.no {
    border-color: var(--bad);
  }
  .code input::placeholder {
    color: var(--line);
  }
  .more {
    flex: 1 0 100%;
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 6px 16px;
    font-size: var(--t-cap);
  }
  .facts {
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s3) var(--s4);
    margin-top: var(--s5);
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.4;
  }
  .facts li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px;
  }
  .facts b {
    display: block;
    font-size: var(--t-cap);
    color: var(--ink);
  }
  @container sheet (max-width: 520px) {
    .pic,
    .facts {
      grid-template-columns: minmax(0, 1fr);
    }
    .face {
      justify-self: center;
    }
  }
</style>
