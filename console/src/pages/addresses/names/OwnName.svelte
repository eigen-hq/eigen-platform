<script lang="ts">
  // A name of the company's own for an app (E-577), as a guided path: which
  // app, which name, then what to set at the provider, until it is live.
  import { api, applied, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { addresses } from "../../../lib/addressview";
  import { obj } from "../../../lib/change";
  import { Doing } from "../../../lib/doing.svelte";
  import { logoKeys, mark } from "../../../lib/logos";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { moment } from "../../../shell/moment.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import { decided, waits } from "../../backups/shared";
  import Way from "./Way.svelte";
  import "../../../ds/page/sheet.css";

  type S = components["schemas"];
  let { apps, dns, cell, onchanged, onclose }: { apps: S["App"][]; dns?: S["DNS"]; cell: string; onchanged: () => Promise<unknown>; onclose: () => void } = $props();

  const doing = new Doing(() => onchanged());
  const list = $derived(addresses(apps).filter((a) => a.app));
  let chosen = $state("");
  let text = $state("");
  /** The name asked for, and its change when someone else has to say yes. */
  let asked = $state("");
  let change = $state("");
  const a = $derived(list.find((x) => x.key === chosen));
  // A pasted link gives its name.
  const name = $derived(text.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/[/?#].*$/, "").replace(/\.$/, ""));
  const taken = $derived(list.find((x) => x.own?.name === name || x.aliases.some((d) => d.name === name)));
  const wrong = $derived(
    !name ? "" : !/^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$/.test(name) ? "Type a name such as shop.example.com." : name.endsWith(`.${cell}`) ? "That is a name of the cell's own domain. Take one of yours." : taken ? `${taken.what} has this name already.` : "",
  );
  const st = $derived(a ? [a.own, ...a.aliases].find((d) => d?.name === asked) : undefined);
  const step = $derived(dns?.records.find((r) => r.name === asked && r.state === "add"));
  const zone = $derived(dns?.zones.find((z) => asked === z.zone || asked.endsWith(`.${z.zone}`))?.zone);

  const ask = () =>
    doing.act("name", async () => {
      const app = a!.app!, spec = obj(obj(app.spec).access), had = Array.isArray(spec.aliases) ? spec.aliases : [];
      // The first name an app gets is its address; the next ones forward to it.
      const access = spec.domain || had.length ? { aliases: [...had, name] } : { domain: name };
      const c = await decided(must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: app.name } }, body: { patch: { access }, reason: `lead ${name} to ${a!.what}, from the console` } })));
      change = waits(c) ? c.name : "";
      asked = name;
      return "";
    });
  const setIt = () =>
    doing.act("record", async () => {
      applied(await api.POST("/v0/dns/records", { body: { records: [{ type: step!.type, name: step!.name }] } }));
      return "Set. It takes a few minutes until the internet knows it.";
    });
  let copied = $state("");
  const copy = (v: string) =>
    doing.act("copy", async () => {
      await navigator.clipboard.writeText(v);
      copied = v;
      setTimeout(() => (copied = ""), 1600);
      return "";
    });

  // While a name is on its way, look again often; say it once when it is live.
  let cheered = false;
  $effect(() => {
    if (!asked || st?.state === "Live") return;
    const t = setInterval(() => void onchanged(), 5000);
    return () => clearInterval(t);
  });
  $effect(() => {
    if (st?.state !== "Live" || cheered) return;
    cheered = true;
    moment.show("happy", `${asked} is live.`);
  });
</script>

