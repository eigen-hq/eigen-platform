<script lang="ts">
  // Where the backups go (E-47): the target in use, its hourly check (E-262)
  // and the last one an admin asked for; and, for admins, the form that
  // sets a new one. The cell checks a new target before it uses it, so a
  // wrong one changes nothing.
  import { tick } from "svelte";
  import { arrived } from "@cell/ui/keyboard";
  import { quoted } from "../../lib/text";
  import { byWhom } from "../../lib/who";
  import { api, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { checking, emptyForm, kindTitle, plainHttp, protocols, requestOf, shown, storageBoxHost } from "../../lib/backup";
  import { STORAGE_PRICE } from "../../lib/keyhelp";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { mark } from "../../lib/logos";
  import CopyTo from "./CopyTo.svelte";
  import Online from "./Online.svelte";
  import Kinds from "../../ds/page/Kinds.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";

  type Target = components["schemas"]["BackupTarget"];
  let { target: given, admin, asks = false, existing = false, onchanged }: { target: Target; admin: boolean; /** The form stands open and nothing else is shown: the first setup asks for a target. */ asks?: boolean; /** The place holds an old cell's copies: it is named as it is. */ existing?: boolean; onchanged: (checking?: boolean) => Promise<void> } = $props();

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

  // svelte-ignore state_referenced_locally
  let editing = $state(asks);
  let form = $state(emptyForm());
  // Who has no place yet gets one recommendation and the way there; every other kind stands one click deeper.
  // svelte-ignore state_referenced_locally
  let recommended = $state(!given.configured && !existing);
  // One button leads: first the way to the keys, then this.
  const ready = $derived(form.protocol !== "s3" || form.provider !== "hetzner" || existing || (!!form.accessKey.trim() && !!form.secretKey.trim()));
  let begun = $state(false);
  let sending = $state(false);
  let formEl = $state<HTMLFormElement>();
  // In the setup nothing is replaced, so both keys are the yes: the cell tries them before it uses the place.
  const onpasted = () => void tick().then(() => formEl?.requestSubmit());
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
      if (asks) await onchanged(true);
    } catch (err) {
      failed = err;
    } finally {
      sending = false;
    }
  }
</script>

