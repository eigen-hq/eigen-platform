<script lang="ts">
  // The mail domain (E-340): check a domain first, switch once it is proven.
  import { api, applied, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { Doing } from "../../../lib/doing.svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Records from "./Records.svelte";
  import "../../../ds/page/sheet.css";

  type Server = NonNullable<components["schemas"]["Mail"]["ownServer"]>;
  let { server, onchanged, ondone, onclose }: { server: Server; onchanged: () => unknown; ondone: (said: string) => void; onclose: () => void } = $props();
  const doing = new Doing();
  // svelte-ignore state_referenced_locally
  let name = $state(server.domain === server.cellDomain ? "" : server.domain);
  let preview = $state<Server>();
  const missing = $derived(preview ? preview.records.filter((r) => !r.set && !r.unknown).length : 0);
  const check = () =>
    doing.act("domain", async () => {
      preview = must(await api.GET("/v0/mail/domain", { params: { query: { name: name.trim() } } }));
      return "";
    });
  async function switchTo(domain: string) {
    let now = "";
    const ok = await doing.act("domain", async () => {
      now = applied(await api.PUT("/v0/mail/domain", { body: { domain } })).ownServer?.domain ?? domain;
      return "";
    });
    if (!ok) return;
    onchanged();
    ondone(`Mail is on @${now} now. Mail apps sign in with the new addresses.`);
  }
</script>

<Sheet title="Mail domain" icon="globe" {onclose} wide>
  <p class="sh-p">Now @{server.domain}</p>
  <form class="frm line" onsubmit={(e) => (e.preventDefault(), name.trim() && check())}>
    <input bind:value={name} placeholder="Your domain, such as example.com" aria-label="Domain" autocomplete="off" />
    <button class="b p" disabled={!name.trim() || doing.busy === "domain"}>Check</button>
    {#if server.domain !== server.cellDomain}<button type="button" class="b" disabled={doing.busy === "domain"} onclick={() => switchTo("")}>Back to {server.cellDomain}</button>{/if}
  </form>
  {#if doing.tried.domain}<Failure error={doing.tried.domain.error} onretry={doing.tried.domain.again} />{/if}
  {#if preview}
    {@const p = preview}
    <h3 class="sh-h">{p.domain}</h3>
    <div class="pcard">
      <Row icon={p.proven ? "check" : "key"} title={p.proven ? "Proven yours" : "Not proven yet"} note={p.proven ? "" : "add its DKIM record first"} />
      <Row icon={missing ? "warn" : "check"} title={missing ? `${missing} of ${p.records.length} records missing` : "Every record answers"} note={missing ? "Add to an SPF record that exists. Set MX last." : ""} />
      {#if p.taken?.length}<Row icon="warn" title="Mail would land in the wrong mailbox" note="{p.taken.join(', ')}: give them another address first" />{/if}
      {#if p.missing?.length}<Row icon="team" title="No mailbox here yet" note="{p.missing.join(', ')}: mail to them would bounce" />{/if}
    </div>
    <h3 class="sh-h">Its records</h3>
    <Records records={p.records} />
    {#if p.domain !== server.domain}
      <p class="sh-p">Every mailbox moves to @{p.domain}. Mail to @{server.domain} is no longer taken.</p>
      <div class="ap-a"><button class="b p" disabled={doing.busy === "domain" || !p.proven || !!p.taken?.length} onclick={() => switchTo(p.domain)}>Switch to {p.domain}</button></div>
    {/if}
  {/if}
</Sheet>

<style>
  .line {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-bottom: var(--s3);
  }
  .line input {
    flex: 1 1 200px;
    width: auto;
  }
</style>
