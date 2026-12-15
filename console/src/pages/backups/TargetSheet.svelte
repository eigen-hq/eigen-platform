<script lang="ts">
  // Where the backups go (E-47): the target in use, its hourly check (E-262)
  // and the last one an admin asked for; and, for admins, the form that
  // sets a new one. The cell checks a new target before it uses it, so a
  // wrong one changes nothing.
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { checking, emptyForm, hetznerEndpoint, hetznerRegions, kindTitle, plainHttp, protocols, requestOf, shown, storageBoxHost } from "../../lib/backup";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { plainOf } from "./backups";

  type Target = components["schemas"]["BackupTarget"];
  let { target: given, admin, onchanged }: { target: Target; admin: boolean; onchanged: () => Promise<void> } = $props();

  // The polled target, and the answer to the admin's request until a poll shows that check or a later one.
  let polled = $state<Target | null>(null);
  let asked = $state<Target | null>(null);
  const t = $derived(shown(polled ?? given, asked) ?? given);
  const busy = $derived(checking(t));
  async function poll() {
    try {
      polled = must(await api.GET("/v0/backup-target"));
    } catch {
      // the next poll tries again; the page shows its own failure
    }
  }
  $effect(() => {
    if (!busy) return;
    const i = setInterval(poll, 2500);
    return () => clearInterval(i);
  });
  // A check that ended: the page reads the new target.
  let was = false;
  $effect(() => {
    if (was && !busy) void onchanged();
    was = busy;
  });

  const recheck = $derived(t.configured && t.recheck?.target === t.where ? t.recheck : undefined);
  const failing = $derived(recheck?.state === "failed");
  const check = $derived(t.check);

  let editing = $state(false);
  let form = $state(emptyForm());
  let sending = $state(false);
  let failed = $state<unknown>(null);
  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (sending) return;
    sending = true;
    failed = null;
    try {
      asked = applied(await api.PUT("/v0/backup-target", { body: requestOf(form) }));
      form.secretKey = form.password = form.privateKey = "";
      editing = false;
    } catch (err) {
      failed = err;
    } finally {
      sending = false;
    }
  }
</script>

