<script lang="ts">
  // The person's own assistant in the cell (E-502 to E-506): switch it on
  // with one sign-in, write it a mail, see what it spent and when it keeps
  // quiet, pause it, set its limit and quiet hours, remove it with its
  // memory. The identity sends the browser back here with the code of the
  // sign-in, which this page hands to the API.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import { mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Copy from "../guide/Copy.svelte";

  let { admin }: { admin: boolean } = $props();
  type Mine = components["schemas"]["MyAssistant"];
  let mine = $state<Mine | null>(null);
  // A failed read shows until the next read works; a failed action until the next one.
  let lost = $state<unknown>(null);
  let failed = $state<{ what: string; error: unknown; again: () => void } | null>(null);
  let said = $state("");
  let busy = $state("");

  async function load() {
    try {
      mine = must(await api.GET("/v0/me/assistant"));
      lost = null;
    } catch (e) {
      lost = e;
    }
  }

  // Back from the sign-in: the code goes to the API, the address loses it.
  async function back() {
    const q = new URLSearchParams(location.search);
    const code = q.get("code"), state = q.get("state"), error = q.get("error");
    if (!code && !error) return;
    history.replaceState(null, "", location.pathname);
    if (error) {
      said = error === "access_denied" ? "You did not agree on the sign-in page, so your assistant stays as it was. Switch it on again when you want it." : `The sign-in did not finish (${q.get("error_description") || error}). Try again.`;
      return;
    }
    await act("signin", "signing in your assistant", async () => {
      mine = must(await api.POST("/v0/me/assistant/signin", { body: { code: code!, state: state ?? "" } }));
    });
  }

  $effect(() => {
    back().then(load);
    const t = setInterval(load, 4000);
    return () => clearInterval(t);
  });

  async function act(id: string, what: string, run: () => Promise<unknown>) {
    busy = id;
    failed = null;
    said = "";
    try {
      await run();
      return true;
    } catch (e) {
      failed = { what, error: e, again: () => act(id, what, run) };
      return false;
    } finally {
      busy = "";
    }
  }
  // The button stays busy while the browser leaves for the sign-in.
  async function switchOn() {
    busy = "on";
    failed = null;
    try {
      location.assign(must(await api.POST("/v0/me/assistant")).authorizeUrl);
    } catch (e) {
      failed = { what: "opening the sign-in", error: e, again: switchOn };
      busy = "";
    }
  }
  const change = (body: { paused?: boolean; limit?: number; quietFrom?: string; quietTo?: string }, id: string, what: string) =>
    act(id, what, async () => {
      mine = must(await api.PATCH("/v0/me/assistant", { body }));
    });

  let removing = $state(false);
  const remove = () =>
    act("remove", "removing it", async () => {
      must(await api.DELETE("/v0/me/assistant"));
      removing = false;
      await load();
    });

  // The settings: open on a click, with the values it has now.
  let editing = $state(false);
  let limit = $state(0);
  let quietFrom = $state("");
  let quietTo = $state("");
  function edit() {
    if (!mine) return;
    [limit, quietFrom, quietTo] = [mine.limit, mine.quietFrom, mine.quietTo];
    failed = null;
    editing = true;
  }
  async function save(e: SubmitEvent) {
    e.preventDefault();
    if (await change({ limit, quietFrom, quietTo }, "save", "saving the limit and quiet hours")) editing = false;
  }

  const on = $derived(!!mine && mine.state !== "off");
  const live = $derived(!!mine && (mine.state === "starting" || mine.state === "removing" || mine.changing || busy === "signin"));
  const LABEL: Record<Mine["state"], string> = {
    off: "Your own assistant, by mail",
    starting: "It starts",
    running: "It works for you",
    paused: "Paused",
    stopped: "Stopped by an admin",
    signedOut: "It is signed out",
    failed: "It does not start",
    removing: "It is being removed",
  };
  const fmt = (n: number) => money(n, mine?.currency || "USD");
  const hour = (t: string) => +t.split(":")[0]! + +(t.split(":")[1] ?? 0) / 60;
  const pc = (h: number) => `${((h / 24) * 100).toFixed(2)}%`;
  // Quiet as spans of the day: across midnight it is two.
  const calm = $derived.by((): [number, number][] => {
    if (!mine) return [];
    const [a, b] = [hour(mine.quietFrom), hour(mine.quietTo)];
    return a === b ? [] : a < b ? [[a, b]] : [[a, 24], [0, b]];
  });

  // What people ask it most, as a mail to start from.
  const asks = [
    ["Remind me every month", "Remind me every month, a week before the VAT deadline, and prepare the numbers from our accounting app."],
    ["A weekly summary", "Every Monday morning, tell me what changed last week in the apps I use."],
    ["My day", "What is on my plate today? Look at my mail and my tasks."],
  ] as const;
  const mailto = (subject: string, body: string) => `mailto:${mine?.address}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
</script>

<div class="dh"><span class="ct"><Icon name="spark" /><span>Your assistant in the cell</span></span>{#if mine?.software}<span class="dh-n">{mine.software}</span>{/if}</div>
<div class="dwrap">
  <section class="dsec st-top own">
    {#if !mine}
      {#if lost}<Failure error={lost} doing="reading your assistant" onretry={load} />{:else}<div class="ds-b first"><b>Looking at your assistant …</b></div>{/if}
    {:else}
      <div>
        <div class="ds-b first">
          <b class:agentv={live}>{LABEL[mine.state]}</b>
          <span>{mine.state === "off" ? "It lives in the cell and works in your name, with your rights. Write it a mail: it remembers, does what comes back each month, and asks you first for what cannot be undone." : mine.why || (mine.since ? `On since ${ago(mine.since)}. Write it a mail; it asks you first for anything that cannot be undone.` : "Write it a mail; it asks you first for anything that cannot be undone.")}</span>
        </div>

        {#if mine.state === "off"}
          <div class="rail how">
            {#each [["key", "Agree once", "The sign-in page asks you to let it work in your name."], ["mail", "It writes you", "Minutes later, from its own address in the cell."], ["spark", "Mail it what you need", "It works in your apps, keeps schedules, sends a morning brief."]] as const as [icon, title, note] (title)}
              <div class="prow"><span class="mt neu"><Icon name={icon} /></span><span class="nm">{title}<small>{note}</small></span></div>
            {/each}
          </div>
          {#if mine.unavailable}<p class="small bad"><Icon name="lock" size={14} />{mine.unavailable}{#if admin}{" "}<a class="lk" href="/guide/own-assistant#everyone-s-assistants">What an admin changes ›</a>{/if}</p>{/if}
          <div class="pact">
            <button class="b p" disabled={!!mine.unavailable || !!busy} onclick={switchOn}><Icon name="spark" size={14} />{busy === "on" ? "Opening the sign-in …" : "Switch on my assistant"}</button>
          </div>
          <p class="small">Up to {fmt(mine.maxLimit)} a month, quiet {mine.quietFrom} to {mine.quietTo}. While on it takes {mine.memory} of the cell's memory.</p>
        {:else}
          {#if mine.state === "signedOut" || mine.state === "failed"}
            <div class="pact">
              <button class="b p" disabled={!!busy} onclick={switchOn}><Icon name="key" size={14} />{mine.state === "failed" ? "Sign it in and start it again" : "Sign it in again"}</button>
              <a class="b" href="/guide/own-assistant#if-it-does-not-work">What to do</a>
            </div>
          {/if}
          {#if mine.address && mine.state !== "removing"}
            <div class="pline0 addr"><span class="cap2">Its address</span><Copy value={mine.address} />{#if mine.state === "running"}<a class="b p" href="mailto:{mine.address}"><Icon name="mail" size={14} />Write to it</a>{/if}</div>
            {#if mine.state === "running"}
              <div class="tk-sug" aria-label="Mails to start from">{#each asks as [subject, body] (subject)}<a href={mailto(subject, body)}>{body}</a>{/each}</div>
            {/if}
          {/if}

          {#if mine.state !== "removing"}
            {#if editing}
              <form class="ed" onsubmit={save}>
                <label>Spend at most a month<span class="money"><input type="number" min="0" max={mine.maxLimit} step="0.5" bind:value={limit} required />{mine.currency}</span><small>Up to {fmt(mine.maxLimit)}, as an admin allows.</small></label>
                <label>Quiet from<input type="time" bind:value={quietFrom} required /></label>
                <label>Until<input type="time" bind:value={quietTo} required /><small>Its morning brief comes then.</small></label>
                <div class="pact">
                  <button class="b p" disabled={!!busy}>{busy === "save" ? "Saving …" : "Save"}</button>
                  <button type="button" class="b" onclick={() => (editing = false)}>Cancel</button>
                </div>
              </form>
            {:else if removing}
              <div class="ed warn" role="alertdialog" aria-labelledby="h-remove">
                <b id="h-remove">Remove your assistant and its memory?</b>
                <p class="small">What it learned about you, its schedules, its mailbox and every mail in it go for good. You can switch on a new one later, which starts from nothing.</p>
                <div class="pact">
                  <button class="b bad" disabled={!!busy} onclick={remove}>{busy === "remove" ? "Removing …" : "Yes, remove it and its memory"}</button>
                  <button class="b" onclick={() => (removing = false)}>Keep it</button>
                </div>
              </div>
            {:else}
              <div class="pact">
                {#if mine.state !== "stopped"}
                  <button class="b" disabled={!!busy || mine.changing} onclick={() => change({ paused: !mine!.paused }, "pause", mine!.paused ? "starting it again" : "pausing it")}>{mine.paused ? "Start it again" : "Pause"}</button>
                {/if}
                <button class="b" disabled={!!busy} onclick={edit}>Limit and quiet hours</button>
                <button class="b" disabled={!!busy} onclick={() => (removing = true)}>Remove</button>
              </div>
            {/if}
          {/if}
        {/if}
        {#if failed}<div class="fl"><Failure error={failed.error} doing={failed.what} onretry={failed.again} /></div>{/if}
        {#if said}<p class="small said" role="status">{said}</p>{/if}
      </div>

      <div class="st-ch">
        {#if mine.state === "off"}
          <div class="sayb" aria-label="An example">
            <span class="cap2">Example</span>
            <div class="mail you"><span class="fa">You</span><p>Remind me every month, a week before the VAT deadline, and prepare the numbers.</p></div>
            <div class="mail it"><AppIcon title="Your assistant" mark={mark(["hermes"])} size={28} /><p>Done. On the 3rd of each month you get the numbers from your accounting app, ready to check.</p></div>
          </div>
        {:else}
          <div class="pic">
            <div class="who"><AppIcon title="Your assistant" mark={mark(["hermes"])} state={live ? "work" : mine.state === "paused" || mine.state === "stopped" ? "sleep" : mine.state === "failed" || mine.state === "signedOut" ? "need" : ""} size={48} /><span class="nm">Hermes<small>{mine.address ?? "your assistant"}</small></span></div>
            <div class="tl">
              <div><span class="cap2">This month</span><b class:bad={mine.reached}>{fmt(mine.spent)} <small>of {fmt(mine.limit)}</small></b><Bar pct={mine.limit ? (mine.spent / mine.limit) * 100 : 100} bad={mine.reached} label="{fmt(mine.spent)} of {fmt(mine.limit)} spent this month" /></div>
              <div>
                <span class="cap2">Quiet {mine.quietFrom} to {mine.quietTo}</span>
                <div class="qd" role="img" aria-label="Quiet from {mine.quietFrom} to {mine.quietTo}, {mine.timeZone}">
                  <i class="qd-a"></i>
                  {#each calm as [a, b] (a)}<i class="qd-q" style:left={pc(a)} style:width={pc(b - a)}></i>{/each}
                </div>
                <small>Morning brief at {mine.quietTo}, Monday to Friday</small>
              </div>
            </div>
            <p class="small"><Icon name="lock" size={13} />It takes orders only from your mail, never from what it reads.</p>
          </div>
        {/if}
      </div>
    {/if}
  </section>
</div>

<style>
  .own {
    align-items: start;
  }
  .small {
    display: flex;
    align-items: center;
    gap: 6px;
    flex-wrap: wrap;
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .small.bad {
    color: var(--bad);
  }
  .fl {
    margin-top: var(--s3);
  }
  .b {
    text-decoration: none;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
    box-shadow: none;
  }
  /* Off: the three steps as one path. */
  .how {
    margin-top: var(--s4);
  }
  .how::before {
    top: 28px;
    bottom: 28px;
  }
  .how .prow {
    border-top: 0;
    padding: 6px 0;
  }
  .how .mt {
    width: 32px;
    height: 32px;
    box-shadow: 0 0 0 4px var(--surface);
  }
  .how .mt :global(svg) {
    width: 16px;
    height: 16px;
  }
  .addr {
    margin-top: var(--s4);
    gap: 8px 12px;
  }
  .addr .cap2 {
    margin: 0;
  }
  .tk-sug {
    margin-top: 4px;
  }
  .tk-sug a {
    min-height: 30px;
    display: inline-flex;
    align-items: center;
    padding: 4px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--ink);
    text-decoration: none;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .tk-sug a:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ed {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, auto));
    justify-content: start;
    align-items: start;
    gap: 12px 16px;
    margin-top: var(--s4);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .ed.warn {
    display: block;
  }
  .ed .pact {
    grid-column: 1 / -1;
    margin-top: 0;
  }
  .ed label {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  .ed small {
    font-size: var(--t-cap);
  }
  .ed input {
    height: 36px;
    padding: 0 10px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
  }
  .money {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--ink);
  }
  .money input {
    width: 90px;
  }
  /* The picture: an example exchange while off, the month and the day while on. */
  .sayb {
    display: grid;
    gap: 12px;
    padding: 20px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .sayb .cap2 {
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
  }
  .mail {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
  }
  .mail p {
    margin: 0;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
    line-height: 1.4;
    text-wrap: pretty;
  }
  .mail.it p {
    font-weight: 500;
  }
  .fa {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    font-size: 9px;
    font-weight: 600;
  }
  .pic {
    display: grid;
    gap: var(--s4);
    padding: 20px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .who {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .who .nm {
    font-weight: 600;
    font-size: var(--t-body);
    min-width: 0;
  }
  .who small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .tl {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--s4);
  }
  .tl > div {
    display: grid;
    gap: 6px;
    align-content: start;
  }
  .tl b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    font-variant-numeric: tabular-nums;
  }
  .tl b small {
    font-size: var(--t-sm);
    font-weight: 400;
    color: var(--mute);
    letter-spacing: 0;
  }
  .tl b.bad {
    color: var(--bad);
  }
  .tl > div > small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .qd {
    position: relative;
    height: 8px;
    margin: 6px 0 2px;
  }
  .qd i {
    position: absolute;
    top: 0;
    bottom: 0;
  }
  .qd-a {
    left: 0;
    right: 0;
    background: var(--ink);
    border-radius: var(--r-xs);
  }
  .qd-q {
    background: repeating-linear-gradient(135deg, var(--hl3) 0 1.5px, transparent 1.5px 5px), var(--bg-page);
  }
  .pic .small {
    margin: 0;
  }
  @container sec (max-width: 520px) {
    .tl {
      grid-template-columns: minmax(0, 1fr);
    }
    .ed {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
