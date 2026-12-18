<script lang="ts">
  // One mail sender (E-541): what it sent today against its usual day and
  // its limit; stop it now, or give it a limit of its own, as a newsletter
  // needs.
  import { api, applied, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { Doing } from "../../../lib/doing.svelte";
  import { ownLimits, type SenderDay } from "../../../lib/mailview";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { ask } from "../../../shell/ask.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import "../../../ds/page/sheet.css";

  type S = components["schemas"];
  let { address = "", today, senders, onchanged, onclose }: { /** Empty: the person names it. */ address?: string; today?: SenderDay; senders: S["MailSenders"]; onchanged: () => unknown; onclose: () => void } = $props();

  let named = $state("");
  const who = $derived(address || named.trim().toLowerCase());
  const own = $derived(ownLimits(senders).find((o) => o.address === who));
  const held = $derived(senders.held?.some((h) => h.address === who));
  const day = $derived(own ? own.day : (senders.day ?? 0));
  const hour = $derived(own ? own.hour : (senders.hour ?? 0));
  const sent = $derived(today?.sent ?? 0);
  const usual = $derived(today?.usual ?? 0);
  // The limit ends the scale; a day past it, or far under it, still shows.
  const most = $derived(Math.max(day, sent, usual, 1));
  const at = (v: number) => `${Math.min(100, (v / most) * 100)}%`;

  const doing = new Doing(() => onchanged());
  let stopping = $state(false);
  let why = $state("");
  const stop = () =>
    doing.act("hold", async () => {
      const a = who;
      must(await api.POST("/v0/mail/senders/{address}/hold", { params: { path: { address: a } }, body: { why: why.trim() || "Stopped by an admin in the console." } }));
      stopping = false;
      return `${a} is stopped. Its mail waits, nothing is lost, and mail to it still arrives.`;
    });
  const go = () =>
    doing.act("hold", async () => must(await api.POST("/v0/mail/senders/{address}/release", { params: { path: { address: who } } })).says ?? `${who} sends again. What waited goes out now.`);

  // A limit of its own, asked as people think of it: how many get the mail.
  let count = $state("");
  const n = $derived(Number(count.replace(/\D/g, "")));
  let advice = $state<string[]>([]);
  const limit = (hourly: number, daily: number) =>
    doing.act("limit", async () => {
      const r = applied(await api.PUT("/v0/mail/sender-limits", { body: { address: who, hour: hourly, day: daily } }));
      advice = Array.isArray(r.advice) ? r.advice.filter((a) => typeof a === "string") : [];
      count = "";
      return r.says ?? "Saved.";
    });
  const valid = $derived(/^[^@\s]+@[^@\s]+$/.test(who));
</script>

<Sheet title={address || "Another sender"} icon="out" mid {onclose}>
  {#if !address}
    <form class="frm name" onsubmit={(e) => e.preventDefault()}><label>Which address sends?<input type="email" bind:value={named} placeholder="newsletter@example.com" autocomplete="off" /></label></form>
  {:else}
    <div class="pcard g">
      <div class="big"><b>{sent.toLocaleString("en")}</b><span>{sent === 1 ? "mail" : "mails"} today, usually {usual.toLocaleString("en")}{today?.bounced ? `, ${today.bounced} came back` : ""}</span></div>
      <div class="bar" role="img" aria-label="{sent} today, {usual} on a usual day, {day ? `at most ${day}` : 'no limit'} a day"><i style:width={at(sent)}></i>{#if usual}<em style:left={at(usual)}></em>{/if}</div>
      <div class="k">{#if usual}<span><em></em>a usual day</span>{/if}<span class="r">{day ? `at most ${day.toLocaleString("en")} a day${own ? ", its own limit" : ""}` : "no limit"}</span></div>
    </div>
  {/if}

  <h3 class="sh-h">Stop it</h3>
  <div class="pcard x">
    {#if held}
      <p><b>It is stopped.</b> Its mail waits until you let it go. Mail to it still arrives.</p>
      <button type="button" class="b p" disabled={doing.busy === "hold"} onclick={go}>Let it send</button>
    {:else if stopping}
      <p>Its mail waits from now on, and nothing is lost or sent back. You can let it go any time.</p>
      <form class="frm" onsubmit={(e) => (e.preventDefault(), stop())}><label>Why? <input bind:value={why} maxlength="200" placeholder="For example: it sent the wrong offer (optional)" autocomplete="off" /></label><div class="acts"><button class="b p" disabled={!valid || doing.busy === "hold"}>Stop it now</button><button type="button" class="b" onclick={() => (stopping = false)}>Never mind</button></div></form>
    {:else}
      <p>Wrong newsletter, or somebody took the mailbox over? Hold everything it sends until you say so.</p>
      <button type="button" class="b" disabled={!valid} onclick={() => (stopping = true)}>Stop this sender</button>
    {/if}
    {#if doing.tried.hold}<Failure error={doing.tried.hold.error} onretry={doing.tried.hold.again} />{/if}
    {#if doing.said.hold}<p class="did" role="status"><Icon name="check" size={14} /><span>{doing.said.hold}</span></p>{/if}
  </div>

  <h3 class="sh-h">A limit of its own</h3>
  <div class="pcard x">
    <p>{own ? `It may send ${hour ? `${hour.toLocaleString("en")} an hour` : "as fast as it likes"}${day ? `, ${day.toLocaleString("en")} a day` : ""}.` : `Everyone sends at most ${(senders.hour ?? 0).toLocaleString("en")} an hour and ${(senders.day ?? 0).toLocaleString("en")} a day.`} A newsletter needs more. Past the limit, the rest waits and goes out later.</p>
    <form class="frm" onsubmit={(e) => (e.preventDefault(), n && limit(Math.max(100, Math.ceil(n / 4)), n))}>
      <label>How many people get its mail?<input bind:value={count} inputmode="numeric" placeholder="3,000" autocomplete="off" />{#if n}<small>It may then send {n.toLocaleString("en")} a day, spread over about four hours so other mail servers do not take it for spam.</small>{/if}</label>
      <div class="acts"><button class="b p" disabled={!n || !valid || doing.busy === "limit"}>Set its limit</button>{#if own}<button type="button" class="b" disabled={doing.busy === "limit"} onclick={() => limit(0, 0)}>Same as everyone</button>{/if}</div>
    </form>
    {#if doing.tried.limit}<Failure error={doing.tried.limit.error} onretry={doing.tried.limit.again} />{/if}
    {#if doing.said.limit}<p class="did" role="status"><Icon name="check" size={14} /><span>{doing.said.limit}</span></p>{#each advice as a (a)}<p class="tip">{a}</p>{/each}{/if}
  </div>
  {#if address && ask.can}<div class="ap-a"><button type="button" class="b" onclick={() => (onclose(), ask.open(`What did ${address} send today, and is that usual for it?`, "Mail", true))}><Icon name="chat" size={14} />Is this normal?</button></div>{/if}
</Sheet>

<style>
  .g,
  .x {
    padding: 16px;
  }
  .name {
    margin-bottom: var(--s3);
  }
  .big {
    display: flex;
    align-items: baseline;
    gap: 10px;
  }
  .big b {
    font-size: var(--t-num);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1;
  }
  .big span,
  .k {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .bar {
    position: relative;
    height: 12px;
    margin: 14px 0 8px;
    border-radius: 6px;
    background: var(--tint2);
  }
  .bar i {
    display: block;
    height: 100%;
    min-width: 4px;
    border-radius: 6px;
    background: var(--viz);
    transform-origin: left;
    animation: growx 0.7s 0.1s var(--ease) both;
  }
  .bar em {
    position: absolute;
    top: -4px;
    bottom: -4px;
    width: 2px;
    border-radius: 1px;
    background: var(--mute);
  }
  .k {
    display: flex;
    gap: 16px;
  }
  .k span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .k em {
    width: 2px;
    height: 10px;
    background: var(--mute);
  }
  .k .r {
    margin-left: auto;
  }
  .x p {
    margin: 0 0 12px;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
  }
  .x .frm .b:not(.p) {
    background: var(--surface);
  }
  .x .did {
    display: flex;
    gap: 8px;
    margin: 12px 0 0;
  }
  .x .tip {
    margin: 6px 0 0 22px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
