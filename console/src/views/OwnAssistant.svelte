<script lang="ts">
  // The person's own assistant in the cell (E-502 to E-506): switch it on
  // with one sign-in, write it a mail, see what it spent and when it keeps
  // quiet, pause it, set its limit and quiet hours, remove it with its
  // memory. The identity sends the browser back here with the code of the
  // sign-in, which this page hands to the API.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { money } from "../lib/deploy";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Meter from "../lib/ui/Meter.svelte";

  let { admin }: { admin: boolean } = $props();
  type Mine = components["schemas"]["MyAssistant"];
  let mine = $state<Mine | null>(null);
  let note = $state("");
  // A failed read shows until the next read works; a note of an action stays.
  let loadNote = $state("");
  let busy = $state("");
  const fail = (what: string, e: unknown) => (note = `${what} did not work: ${e instanceof Error ? e.message : String(e)}. Try again.`);

  async function load() {
    try {
      mine = must(await api.GET("/v0/me/assistant"));
      loadNote = "";
    } catch (e) {
      loadNote = `Reading your assistant did not work: ${e instanceof Error ? e.message : String(e)}. Try again.`;
    }
  }

  // Back from the sign-in: the code goes to the API, the address loses it.
  async function back() {
    const q = new URLSearchParams(location.search);
    const code = q.get("code"), state = q.get("state"), error = q.get("error");
    if (!code && !error) return;
    history.replaceState(null, "", location.pathname);
    if (error) {
      note = error === "access_denied" ? "You did not agree on the sign-in page, so your assistant stays as it was. Switch it on again when you want it." : `The sign-in did not finish (${q.get("error_description") || error}). Try again.`;
      return;
    }
    busy = "signin";
    try {
      mine = must(await api.POST("/v0/me/assistant/signin", { body: { code: code!, state: state ?? "" } }));
    } catch (e) {
      fail("Signing in your assistant", e);
    } finally {
      busy = "";
    }
  }

  $effect(() => {
    back().then(load);
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  });

  async function switchOn() {
    busy = "on";
    try {
      location.assign(must(await api.POST("/v0/me/assistant")).authorizeUrl);
    } catch (e) {
      fail("Switching it on", e);
      busy = "";
    }
  }

  async function change(body: { paused?: boolean; limit?: number; quietFrom?: string; quietTo?: string }, what: string) {
    busy = what;
    try {
      mine = must(await api.PATCH("/v0/me/assistant", { body }));
      note = "";
      return true;
    } catch (e) {
      fail(what, e);
      return false;
    } finally {
      busy = "";
    }
  }

  let removing = $state(false);
  async function remove() {
    busy = "remove";
    try {
      must(await api.DELETE("/v0/me/assistant"));
      removing = false;
      note = "";
      await load();
    } catch (e) {
      fail("Removing it", e);
    } finally {
      busy = "";
    }
  }

  // The settings: open on a click, with the values it has now.
  let editing = $state(false);
  let limit = $state(0);
  let quietFrom = $state("");
  let quietTo = $state("");
  function edit() {
    if (!mine) return;
    [limit, quietFrom, quietTo] = [mine.limit, mine.quietFrom, mine.quietTo];
    editing = true;
  }
  async function save() {
    if (await change({ limit, quietFrom, quietTo }, "Saving")) editing = false;
  }

  const on = $derived(!!mine && mine.state !== "off");
  const live = $derived(!!mine && (mine.state === "starting" || mine.state === "removing" || mine.changing || busy === "signin"));
  const tone = $derived(
    !mine ? "" : mine.state === "running" && !mine.reached ? "ok" : mine.state === "failed" || mine.reached || mine.state === "signedOut" ? "warn" : "",
  );
  const label: Record<Mine["state"], string> = {
    off: "Off",
    starting: "Starting",
    running: "Running",
    paused: "Paused",
    stopped: "Stopped by an admin",
    signedOut: "Signed out",
    failed: "Does not start",
    removing: "Being removed",
  };
  const fmt = (n: number) => money(n, mine?.currency || "USD");

  // What people ask it most, as a mail to start from.
  const asks = [
    ["Remind me every month", "Remind me every month, a week before the VAT deadline, and prepare the numbers from our accounting app."],
    ["A weekly summary", "Every Monday morning, tell me what changed last week in the apps I use."],
    ["My day", "What is on my plate today? Look at my mail and my tasks."],
  ] as const;
  const mailto = (subject: string, body: string) => `mailto:${mine?.address}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
</script>

<section class="own" class:on aria-labelledby="h-own">
  <div class="head">
    <Logo keys={["hermes"]} title="Hermes" size={52} busy={live} />
    <div class="what">
      <h2 id="h-own">Your assistant in the cell</h2>
      {#if mine && on}
        <p class="state {tone}" role="status" aria-live="polite"><span class="dot" aria-hidden="true"></span><span>{label[mine.state]}{#if mine.since && mine.state === "running"}<span class="since">, on since {ago(mine.since)}</span>{/if}</span></p>
      {:else}
        <p>Works for you in your name, with your rights. Write it a mail: it remembers, learns what you do each month and does it, and asks you first for what cannot be undone.</p>
      {/if}
    </div>
    {#if mine?.software}<span class="soft">{mine.software}</span>{/if}
  </div>

  {#if mine === null}
    <p class="hint">Reading</p>
  {:else if mine.state === "off"}
    <ol class="how">
      <li><Icon name="key" size={16} /><span><strong>Agree once.</strong> The sign-in page asks you to let it work in your name.</span></li>
      <li><Icon name="mail" size={16} /><span><strong>It writes you.</strong> Minutes later a mail arrives from its own address in the cell.</span></li>
      <li><Icon name="spark" size={16} /><span><strong>Mail it what you need.</strong> It works in your apps, keeps schedules and sends a morning brief.</span></li>
    </ol>
    {#if mine.unavailable}
      <p class="blocked" role="note"><Icon name="lock" size={16} /><span>{mine.unavailable}{#if admin}{" "}<a href="/guide/own-assistant#everyone-s-assistants">What an admin changes</a>{/if}</span></p>
    {/if}
    <div class="row">
      <Button size="lg" disabled={!!mine.unavailable || !!busy} onclick={switchOn}><Icon name="spark" size={16} stroke={2} />{busy === "on" ? "Opening the sign-in" : "Switch on my assistant"}</Button>
      <span class="fine">It may spend up to {fmt(mine.maxLimit)} a month and keeps quiet {mine.quietFrom} to {mine.quietTo}. While on it takes {mine.memory} of the cell's memory.</span>
    </div>
  {:else}
    {#if mine.why && mine.state !== "running"}
      <p class="why {tone}" role="note"><Icon name={mine.state === "failed" || mine.state === "signedOut" ? "alert" : "clock"} size={16} /><span>{mine.why}</span></p>
    {:else if mine.why}
      <p class="why warn" role="note"><Icon name="alert" size={16} /><span>{mine.why}</span></p>
    {/if}

    {#if mine.state === "signedOut" || mine.state === "failed"}
      <div class="row">
        <Button disabled={!!busy} onclick={switchOn}><Icon name="key" size={15} />{mine.state === "failed" ? "Sign it in and start it again" : "Sign it in again"}</Button>
        <Button kind="plain" href="/guide/own-assistant#if-it-does-not-work"><Icon name="book" size={15} />What to do</Button>
      </div>
    {/if}

    {#if mine.address && mine.state !== "removing"}
      <div class="talk">
        <div class="addr">
          <span class="k">Its address</span>
          <CopyValue value={mine.address} />
        </div>
        {#if mine.state === "running"}<Button href="mailto:{mine.address}"><Icon name="mail" size={15} />Write to it</Button>{/if}
      </div>
      {#if mine.state === "running"}
        <div class="asks">
          <span class="k">Try</span>
          {#each asks as [subject, body] (subject)}
            <a href={mailto(subject, body)}>{body}</a>
          {/each}
        </div>
      {/if}
    {/if}

    {#if mine.state !== "removing"}
      <div class="tiles">
        <div class="tile">
          <Meter label="This month" used={mine.spent} limit={mine.limit} format={fmt} hot={mine.reached} icon="bolt" />
          <span class="sub">{mine.limit < mine.maxLimit ? `Your limit; an admin allows up to ${fmt(mine.maxLimit)}.` : "The most an admin allows each."}</span>
        </div>
        <div class="tile">
          <span class="k"><Icon name="moon" size={14} />Quiet</span>
          <strong>{mine.quietFrom} to {mine.quietTo}</strong>
          <span class="sub">Nothing on its own then, {mine.timeZone}.</span>
        </div>
        <div class="tile">
          <span class="k"><Icon name="sun" size={14} />Morning brief</span>
          <strong>{mine.quietTo}, Monday to Friday</strong>
          <span class="sub">By mail; tell it what to cover.</span>
        </div>
      </div>

      <div class="waits">
        <Icon name="lock" size={15} />
        <p>It asks you by mail first for anything that cannot be undone, costs money, reaches outside the cell or widens someone's rights. It takes orders only from your mail, never from what it reads.</p>
      </div>

      {#if editing}
        <form class="edit" onsubmit={(e) => (e.preventDefault(), save())}>
          <label>
            <span>Spend at most a month</span>
            <span class="money"><input type="number" min="0" max={mine.maxLimit} step="0.5" bind:value={limit} required /> {mine.currency}</span>
            <small>Up to {fmt(mine.maxLimit)}, as an admin allows.</small>
          </label>
          <label>
            <span>Quiet from</span>
            <input type="time" bind:value={quietFrom} required />
          </label>
          <label>
            <span>to</span>
            <input type="time" bind:value={quietTo} required />
            <small>Its morning brief comes then.</small>
          </label>
          <div class="row">
            <Button type="submit" disabled={!!busy}>{busy === "Saving" ? "Saving" : "Save"}</Button>
            <Button kind="plain" type="button" onclick={() => (editing = false)}>Cancel</Button>
          </div>
        </form>
      {:else if removing}
        <div class="confirm" role="alertdialog" aria-labelledby="h-remove">
          <strong id="h-remove">Remove your assistant and its memory?</strong>
          <p>What it learned about you, its schedules, its mailbox and every mail in it go for good. This cannot be undone. You can switch on a new one later, which starts from nothing.</p>
          <div class="row">
            <Button kind="warn" disabled={!!busy} onclick={remove}><Icon name="trash" size={14} />{busy === "remove" ? "Removing" : "Yes, remove it and its memory"}</Button>
            <Button kind="plain" onclick={() => (removing = false)}>Keep it</Button>
          </div>
        </div>
      {:else}
        <div class="row actions">
          {#if mine.state !== "stopped"}
            <Button kind="outline" disabled={!!busy || mine.changing} onclick={() => change({ paused: !mine!.paused }, mine!.paused ? "Starting it" : "Pausing it")}>
              <Icon name={mine.paused ? "restart" : "clock"} size={14} />{mine.paused ? "Start it again" : "Pause"}
            </Button>
          {/if}
          <Button kind="outline" disabled={!!busy} onclick={edit}><Icon name="wrench" size={14} />Limit and quiet hours</Button>
          <Button kind="plain" disabled={!!busy} onclick={() => (removing = true)}><Icon name="trash" size={14} />Remove</Button>
        </div>
      {/if}
    {/if}
  {/if}
  {#if note}<p class="note" role="status">{note}</p>{/if}
  {#if loadNote}<p class="note" role="status">{loadNote}</p>{/if}
</section>

<style>
  .own {
    margin: 20px 0 44px;
    padding: 22px 24px 24px;
    border-radius: 18px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .head {
    display: flex;
    align-items: center;
    gap: 16px;
  }
  .what {
    flex: 1;
    min-width: 0;
  }
  .what h2 {
    margin: 0;
    font-size: 19px;
  }
  .what p {
    margin: 4px 0 0;
    max-width: 64ch;
    color: var(--color-text);
  }
  .soft {
    flex: none;
    align-self: flex-start;
    font-size: 12px;
    color: var(--color-muted);
  }
  .state {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 550;
  }
  .since {
    font-weight: 400;
    color: var(--color-muted);
  }
  .dot {
    width: 9px;
    height: 9px;
    border-radius: 50%;
    background: var(--color-muted);
  }
  .state.ok .dot {
    background: var(--color-ok);
    box-shadow: 0 0 0 4px color-mix(in srgb, var(--color-ok) 22%, transparent);
  }
  .state.warn .dot {
    background: var(--color-warn);
  }
  .hint,
  .fine,
  .sub,
  small {
    color: var(--color-muted);
  }
  .how {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
    gap: 12px;
    margin: 22px 0;
    padding: 0;
    list-style: none;
  }
  .how li {
    display: flex;
    gap: 10px;
    padding: 14px;
    border-radius: 12px;
    background: var(--color-surface-2);
    line-height: 1.5;
  }
  .how :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .how strong {
    display: block;
    color: var(--color-ink);
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    margin-top: 16px;
  }
  .fine {
    flex: 1 1 260px;
    font-size: 13px;
  }
  .blocked,
  .why {
    display: flex;
    gap: 10px;
    margin: 16px 0 0;
    padding: 12px 14px;
    border-radius: 12px;
    background: var(--color-surface-2);
    line-height: 1.55;
  }
  .why.warn {
    background: var(--color-warn-bg);
  }
  .blocked :global(svg),
  .why :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .talk {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
    margin-top: 20px;
  }
  .addr {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  .k {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    font-weight: 550;
    color: var(--color-muted);
  }
  .asks {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 14px;
  }
  .asks a {
    padding: 6px 12px;
    border-radius: 999px;
    box-shadow: 0 0 0 1px var(--color-line);
    color: var(--color-text);
    font-size: 13px;
    text-decoration: none;
  }
  .asks a:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .tiles {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
    gap: 12px;
    margin-top: 22px;
  }
  .tile {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 14px 16px;
    border-radius: 12px;
    background: var(--color-surface-2);
  }
  .tile strong {
    color: var(--color-ink);
    font-size: 15px;
  }
  .sub {
    font-size: 12.5px;
  }
  .waits {
    display: flex;
    gap: 10px;
    margin-top: 16px;
    color: var(--color-text);
  }
  .waits :global(svg) {
    flex: none;
    margin-top: 3px;
  }
  .waits p {
    margin: 0;
    max-width: 72ch;
    font-size: 13.5px;
    line-height: 1.55;
  }
  .actions {
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--color-line);
  }
  .edit {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 14px 20px;
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--color-line);
  }
  .edit label {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    font-weight: 550;
  }
  .edit small {
    font-weight: 400;
  }
  .edit .row {
    flex-basis: 100%;
    margin-top: 0;
  }
  .money {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-weight: 400;
  }
  input {
    padding: 7px 10px;
    border: 0;
    border-radius: 9px;
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
    color: var(--color-ink);
    font: inherit;
    font-size: 14px;
  }
  input[type="number"] {
    width: 96px;
  }
  .confirm {
    margin-top: 20px;
    padding: 16px 18px;
    border-radius: 12px;
    background: var(--color-warn-bg);
  }
  .confirm strong {
    color: var(--color-ink);
  }
  .confirm p {
    margin: 6px 0 0;
    max-width: 68ch;
    line-height: 1.55;
  }
  .note {
    margin: 14px 0 0;
    font-size: 13px;
    color: var(--color-text);
  }
  @media (max-width: 640px) {
    .own {
      padding: 18px 16px 20px;
    }
    .head {
      align-items: flex-start;
    }
    .soft {
      display: none;
    }
  }
</style>