{#snippet field(k: string, v: string)}<div class="f"><span>{k}</span><code>{v}</code><button type="button" class="lk" onclick={() => copy(v)}>{copied === v ? "Copied" : "Copy"}</button></div>{/snippet}

<Sheet title="A name of your own" icon="globe" mid {onclose}>
  <h3 class="sh-h"><i class="n">1</i>Which app?</h3>
  <div class="apps" role="radiogroup" aria-label="Which app">
    {#each asked ? list.filter((x) => x.key === chosen) : list as x (x.key)}
      <button type="button" role="radio" aria-checked={chosen === x.key} class:on={chosen === x.key} disabled={!!asked} onclick={() => (chosen = x.key)}><AppIcon title={x.what} mark={mark(logoKeys(x.app!))} size={36} /><span>{x.what}</span></button>
    {:else}<p class="sh-p">No app with an address yet. Add one from the catalog first.</p>{/each}
  </div>

  {#if chosen && a}
    <h3 class="sh-h"><i class="n">2</i>Which name?</h3>
    {#if asked}<p class="big">{asked}</p>
    {:else}
      <form class="frm" onsubmit={(e) => (e.preventDefault(), name && !wrong && ask())}>
        <label>People type it into the browser<input bind:value={text} placeholder="{a.key}.example.com" autocomplete="off" spellcheck="false" />{#if wrong}<small class="bad" role="alert">{wrong}</small>{:else}<small>A part of a domain that belongs to you. {a.own || a.aliases.length ? `It forwards to ${a.host}.` : `It becomes the address of ${a.what}, which restarts once for it; ${a.host} keeps working.`}</small>{/if}</label>
        <div class="acts"><button class="b p" disabled={!name || !!wrong || doing.busy === "name"}>Lead it to {a.what}</button></div>
      </form>
    {/if}
    {#if doing.tried.name}<Failure error={doing.tried.name.error} onretry={ask} />{/if}
  {/if}

  {#if asked && a}
    <h3 class="sh-h"><i class="n">3</i>{st?.state === "Live" ? "It is live" : st?.state === "Issuing" ? "Nearly there" : "Its record"}</h3>
    {#if change}
      <p class="sh-p">Asked for. It goes on once someone says yes. <a class="lk" href="/changes/{encodeURIComponent(change)}">See the change ›</a></p>
    {:else if !st}
      <p class="sh-p">I am setting it up. This takes a moment.</p>
    {:else}
      {#if st.state === "Waiting" && step}
        <div class="pcard x"><p>I have the key for {zone}, so you need not go to your provider.</p><button type="button" class="b p" disabled={doing.busy === "record"} onclick={setIt}>Set the record</button></div>
      {:else if st.state === "Waiting" && zone && !doing.said.record}
        <p class="sh-p">I have the key for {zone}. In a moment I show you the record here, and you say yes once.</p>
      {:else if st.state === "Waiting" && st.record}
        <div class="pcard x">
          <p>Sign in where you bought the domain, open its DNS settings and add this. Leave it there for good.</p>
          {#each [st.record, ...(st.record6 ? [st.record6] : [])] as r (r.type)}<div class="rec">{@render field("Type", r.type)}{@render field("Name", r.name)}{@render field("Value", r.value)}</div>{/each}
          <p class="q">Not your thing? Copy it and send it to whoever looks after your domain. I keep looking, and go on by myself once it is there.</p>
        </div>
      {:else if st.state === "Issuing"}
        <p class="sh-p">The record is there. I am getting the certificate, so the way is encrypted.</p>
      {:else if st.state === "Live"}
        <p class="sh-p">People reach {a.what} at <b>{asked}</b> now. <a class="lk" href="https://{asked}" target="_blank" rel="noreferrer">Open it ›</a></p>
      {/if}
      {#if doing.said.record}<p class="did" role="status"><Icon name="check" size={14} /><span>{doing.said.record}</span></p>{/if}
      {#if st.message && st.state !== "Live"}<p class="q">{st.message}</p>{/if}
      <div class="dsec in"><Way a={{ ...a, host: asked, own: st, aliases: [] }} small /></div>
    {/if}
    {#if doing.tried.record}<Failure error={doing.tried.record.error} onretry={setIt} />{/if}
    {#if doing.tried.copy}<Failure error={doing.tried.copy.error} />{/if}
  {/if}
</Sheet>

<style>
  .n {
    display: inline-grid;
    place-items: center;
    width: 20px;
    height: 20px;
    margin-right: 8px;
    border-radius: 50%;
    background: var(--viz);
    color: var(--surface);
    font-style: normal;
    font-size: var(--t-cap);
    letter-spacing: 0;
  }
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(92px, 1fr));
    gap: 6px;
  }
  .apps button {
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: 12px 6px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    font-size: var(--t-cap);
    min-width: 0;
  }
  .apps span {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .apps button:hover,
  .apps .on {
    background: var(--bg-page);
  }
  .apps .on {
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .big {
    margin: 0;
    font-size: var(--t-title);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .bad {
    color: var(--bad);
  }
  .x {
    padding: var(--s4);
  }
  .x p {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .rec {
    display: grid;
    gap: 6px;
    margin-bottom: var(--s3);
  }
  .f {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: center;
    padding: 8px 12px;
    border-radius: var(--r-sm);
    background: var(--surface);
    font-size: var(--t-sm);
  }
  .f > span {
    color: var(--mute);
  }
  .f code {
    overflow-wrap: anywhere;
  }
  .q,
  .x .q {
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .did {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: 8px 0 0;
    font-size: var(--t-sm);
  }
  .in {
    margin-top: var(--s4);
    padding: var(--s4) 0 0;
    background: none;
  }
</style>
