<script lang="ts">
  // The person's own assistant in the cell (E-502 to E-506): switch it on
  // with one sign-in, write it a mail, see what it spent and when it keeps
  // quiet, set both right there, pause it, remove it with its memory. The identity sends the browser back here with the code of the
  // sign-in, which this page hands to the API.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { money } from "../../lib/deploy";
  import { mark } from "../../lib/logos";
  import type { MailAddress as Mail } from "../../lib/mailaddress";
  import { hh, hourIn } from "../../lib/soul";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Amount from "../ai/Amount.svelte";
  import Copy from "../guide/Copy.svelte";
  import Day from "./Day.svelte";
  import MailAddress from "./MailAddress.svelte";
  import { holds } from "../../ds/holds";
  import Fence from "../../ds/page/Fence.svelte";

  type Mine = components["schemas"]["MyAssistant"];
  let { admin, mine = $bindable() }: { admin: boolean; /** What the API says of it, for the page's picture too. */ mine: Mine | null } = $props();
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
      said = error === "access_denied" ? "You did not agree, so nothing changed." : `The sign-in did not finish (${q.get("error_description") || error}). Try again.`;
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
  const change = (body: { name?: string; paused?: boolean; limit?: number; quietFrom?: string; quietTo?: string }, id: string, what: string) =>
    act(id, what, async () => {
      mine = must(await api.PATCH("/v0/me/assistant", { body }));
    });

  // What its person calls it; null while nobody renames it.
  let naming = $state<string | null>(null);
  async function rename(e: SubmitEvent) {
    e.preventDefault();
    const name = naming?.trim();
    if (!name || name === mine?.name) naming = null;
    else if (await change({ name }, "name", "renaming it")) naming = null;
  }
  const called = (el: HTMLInputElement) => el.select();

  let removing = $state(false);
  const remove = () =>
    act("remove", "removing it", async () => {
      must(await api.DELETE("/v0/me/assistant"));
      removing = false;
      await load();
    });

  // Where they read mail, for an assistant that has nowhere to write (E-953).
  let mail = $state<Mail | null>(null);
  const askMail = () =>
    act("mail", "reading your mail address", async () => {
      mail = must(await api.GET("/v0/me/mail-address"));
    });

  // Its limit and quiet hours as the person moves them; null while they are
  // what is saved.
  let limit = $state<number | null>(null);
  let touched = $state(false);
  let moving = $state<{ from: number; until: number } | null>(null);
  const hour = (t: string) => +t.split(":")[0]! + +(t.split(":")[1] ?? 0) / 60;
  const from = $derived(moving?.from ?? hour(mine?.quietFrom ?? "0"));
  const until = $derived(moving?.until ?? hour(mine?.quietTo ?? "0"));
  async function saveLimit() {
    if (await change({ limit: limit ?? 0 }, "limit", "saving its limit")) touched = false;
  }
  async function saveQuiet() {
    if (!moving) return;
    const { from, until } = moving;
    await change({ quietFrom: hh(from), quietTo: hh(until) }, "quiet", "saving its quiet hours");
    moving = null;
  }

  const live = $derived(!!mine && (mine.state === "starting" || mine.state === "removing" || mine.changing || busy === "signin"));
  const LABEL: Record<Mine["state"], string> = {
    off: "One that answers your mail",
    starting: "It starts",
    running: "It works for you",
    paused: "Paused",
    stopped: "Stopped by an admin",
    noAddress: "It cannot reach you",
    signedOut: "It is signed out",
    failed: "It does not start",
    removing: "It is being removed",
  };
  const fmt = (n: number) => money(n, mine?.currency || "USD");
  const sign = $derived(/^[A-Za-z]{3}$/.test(mine?.currency ?? "") ? (new Intl.NumberFormat("en", { style: "currency", currency: mine!.currency }).formatToParts(0).find((p) => p.type === "currency")?.value ?? "") : "");
  const mood = $derived(live ? "work" : mine?.state === "paused" || mine?.state === "stopped" ? "sleep" : mine?.state === "failed" || mine?.state === "signedOut" || mine?.state === "noAddress" ? "need" : "");

  // What people ask it most, as a mail to start from.
  const asks = [
    ["Remind me every month", "Remind me every month, a week before the VAT deadline, and prepare the numbers from our accounting app."],
    ["A weekly summary", "Every Monday morning, tell me what changed last week in the apps I use."],
    ["My day", "What is on my plate today? Look at my mail and my tasks."],
  ] as const;
  const mailto = (subject: string, body: string) => `mailto:${mine?.address}?subject=${encodeURIComponent(subject)}&body=${encodeURIComponent(body)}`;
</script>