{#if !t.configured && !editing && !asks}
  <CopyTo title="No place yet" state="none" note="cloud storage, a server or a share in the office" />
{:else if t.configured}
  <CopyTo title={kindTitle(t)} state={failing ? "failed" : "ok"} note={failing ? `check failed ${recheck ? ago(recheck.at) : ""}` : recheck ? `checked ${ago(recheck.at)}` : "in use"} />
  {#if failing}<p class="lead">New backups wait until this is fixed.</p>{/if}
  {#if failing && recheck?.message}
    <div class="why"><Failure error={quoted("The last check failed.", recheck.message)} doing="checking the backup target" /></div>
  {/if}
{/if}

{#if asked && check?.state === "passed" && check.target === t.where && check.message}<Notice>{check.message}</Notice>{/if}

{#if check && check.target !== t.where && check.state === "failed"}
  <div class="why"><Failure error={quoted(asks ? "That place did not pass." : "The new target did not pass. Nothing changed: backups go where they went before.", check.message)} doing="moving the backups to a new target" /></div>
{:else if check && check.target !== t.where}
  <Row icon="cloud" title={check.state === "checking" ? (asks ? "I am trying that place …" : "Checking the new target …") : "The new target passed"} note={check.state === "checking" ? "a small file, written and deleted again; at most two minutes" : `asked by ${byWhom(check.by)}, ${ago(check.at)}`} />
{/if}

{#if t.configured}
  <Tech
    cells={[
      ["Where", t.where ?? ""],
      ["Folder", t.prefix ?? ""],
      ["Hourly check", recheck ? `${recheck.state}, ${ago(recheck.at)}` : "none yet"],
      ["Last target asked for", check ? `${check.target}: ${check.state}, by ${byWhom(check.by)} ${ago(check.at)}` : "set at the install"],
      ...(t.hostKeys ?? []).map((k): [string, string] => ["Trusted host key", k]),
    ]}
  />
{/if}

{#if admin}
  {#if !editing && busy && asks}
    <!-- The row above says that it is being checked. -->
  {:else if !editing}
    <div class="pact"><button class="b" class:p={!t.configured} disabled={busy} onclick={() => ((editing = true), (failed = null))}>{busy ? "Checking …" : t.configured ? "Move the backups" : asks ? "Try another place" : "Set a target"}</button></div>
  {:else}
    <form bind:this={formEl} class:asks use:arrived onsubmit={submit}>
      {#if recommended}
        <div class="rec">
          <AppIcon title="Hetzner" mark={mark(["hetzner"])} size={40} />
          <p><b>I recommend cloud storage at Hetzner</b><small>A German company, away from this server. You pay {STORAGE_PRICE} a month there, which is enough for most.</small></p>
        </div>
      {:else}
        <span class="cap2">Where do you have room?</span>
        <Kinds bind:value={form.protocol} options={protocols.map((p) => ({ v: p.id, title: p.plain, note: p.hint, ...("logo" in p ? { logos: [p.logo] } : { icon: p.icon }) }))} label="Where do you have room?" />
        {#if form.protocol === "s3"}
          <span class="cap2">Provider</span>
          <Seg bind:value={form.provider} options={[["hetzner", "Hetzner Object Storage", "hetzner"], ["other", "Another service"]]} label="Provider" />
        {/if}
      {/if}
      {#if form.protocol === "s3"}
        <Online bind:form {existing} bind:begun onpasted={asks && recommended ? onpasted : undefined} />
      {:else if form.protocol === "sftp"}
        <span class="cap2">Server</span>
        <Seg bind:value={form.server} options={[["storagebox", "Hetzner Storage Box", "hetzner"], ["other", "Another SFTP server"]]} label="Server" />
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
        <span class="cap2">Server</span>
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
      {#if form.protocol !== "s3" && plainHttp(form)}<label class="pick"><input type="checkbox" bind:checked={form.privateNetwork} />Plain http on our own network, on purpose</label>{/if}
      {#if !asks}<label>{form.protocol === "s3" ? "Folder inside it" : form.protocol === "smb" ? "Folder in the share" : "Folder"}, optional<input bind:value={form.prefix} placeholder={t.prefix} autocomplete="off" spellcheck="false" /></label>{/if}
      {#if t.configured}<p class="hint">The backups so far stay where they are. Once the check passed, the next ones go to the new target.</p>{/if}
      {#if failed}<Failure error={failed} doing="setting the backup target" />{/if}
      <div class="pact">
        {#if !recommended || begun}<button class="b" class:p={ready} disabled={sending || busy}>{sending ? "Asking …" : asks ? "Use this place" : "Check and use"}</button>{/if}
        {#if !asks}<button type="button" class="b" onclick={() => (editing = false)}>Cancel</button>{/if}
        {#if recommended}<button type="button" class="lk other" onclick={() => (recommended = false)}>I have room elsewhere</button>{/if}
      </div>
    </form>
  {/if}
{:else}
  <p class="hint">An admin sets the target. I check a new one before I use it.</p>
{/if}

<style>
  .rec {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .rec p {
    margin: 0;
  }
  .rec b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .rec small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
    text-wrap: pretty;
  }
  .other {
    margin-left: auto;
  }
  .lead,
  .why,
  .hint {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .hint {
    margin: 0;
    color: var(--mute);
  }
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
    margin-top: var(--s4);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
  }
  form.asks {
    margin: 0;
    padding: 0;
    border: 0;
  }
  label {
    display: grid;
    gap: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  label small {
    font-size: var(--t-cap);
  }
  /* What a switch is about stands as close to it as a label to its field. */
  .cap2 {
    margin-bottom: -8px;
    font-size: var(--t-cap);
  }
  input:not([type="checkbox"]),
  textarea {
    width: 100%;
    min-width: 0;
    min-height: 36px;
    padding: 0 12px;
    font-size: var(--t-sm);
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
  }
  textarea {
    padding: 8px 12px;
    font-family: var(--font-mono);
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
  /* A switch is as wide as what it offers; on a phone it takes a second line. */
  form :global(.seg2) {
    flex-wrap: wrap;
    justify-self: start;
    max-width: 100%;
    border-radius: calc(var(--h-m) / 2);
    background: var(--bg-page);
  }
  .mono {
    font-family: var(--font-mono);
    font-size: var(--t-cap);
  }
</style>