{#if !t.configured && !editing}
  <p class="lead">Backups have nowhere to go yet, so no app is copied out of the cell. A bucket, a Storage Box, a WebDAV folder or a share in your office will do.</p>
{:else if t.configured}
  <p class="lead">Every backup goes here first, encrypted with your key. {failing ? "The last check failed: new backups wait until it answers again." : "Every hour I write a small file there, read it back and delete it."}</p>
  <Row icon="cloud" title={kindTitle(t)} note={failing ? `check failed ${recheck ? ago(recheck.at) : ""}` : recheck ? `checked ${ago(recheck.at)}` : "in use"}>
    {#snippet trail()}{#if failing}<span class="bad"><Icon name="warn" size={14} />check failed</span>{:else}<Ok text="in use" />{/if}{/snippet}
  </Row>
  {#if failing && recheck?.message}
    <p class="why"><Icon name="warn" size={14} /><span>{plainOf(recheck.message)}</span></p>
    {#if ask.can}<p class="more"><button class="b" onclick={() => ask.open(`The backup target does not answer: ${recheck.message}. Why, and what do we do?`, "Backups")}>Ask the agent</button></p>{/if}
  {/if}
{/if}

{#if check && check.target !== t.where}
  <Row icon={check.state === "failed" ? "warn" : "cloud"} title={check.state === "checking" ? "Checking the new target …" : check.state === "failed" ? "The new target did not pass" : "The new target passed"} note={check.state === "checking" ? "a small file, written and deleted again; at most two minutes" : check.state === "failed" ? plainOf(check.message) || "Nothing changed." : `asked by ${check.by}, ${ago(check.at)}`} />
{/if}

{#if t.configured}
  <Tech
    cells={[
      ["Where", t.where ?? ""],
      ["Folder", t.prefix || "the cell's domain"],
      ["Hourly check", recheck ? `${recheck.state}, ${ago(recheck.at)}` : "none yet"],
      ["Last target asked for", check ? `${check.target}: ${check.state}, by ${check.by} ${ago(check.at)}` : "set at the install"],
      ...(t.hostKeys ?? []).map((k): [string, string] => ["Trusted host key", k]),
    ]}
  />
{/if}

{#if admin}
  {#if !editing}
    <div class="pact"><button class="b" class:p={!t.configured} disabled={busy} onclick={() => ((editing = true), (failed = null))}>{busy ? "Checking …" : t.configured ? "Move the backups" : "Set a target"}</button></div>
  {:else}
    <form onsubmit={submit}>
      <span class="cap2">Kind</span>
      <Seg bind:value={form.protocol} options={protocols.map((p) => [p.id, p.title] as [typeof p.id, string])} label="Kind" />
      <p class="hint">{protocols.find((p) => p.id === form.protocol)?.hint}</p>
      {#if form.protocol === "s3"}
        <Seg bind:value={form.provider} options={[["hetzner", "Hetzner Object Storage"], ["other", "Another S3 service"]]} label="Provider" />
        {#if form.provider === "hetzner"}
          <span class="cap2">Location</span>
          <Seg bind:value={form.region} options={hetznerRegions.map((r) => [r.id, r.city] as [string, string])} label="Location" />
          <p class="hint mono">{hetznerEndpoint(form.region)}</p>
        {:else}
          <label>Endpoint<input type="url" bind:value={form.endpoint} required placeholder="https://s3.example.com" autocomplete="off" spellcheck="false" /></label>
          <label>Region, optional<input bind:value={form.otherRegion} placeholder="us-east-1" autocomplete="off" spellcheck="false" /></label>
        {/if}
        <label>Bucket<input bind:value={form.bucket} required placeholder="cell-backups" autocomplete="off" spellcheck="false" /></label>
        <label>Access key<input bind:value={form.accessKey} required autocomplete="off" spellcheck="false" /></label>
        <label>Secret key<input type="password" bind:value={form.secretKey} required autocomplete="new-password" /></label>
      {:else if form.protocol === "sftp"}
        <Seg bind:value={form.server} options={[["storagebox", "Hetzner Storage Box"], ["other", "Another SFTP server"]]} label="Server" />
        {#if form.server === "storagebox"}
          <label>Storage Box user<input bind:value={form.user} required pattern={"u[0-9]+(-sub[0-9]+)?"} placeholder="u123456" autocomplete="off" spellcheck="false" /></label>
          <span class="cap2">Port</span>
          <Seg bind:value={form.boxPort} options={[["22", "22, as delivered"], ["23", "23, with SSH support on"]]} label="Port" />
          <p class="hint mono">sftp://{storageBoxHost(form.user.trim() || "u123456")}:{form.boxPort}</p>
        {:else}
          <div class="two">
            <label>Host<input bind:value={form.host} required placeholder="backup.example.com" autocomplete="off" spellcheck="false" /></label>
            <label>Port<input bind:value={form.port} placeholder="22" inputmode="numeric" pattern={"[0-9]{1,5}"} autocomplete="off" /></label>
          </div>
          <label>User<input bind:value={form.user} required autocomplete="off" spellcheck="false" /></label>
        {/if}
        <span class="cap2">Sign in with</span>
        <Seg bind:value={form.auth} options={[["password", "Password"], ["key", "SSH key"]]} label="Sign in with" />
        {#if form.auth === "password"}
          <label>Password<input type="password" bind:value={form.password} required autocomplete="new-password" /></label>
        {:else}
          <label
            >Private key, without a passphrase<textarea bind:value={form.privateKey} required rows="5" placeholder="-----BEGIN OPENSSH PRIVATE KEY-----" autocomplete="off" spellcheck="false"></textarea>
            <small>Its public key must be on the server first{form.server === "storagebox" ? `, in the Storage Box's authorized keys in ${form.boxPort === "22" ? "RFC4716" : "OpenSSH"} format; install-ssh-key writes both` : ""}.</small>
          </label>
        {/if}
        <p class="hint">At the check I read the server's host key and from then on trust only that one. Compare its fingerprint with the one your provider shows.</p>
      {:else if form.protocol === "webdav"}
        <label>URL<input type="url" bind:value={form.url} required placeholder="https://cloud.example.com/remote.php/dav/files/backup/" autocomplete="off" spellcheck="false" /></label>
        <Seg bind:value={form.vendor} options={[["nextcloud", "Nextcloud"], ["owncloud", "ownCloud"], ["other", "Another"]]} label="Server" />
        <label>User<input bind:value={form.user} required autocomplete="off" spellcheck="false" /></label>
        <label>Password<input type="password" bind:value={form.password} required autocomplete="new-password" /></label>
      {:else}
        <div class="two">
          <label>Address<input bind:value={form.host} required placeholder="192.168.1.20" autocomplete="off" spellcheck="false" /></label>
          <label>Port<input bind:value={form.port} placeholder="445" inputmode="numeric" pattern={"[0-9]{1,5}"} autocomplete="off" /></label>
        </div>
        <label>Share<input bind:value={form.share} required placeholder="backups" autocomplete="off" spellcheck="false" /></label>
        <label>User<input bind:value={form.user} required autocomplete="off" spellcheck="false" /></label>
        <label>Password<input type="password" bind:value={form.password} required autocomplete="new-password" /></label>
        <label>Domain, optional<input bind:value={form.domain} placeholder="WORKGROUP" autocomplete="off" spellcheck="false" /></label>
        <p class="hint">SMB is not safe over the internet, so I reach a share only at an address of your own network.</p>
      {/if}
      {#if plainHttp(form)}<label class="pick"><input type="checkbox" bind:checked={form.privateNetwork} />Plain http on our own network, on purpose</label>{/if}
      <label>{form.protocol === "s3" ? "Folder in the bucket" : form.protocol === "smb" ? "Folder in the share" : "Folder"}, optional<input bind:value={form.prefix} placeholder={t.prefix || "the cell's domain"} autocomplete="off" spellcheck="false" /></label>
      {#if t.configured}<p class="hint">The backups so far stay where they are. Once the check passed, the next ones go to the new target.</p>{/if}
      {#if failed}<Failure error={failed} doing="setting the backup target" />{/if}
      <div class="pact">
        <button class="b p" disabled={sending || busy}>{sending ? "Asking …" : "Check and use"}</button>
        <button type="button" class="b" onclick={() => (editing = false)}>Cancel</button>
      </div>
    </form>
  {/if}
{:else}
  <p class="hint">An admin sets the target. I check a new one before I use it.</p>
{/if}

<style>
  .lead,
  .why,
  .hint,
  .more {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .hint {
    margin: 0;
    color: var(--mute);
  }
  .why {
    display: flex;
    gap: 8px;
    align-items: baseline;
    color: var(--bad);
  }
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
    color: var(--bad);
  }
  form {
    display: grid;
    gap: 12px;
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  label {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  label small {
    font-size: var(--t-cap);
  }
  input:not([type="checkbox"]),
  textarea {
    min-height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
  textarea {
    padding: 8px 12px;
    font-family: var(--mono);
    font-size: var(--t-cap);
  }
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 96px;
    gap: 8px;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--ink);
  }
  .mono {
    font-family: var(--mono);
    font-size: var(--t-cap);
  }
</style>
