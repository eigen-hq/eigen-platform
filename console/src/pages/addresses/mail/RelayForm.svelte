<script lang="ts">
  // The login of another mail server, tried before anything changes: in
  // Mail's sheet and in the first setup (E-652).
  import { api, applied } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { Doing } from "../../../lib/doing.svelte";
  import { hostLogo } from "../../../lib/boundary";
  import { mark } from "../../../lib/logos";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { provider } from "../../../shell/provider.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";

  let { mail, address = "", found, ondone }: { mail: components["schemas"]["Mail"]; /** The mail address a first login most likely has. */ address?: string; /** Where that address has its mail, as its domain says (E-680): the server is filled in then. */ found?: components["schemas"]["Setup"]["steps"][number]["found"]; ondone: () => unknown } = $props();
  const doing = new Doing();
  // svelte-ignore state_referenced_locally
  const m = mail.own || !mail.configured ? null : mail; // without a login yet, the API's tls: false is no choice
  // svelte-ignore state_referenced_locally
  let f = $state({ host: m?.host ?? found?.server ?? "", port: m?.port ? String(m.port) : found?.port ? String(found.port) : "", username: m?.username ?? address, password: "", from: m?.from ?? address, tls: m?.tls ?? found?.port === 465 });
  // Where the server is known, an address and its password are all there is to ask.
  let all = $state(false);
  const short = $derived(!!found?.server && !all);
  // A provider it knows shows its logo in the field as soon as the name is complete.
  const known = $derived(mark(hostLogo(f.host.trim())));
  async function save() {
    const ok = await doing.act("relay", async () => {
      applied(await api.PUT("/v0/mail", { body: { host: f.host.trim(), port: f.port ? Number(f.port) : undefined, username: f.username.trim() || undefined, password: f.password || undefined, from: f.from.trim(), tls: f.tls } }));
      return "";
    });
    if (ok) ondone();
  }
</script>

{#if found?.note}<p class="found">{found.note}</p>{/if}
<form class="frm" onsubmit={(e) => (e.preventDefault(), save())}>
  {#if short}
    <div class="two">
      <label>Your mail address<input type="email" spellcheck="false" bind:value={f.from} oninput={() => (f.username = f.from)} required placeholder="it@example.com" autocomplete="email" /></label>
      <label>Your mail password<input type="password" bind:value={f.password} required autocomplete="current-password" /></label>
    </div>
    <p class="srv">{#if known}<AppIcon title={f.host} mark={known} size={20} />{/if}<span>Your mail is at {found!.at}, so I send through {f.host}. <button type="button" class="lk" onclick={() => (all = true)}>Another server</button></span></p>
  {:else}
  <button type="button" class="b how" onclick={() => provider.open("mailbox")}>Show me where these are</button>
  <div class="two">
    <label>Server<span class="host"><input bind:value={f.host} required placeholder="smtp.example.com" autocomplete="off" />{#if known}<AppIcon title={f.host} mark={known} size={24} />{/if}</span></label>
    <label>Port<input bind:value={f.port} oninput={() => (f.tls = f.port.trim() === "465")} inputmode="numeric" placeholder={f.tls ? "465" : "587"} autocomplete="off" /></label>
  </div>
  <div class="two">
    <label>Login<input bind:value={f.username} autocomplete="off" /></label>
    <label>Password<input type="password" bind:value={f.password} autocomplete="new-password" placeholder={m?.username ? "empty: keep the one set before" : ""} /></label>
  </div>
  <label>Sender<input type="email" spellcheck="false" bind:value={f.from} required placeholder="it@example.com" autocomplete="off" /></label>
  <label class="tick"><input type="checkbox" bind:checked={f.tls} />TLS from the start (port 465)</label>
  {/if}
  <div class="acts"><button class="b p" disabled={doing.busy === "relay" || !f.host.trim() || !f.from.trim()}>{doing.busy === "relay" ? "Checking …" : "Check and save"}</button></div>
</form>
{#if doing.tried.relay}<Failure error={doing.tried.relay.error} onretry={save} />{/if}

<style>
  .found {
    margin: 0 0 12px;
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-wrap: pretty;
  }
  .srv {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 0;
    font-size: var(--t-sm);
    line-height: 20px;
    color: var(--mute);
  }
  .how {
    justify-self: start;
  }
  .host {
    position: relative;
    display: block;
  }
  .host input {
    width: 100%;
  }
  .host :global(> :not(input)) {
    position: absolute;
    right: 10px;
    top: 50%;
    translate: 0 -50%;
  }
</style>