{#snippet tell()}<button class="b p" disabled={!!busy} onclick={askMail}><Icon name="mail" size={14} />{busy === "mail" ? "One moment …" : "Say where you read mail"}</button>{/snippet}

<section class="dsec own" class:offer={mine?.state === "off"} id="own" {@attach holds("assistant/own", !!mine || !!lost)}><Fence>
  {#if !mine}
    {#if lost}<Failure error={lost} doing="reading your assistant" onretry={load} />{:else}<div class="ds-b first"><b>Looking at your assistant …</b></div>{/if}
  {:else}
    <div class="l">
      <div class="ds-b first">
        <b class:agentv={live}>{LABEL[mine.state]}</b>
        {#if mine.state !== "off" && mine.why}<span>{mine.why}</span>{/if}
      </div>

      {#if mine.state === "off"}
        <div class="facts">
          <span><Icon name="card" size={14} />Up to {fmt(mine.maxLimit)} a month</span>
          <span><Icon name="moon" size={14} />{mine.quietFrom} to {mine.quietTo}</span>
          <span><Icon name="server" size={14} />{mine.memory} of memory</span>
        </div>
        {#if mine.needsAddress}
          <p class="small">{mine.unavailable}</p>
          <div class="pact">{@render tell()}</div>
        {:else}
          {#if mine.unavailable}<p class="small bad"><Icon name="lock" size={14} />{mine.unavailable}{#if admin}{" "}<a class="lk" href="/guide/own-assistant#everyone-s-assistants">What an admin changes ›</a>{/if}</p>{/if}
          <div class="pact"><button class="b p" disabled={!!mine.unavailable || !!busy} onclick={switchOn}><Icon name="spark" size={14} />{busy === "on" ? "Opening the sign-in …" : "Switch on my assistant"}</button></div>
        {/if}
      {:else}
        {#if mine.state === "signedOut" || mine.state === "failed"}
          <div class="pact">
            <button class="b p" disabled={!!busy} onclick={switchOn}><Icon name="key" size={14} />{mine.state === "failed" ? "Sign it in and start it again" : "Sign it in again"}</button>
            <a class="b" href="/guide/own-assistant#if-it-does-not-work">What to do</a>
          </div>
        {/if}
        {#if mine.state === "noAddress"}<div class="pact">{@render tell()}</div>{/if}
        {#if mine.address && mine.state !== "removing" && mine.state !== "noAddress"}
          <div class="addr"><Copy value={mine.address} box label="Its address" /></div>
          {#if mine.state === "running"}
            <div class="asks">{#each asks as [subject, body]}<a href={mailto(subject, body)}><Icon name="mail" size={14} />{subject}</a>{/each}</div>
            <div class="pact"><a class="b p" href="mailto:{mine.address}"><Icon name="mail" size={14} />Write to it</a></div>
          {/if}
        {/if}
      {/if}
      {#if failed}<div class="fl"><Failure error={failed.error} doing={failed.what} onretry={failed.again} /></div>{/if}
      {#if said}<p class="small" role="status">{said}</p>{/if}
    </div>

    {#if mine.state === "off"}
      <div class="pic" aria-label="An example">
        <span class="cap2">An example</span>
        <div class="mail you"><p>Remind me of the VAT every month.</p><span class="fa">You</span></div>
        <div class="mail it"><AppIcon title="Your assistant" mark={mark(["hermes"])} size={32} /><p>Done, always on the 3rd.</p></div>
        <div class="mail it later"><AppIcon title="Your assistant" mark={mark(["hermes"])} size={32} /><p><small>On the 3rd, 08:00</small>Two receipts are missing. Shall I ask?</p></div>
      </div>
    {:else}
      <div class="pic">
        <div class="who"><AppIcon title="Your assistant" mark={mark(["hermes"])} state={mood} size={48} />{#if naming === null}<span class="nm">{mine.name || "Your assistant"}<small>{mine.software}{mine.since ? `, switched on ${ago(mine.since)}` : ""}</small></span>
          {#if mine.state !== "removing" && mine.state !== "starting"}<button class="b" disabled={!!busy || mine.changing} onclick={() => (naming = mine!.name ?? "")}>Rename</button>{/if}
        {:else}<form class="nf" onsubmit={rename}>
          <input aria-label="What you call it" maxlength="60" autocomplete="off" bind:value={naming} {@attach called} onkeydown={(e) => e.key === "Escape" && (e.stopPropagation(), (naming = null))} />
          <button class="b p" disabled={!!busy || !naming.trim()}>{busy === "name" ? "Saving …" : "Save"}</button>
          <button type="button" class="b" onclick={() => (naming = null)}>Cancel</button>
        </form>{/if}</div>
        {#if mine.state !== "removing"}
          <div class="m">
            <div class="h"><b class:bad={mine.reached}>{fmt(mine.spent)}<small>{" "}of {fmt(mine.limit)} this month</small></b></div>
            <Bar pct={mine.limit ? (mine.spent / mine.limit) * 100 : 100} bad={mine.reached} label="{fmt(mine.spent)} of {fmt(mine.limit)} spent this month" />
            <div class="h lim">
              <span>At most a month{#if mine.maxLimit > mine.limit}<small>up to {fmt(mine.maxLimit)}</small>{/if}</span>
              <Amount bind:value={() => (touched ? limit : mine!.limit), (v) => ((limit = v), (touched = true))} label="Spend at most a month" {sign} none="0" by={1} />
              {#if touched && (limit ?? 0) !== mine.limit}<button class="b p" disabled={!!busy || (limit ?? 0) > mine.maxLimit} onclick={saveLimit}>{busy === "limit" ? "Saving …" : "Save"}</button>{/if}
            </div>
          </div>
          <div class="m">
            <div class="h"><span>{from === until ? "No quiet hours" : `Quiet from ${hh(from)} until ${hh(until)}`}<small>Morning brief at {hh(until)}, Monday to Friday</small></span></div>
            <Day small step={0.5} bind:from={() => from, (v) => (moving = { from: v, until })} bind:until={() => until, (v) => (moving = { from, until: v })} now={hourIn(mine.timeZone)} ondone={saveQuiet} />
            {#if from === until}<button type="button" class="lk nights" onclick={() => ((moving = { from: 20, until: 7 }), saveQuiet())}>Quiet from 20:00 until 07:00 ›</button>{/if}
          </div>
        {/if}
      </div>
      {#if mine.state !== "removing"}
        <div class="foot">
          {#if removing}
            <div class="cfm" role="alertdialog" aria-labelledby="h-remove">
              <b id="h-remove">Remove your assistant and its memory?</b>
              <p class="small">What it learned, its schedules and every mail in it go for good.</p>
              <div class="pact">
                <button class="b bad" disabled={!!busy} onclick={remove}>{busy === "remove" ? "Removing …" : "Yes, remove it and its memory"}</button>
                <button class="b" onclick={() => (removing = false)}>Keep it</button>
              </div>
            </div>
          {:else}
            {#if mine.state !== "stopped"}<button class="b" disabled={!!busy || mine.changing} onclick={() => change({ paused: !mine!.paused }, "pause", mine!.paused ? "starting it again" : "pausing it")}>{mine.paused ? "Start it again" : "Pause"}</button>{/if}
            <button class="b" disabled={!!busy} onclick={() => (removing = true)}>Remove</button>
          {/if}
        </div>
      {/if}
    {/if}
  {/if}
</Fence></section>

{#if mail}<Sheet title="Where I write you" icon="mail" wide onclose={() => ((mail = null), load())}><MailAddress v={mail} {admin} warned={false} channels={0} onchange={(v) => (mail = v)} /></Sheet>{/if}

<style>
  .own {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: var(--s5) var(--s8);
    align-items: start;
  }
  .own.offer {
    align-items: center;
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
  .fl,
  .addr {
    margin-top: var(--s4);
  }
  .b {
    text-decoration: none;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
    box-shadow: none;
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s4);
  }
  .facts span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 14px 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .asks {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s4);
  }
  .asks a {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 14px 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    text-decoration: none;
  }
  .asks a:is(:hover, :focus-visible) {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .pic {
    display: grid;
    gap: var(--s4);
    padding: 20px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  /* Off: what a mail to it and its answers read like. */
  .mail {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: end;
    padding-right: 32px;
  }
  .mail.you {
    grid-template-columns: minmax(0, 1fr) 32px;
    padding: 0 0 0 32px;
  }
  .mail p {
    margin: 0;
    padding: 12px 16px;
    border-radius: var(--r-lg) var(--r-lg) var(--r-lg) 4px;
    background: var(--surface);
    font-size: var(--t-sm);
    line-height: 1.45;
    text-wrap: pretty;
  }
  .mail.you p {
    border-radius: var(--r-lg) var(--r-lg) 4px var(--r-lg);
    background: var(--ink);
    color: var(--bg-page);
  }
  .mail small {
    display: block;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
    font-size: 10px;
    font-weight: 600;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .who .nm {
    min-width: 0;
    font-weight: 600;
    font-size: var(--t-body);
  }
  .who small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .who .nm {
    flex: 1;
  }
  .nf {
    align-items: center;
    flex: 1;
    min-width: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .nf input {
    flex: 1 1 190px;
    min-width: 0;
    height: 40px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    box-shadow: inset 0 0 0 1px var(--edge);
    color: inherit;
    font: inherit;
    font-weight: 500;
  }
  .nf input:focus-visible {
    outline: 0;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .m {
    display: grid;
    gap: 10px;
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .h {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    font-size: var(--t-sm);
  }
  .h > span {
    flex: 1 1 130px;
    font-weight: 600;
  }
  .h small {
    display: block;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .h b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    font-variant-numeric: tabular-nums;
  }
  .h b small {
    display: inline;
    letter-spacing: 0;
  }
  .h b.bad {
    color: var(--bad);
  }
  .nights {
    justify-self: start;
    padding: 0;
    font-size: var(--t-sm);
  }
  .lim .b {
    height: 32px;
  }
  .foot {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
  }
  .foot .cfm {
    flex: 1;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .mail {
      animation: rise 0.5s var(--ease) 0.2s backwards;
    }
    :global(:root[data-lv]) .mail.it {
      animation-delay: 0.7s;
    }
    :global(:root[data-lv]) .mail.later {
      animation-delay: 1.3s;
    }
  }
  @media (max-width: 1000px) {
    .own {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
