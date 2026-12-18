<script lang="ts">
  // Letting the cell set its records in a zone of the company's DNS (E-538).
  import { api, applied } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { Doing } from "../../../lib/doing.svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Sheet from "../../../ds/Sheet.svelte";
  import "../../../ds/page/sheet.css";

  type S = components["schemas"];
  let { cell, ondone, onclose }: { cell: string; ondone: (dns: S["DNS"], said: string) => void; onclose: () => void } = $props();
  const doing = new Doing();
  let f = $state({ zone: "", server: "", keyName: "", algorithm: "hmac-sha256" as NonNullable<S["DNSZoneRequest"]["algorithm"]>, secret: "" });
  const connect = () =>
    doing.act("zone", async () => {
      const zone = f.zone.trim();
      const dns = applied(await api.PUT("/v0/dns/zones/{zone}", { params: { path: { zone } }, body: { server: f.server.trim(), keyName: f.keyName.trim(), algorithm: f.algorithm, secret: f.secret } }));
      f.secret = "";
      ondone(dns, `Connected. I set the records of ${zone} myself from now on.`);
      return "";
    });
</script>

<Sheet title="Let me set the records" icon="key" {onclose}>
  <p class="sh-p">Your DNS provider gives a key for updates. I first add a record of my own and remove it again; only if both work do I keep the key. It stays in the cell.</p>
  <form class="frm" onsubmit={(e) => (e.preventDefault(), connect())}>
    <label>Domain<input bind:value={f.zone} required placeholder={cell} autocomplete="off" /></label>
    <label>Its DNS server<input bind:value={f.server} required placeholder="ns1.example.net" autocomplete="off" /></label>
    <div class="two">
      <label>Key name<input bind:value={f.keyName} required autocomplete="off" /></label>
      <label>Algorithm<select bind:value={f.algorithm}>{#each ["hmac-sha256", "hmac-sha512", "hmac-sha384", "hmac-sha224", "hmac-sha1"] as const as o (o)}<option value={o}>{o}</option>{/each}</select></label>
    </div>
    <label>Secret<input type="password" bind:value={f.secret} required autocomplete="off" /><small>RFC 2136 with TSIG, which most providers offer.</small></label>
    <div class="acts"><button class="b p" disabled={doing.busy === "zone"}>{doing.busy === "zone" ? "Trying it …" : "Connect"}</button></div>
  </form>
  {#if doing.tried.zone}<Failure error={doing.tried.zone.error} onretry={connect} />{/if}
</Sheet>
