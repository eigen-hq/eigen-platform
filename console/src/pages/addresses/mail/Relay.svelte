<script lang="ts">
  // Sending through another server: its login, checked before anything changes.
  import { api, applied } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { Doing } from "../../../lib/doing.svelte";
  import { hostLogo } from "../../../lib/boundary";
  import { mark } from "../../../lib/logos";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import "../../../ds/page/sheet.css";

  let { mail, onchanged, ondone, onclose }: { mail: components["schemas"]["Mail"]; onchanged: () => unknown; ondone: (said: string) => void; onclose: () => void } = $props();
  const doing = new Doing();
  // svelte-ignore state_referenced_locally
  const m = mail.own ? null : mail;
  let f = $state({ host: m?.host ?? "", port: m?.port ? String(m.port) : "", username: m?.username ?? "", password: "", from: m?.from ?? "", tls: m?.tls ?? false });
  // A provider it knows shows its logo in the field as soon as the name is complete.
  const known = $derived(mark(hostLogo(f.host.trim())));
  async function save() {
    const ok = await doing.act("relay", async () => {
      applied(await api.PUT("/v0/mail", { body: { host: f.host.trim(), port: f.port ? Number(f.port) : undefined, username: f.username.trim() || undefined, password: f.password || undefined, from: f.from.trim(), tls: f.tls } }));
      return "";
    });
    if (!ok) return;
    onchanged();
    ondone("Mail goes out through it now.");
  }
</script>

<Sheet title="Send through another server" icon="out" {onclose}>
  <p class="sh-p">I try the login first. Only then does anything change.</p>
  <form class="frm" onsubmit={(e) => (e.preventDefault(), save())}>
    <div class="two">
      <label>Server<span class="host"><input bind:value={f.host} required placeholder="smtp.example.com" autocomplete="off" />{#if known}<AppIcon title={f.host} mark={known} size={24} />{/if}</span></label>
      <label>Port<input bind:value={f.port} inputmode="numeric" placeholder={f.tls ? "465" : "587"} autocomplete="off" /></label>
    </div>
    <div class="two">
      <label>Login<input bind:value={f.username} autocomplete="off" /></label>
      <label>Password<input type="password" bind:value={f.password} autocomplete="new-password" placeholder={f.username ? "empty: keep the one set before" : ""} /></label>
    </div>
    <label>Sender<input type="email" bind:value={f.from} required placeholder="it@example.com" autocomplete="off" /></label>
    <label class="tick"><input type="checkbox" bind:checked={f.tls} />TLS from the start (port 465)</label>
    <div class="acts"><button class="b p" disabled={doing.busy === "relay" || !f.host.trim() || !f.from.trim()}>{doing.busy === "relay" ? "Checking …" : "Check and save"}</button></div>
  </form>
  {#if doing.tried.relay}<Failure error={doing.tried.relay.error} onretry={save} />{/if}
  {#if mail.ownServer}<p class="sh-p">The mailboxes stay as they are.</p>{/if}
</Sheet>

<style>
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
