<script lang="ts">
  // Read access to one private Git repository (E-499), inside the sheet that
  // asks for it: a token over https, or a key the cell makes over ssh. It
  // goes into the cell and nobody reads it back; onread hears once the cell
  // can read the repository.
  import { api, must } from "../../../lib/api/client";
  import { hostName, repo, tokenWay, type GitAccess } from "../../../lib/adapted";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Copy from "./Copy.svelte";

  let { url, why, onread }: { url: string; why?: string; onread: (a: GitAccess) => void } = $props();

  const at = $derived(repo(url));
  const ssh = $derived(!/^https?:/i.test(url.trim()));
  let picked = $state<"token" | "key" | null>(null);
  const way = $derived(picked ?? (ssh ? "key" : "token"));
  // The same repository's link for each way.
  const link = $derived(way === "key" ? (ssh ? url.trim() : `ssh://git@${at.host}/${at.path}.git`) : ssh ? `https://${at.host}/${at.path}` : url.trim());
  let token = $state("");
  let user = $state("");
  let named = $state(false);
  let key = $state<GitAccess | null>(null);
  let busy = $state(false);
  let failed = $state<unknown>(null);
  let refused = $state("");

  async function ask(what: () => Promise<GitAccess>) {
    if (busy) return;
    busy = true;
    failed = null;
    refused = "";
    try {
      const a = await what();
      if (a.read === "yes") {
        token = "";
        onread(a);
      } else if (a.way === "key") {
        if (key?.url === a.url) refused = a.read === "away" ? `${at.host} does not answer: ${a.why}` : "Not yet: the host does not let this key in. Add it to the repository, then check again.";
        key = a;
      } else refused = a.read === "away" ? `${at.host} does not answer: ${a.why}` : "The host does not let this token in, or there is no repository at the link. Check the link and that the token may read this repository.";
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const save = () => ask(async () => must(await api.PUT("/v0/git-access", { body: { url: link, ...(way === "token" ? { token: token.trim(), ...(user.trim() ? { user: user.trim() } : {}) } : {}) } })));
  // It stands inside another form, so it is none itself.
  const enter = (e: KeyboardEvent) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    if (token.trim()) save();
  };
  const check = () => ask(async () => must(await api.GET("/v0/git-access", { params: { query: { url: link } } })));
</script>

<div class="ax-card ga">
  <div class="hd">
    <span class="mt neu"><Icon name="lock" /></span>
    <span><b>The cell may not read this repository yet</b><small>{why || "It is private, or the link is wrong."} Let it read this one repository on {hostName(at.host)}, read only.</small></span>
  </div>
  <Seg bind:value={() => way, (w) => ((picked = w), (refused = ""), (failed = null))} options={[["token", "With a token"], ["key", "With a key"]]} label="How the cell signs in" />
  {#if way === "token"}
    <p class="ax-note">{tokenWay(at.host)}</p>
    <label class="ax-fl">Token
      <input class="ax-mono" type="password" onkeydown={enter} bind:value={token} autocomplete="off" spellcheck="false" maxlength="8192" /></label>
    {#if named}
      <label class="ax-fl">User name
        <input class="ax-mono" onkeydown={enter} bind:value={user} autocomplete="off" spellcheck="false" maxlength="200" /></label>
    {:else}<button type="button" class="lk sm" onclick={() => (named = true)}>The host wants a user name too</button>{/if}
    <div class="ax-acts"><button type="button" class="b p" disabled={busy || !token.trim()} onclick={save}>{busy ? "Checking" : "Let the cell read it"}</button></div>
  {:else if key?.publicKey}
    <ol class="ks">
      <li>Copy the cell's key <Copy value={key.publicKey} label="the key" /></li>
      <li>Add it to the repository as a deploy key, in its settings. Read access is enough.</li>
    </ol>
    <div class="ax-acts"><button type="button" class="b p" disabled={busy} onclick={check}>{busy ? "Checking" : "I added it: check"}</button></div>
    {#if key.hostKey}<p class="ax-note">The cell met {at.host} with the fingerprint <span class="ax-mono">{key.hostKey}</span> and trusts no other.</p>{/if}
  {:else}
    <p class="ax-note">The cell makes a key of its own for this repository. You add its public half there; the private half never leaves the cell.</p>
    <div class="ax-acts"><button type="button" class="b p" disabled={busy} onclick={save}>{busy ? "Making it" : "Make a key"}</button></div>
  {/if}
  {#if refused}<p class="ax-note bad" role="alert">{refused}</p>{/if}
  {#if failed}<Failure error={failed} doing="letting the cell read {at.path}" />{/if}
</div>

<style>
  .ga {
    display: grid;
    gap: 12px;
    justify-items: start;
    padding: 14px 16px;
  }
  .ga > * {
    max-width: 100%;
  }
  .ga .ax-fl {
    justify-self: stretch;
  }
  .hd {
    display: flex;
    gap: 12px;
    font-size: var(--t-sm);
  }
  .hd > span:last-child {
    display: grid;
    gap: 2px;
  }
  .hd small {
    color: var(--mute);
    font-size: var(--t-cap);
    line-height: 1.4;
  }
  .ga .mt.neu {
    background: var(--surface);
    flex: none;
  }
  .ax-note {
    margin: 0;
  }
  .sm {
    font-size: var(--t-cap);
  }
  .ks {
    display: grid;
    gap: 8px;
    margin: 0;
    padding-left: 18px;
    font-size: var(--t-sm);
  }
  .ks li {
    overflow-wrap: anywhere;
  }
</style>
