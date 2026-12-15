<script lang="ts">
  // Addresses and mail one click deeper (E-552): every address, who reaches
  // it and its certificate, then today's mail in four numbers.
  import { api, ApiError, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import type { Mark } from "../../../lib/logos";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import type { Data } from "../../start";

  type App = components["schemas"]["App"];
  let { d, markOf }: { d: Data; markOf: (a: App) => Mark | undefined } = $props();

  let certs = $state<components["schemas"]["Certificates"]["certificates"] | null>(null);
  let mail = $state<components["schemas"]["MailSenders"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    failed = null;
    // Both are for admins and auditors; who may not read them sees the rest.
    const soft = (e: unknown) => {
      if (!(e instanceof ApiError && e.problem.code === "forbidden")) failed = e;
    };
    await Promise.all([
      api.GET("/v0/certificates").then((r) => (certs = must(r).certificates), soft),
      api.GET("/v0/mail/senders").then((r) => (mail = must(r)), soft),
    ]);
  }
  $effect(() => void load());

  const host = (url: string) => url.replace(/^https?:\/\//, "").replace(/\/.*$/, "");
  const rows = $derived(d.apps.filter((a) => a.url).map((a) => ({ a, host: host(a.url!) })));
  const REACH: Record<App["reach"], [IconName, string]> = { "": ["net", "public"], anyone: ["net", "public"], signedIn: ["lock", "with sign-in"], network: ["lan", "office only"] };
  const until = (h: string) => {
    const c = certs?.find((x) => x.names.includes(h));
    return c?.notAfter ? new Date(c.notAfter).toLocaleDateString("en", { day: "numeric", month: "short" }) : "";
  };
  // The first few; the page lists them all.
  const SHOWN = 5;
  const today = $derived(mail?.days?.at(-1));
  const delivered = $derived(today && today.sent ? 1 - today.bounced / today.sent : null);
</script>

<div class="adw">
  {#if rows.length}
    <div class="atab">
      <div class="th"><span></span><span>Address</span><span>Reached</span><span>Certificate</span></div>
      {#each rows.slice(0, SHOWN) as r (r.a.name)}
        {@const [ic, word] = REACH[r.a.reach]}
        {@const ok = r.a.certificate?.ready !== false}
        <a class="tr" href="/apps/{encodeURIComponent(r.a.name)}">
          <AppIcon title={r.a.title || r.a.name} mark={markOf(r.a)} size={24} />
          <span class="dn">{r.host}<small>{r.a.title || r.a.name}</small></span>
          <span class="tg" class:in={r.a.reach === "network"}><Icon name={ic} size={11} />{word}</span>
          <span class="ce" class:wait={!ok}>{#if ok}<Icon name="check" size={12} />{until(r.host) || "valid"}{:else}on its way{/if}</span>
        </a>
      {/each}
      {#if rows.length > SHOWN}<a class="lk more" href="/addresses">{rows.length - SHOWN} more {rows.length - SHOWN === 1 ? "address" : "addresses"} ›</a>{/if}
    </div>
  {:else}
    <p class="small">No app has an address of its own yet.</p>
  {/if}
  {#if failed}<Failure error={failed} doing="reading the certificates and mail" onretry={load} />{/if}
  {#if today}
    <div class="mbox">
      <div class="mhead">
        <span class="cap2">Mail today</span>
        {#if delivered !== null}<span class="deliv"><span>Delivered</span><span class="mtr"><i style:width="{Math.round(delivered * 100)}%"></i></span><b class:bad={delivered < 0.95}>{delivered >= 0.98 ? "very well" : delivered >= 0.95 ? "well" : "poorly"}</b></span>{/if}
      </div>
      <div class="mgrid">
        <div><span class="mi"><Icon name="mail" size={13} /></span><b>{today.received ?? "–"}</b><span>in</span></div>
        <div><span class="mi"><Icon name="out" size={13} /></span><b>{today.sent}</b><span>out</span></div>
        <div><span class="mi"><Icon name="undo" size={13} /></span><b>{today.bounced}</b><span>bounced</span></div>
        <div><span class="mi"><Icon name="sec" size={13} /></span><b>{today.spam ?? "–"}</b><span>spam held</span></div>
      </div>
    </div>
  {:else if d.mail}
    <div class="mbox"><span class="cap2">Mail</span><b class="ml">{d.mail.configured ? (d.mail.from ? `Goes out as ${d.mail.from}` : "Goes out") : "Not set up yet"}</b></div>
  {/if}
</div>

<style>
  .adw {
    display: grid;
    gap: var(--s4);
  }
  .atab {
    display: grid;
  }
  .th,
  .tr {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr) auto 84px;
    gap: 12px;
    align-items: center;
  }
  .th {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    padding: 0 0 4px;
  }
  .th span:nth-child(3),
  .th span:nth-child(4) {
    text-align: right;
  }
  .tr {
    padding: 8px 0;
    border-top: 1px solid var(--hl);
    color: inherit;
    text-decoration: none;
  }
  .more {
    padding-top: 8px;
    border-top: 1px solid var(--hl);
    font-size: var(--t-cap);
  }
  .tr:hover .dn {
    color: var(--link);
  }
  .dn {
    font-size: var(--t-cap);
    font-weight: 600;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .dn small {
    display: block;
    font-size: var(--t-micro);
    font-weight: 400;
    color: var(--mute);
  }
  .tg {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    justify-self: end;
    padding: 1px 8px;
    border-radius: var(--r-pill);
    font-size: var(--t-micro);
    background: color-mix(in oklch, var(--ok) 12%, var(--bg-page));
    white-space: nowrap;
  }
  .tg.in {
    background: var(--bg-page);
  }
  .ce {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    justify-self: end;
    font-size: var(--t-micro);
    color: var(--mute);
    white-space: nowrap;
  }
  .ce :global(svg) {
    color: var(--ok);
  }
  .ce.wait {
    color: var(--warn);
  }
  .mbox {
    background: var(--bg-page);
    border-radius: var(--r-md);
    padding: 12px;
    display: grid;
    gap: 12px;
  }
  .mhead {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .deliv {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .mtr {
    width: 70px;
    height: 5px;
    border-radius: var(--r-xs);
    background: var(--surface);
    overflow: hidden;
  }
  .mtr i {
    display: block;
    height: 100%;
    background: var(--ok);
  }
  .deliv b {
    color: var(--ok);
    font-weight: 600;
  }
  .deliv b.bad {
    color: var(--bad);
  }
  .mgrid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 8px;
  }
  .mgrid > div {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    gap: 1px 8px;
    align-items: center;
  }
  .mgrid b {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .mgrid span:last-child {
    grid-column: 2;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .mi {
    grid-row: span 2;
    width: 24px;
    height: 24px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  .ml {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .small {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @media (max-width: 720px) {
    .mgrid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
      row-gap: 12px;
    }
    .th,
    .tr {
      grid-template-columns: 24px minmax(0, 1fr) auto;
    }
    .th span:nth-child(4),
    .ce {
      display: none;
    }
  }
</style>
