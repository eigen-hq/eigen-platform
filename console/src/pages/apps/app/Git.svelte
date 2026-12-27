<script lang="ts">
  // Read access to one private Git repository (E-499), inside the sheet that
  // asks for it: a token over https, or a key the cell makes over ssh. It
  // goes into the cell and nobody reads it back; onread hears once the cell
  // can read the repository.
  import { hostName, tokenWay, type GitAccess } from "../../../lib/adapted";
  import { ReadAccess } from "../../../lib/gitaccess.svelte";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Copy from "./Copy.svelte";

  let { url, why, onread }: { url: string; why?: string; onread: (a: GitAccess) => void } = $props();

  const git = new ReadAccess(() => url, (a) => onread(a));
  const at = $derived(git.at);
</script>

<div class="ax-card ga">
  <div class="hd">
    <span class="mt neu"><Icon name="lock" /></span>
    <span><b>The cell may not read this repository yet</b><small>{why || "It is private, or the link is wrong."} Let it read this one repository on {hostName(at.host)}, read only.</small></span>
  </div>
  <Seg bind:value={() => git.way, git.pick} options={[["token", "With a token"], ["key", "With a key"]]} label="How the cell signs in" />
  {#if git.way === "token"}
    <p class="ax-note">{tokenWay(at.host)}</p>
    <label class="ax-fl">Token
      <input class="ax-mono" type="password" onkeydown={git.enter} bind:value={git.token} autocomplete="off" spellcheck="false" maxlength="8192" /></label>
    {#if git.named}
      <label class="ax-fl">User name
        <input class="ax-mono" onkeydown={git.enter} bind:value={git.user} autocomplete="off" spellcheck="false" maxlength="200" /></label>
    {:else}<button type="button" class="lk sm" onclick={() => (git.named = true)}>The host wants a user name too</button>{/if}
    <div class="ax-acts"><button type="button" class="b p" disabled={git.busy || !git.token.trim()} onclick={git.save}>{git.busy ? "Checking" : "Let the cell read it"}</button></div>
  {:else if git.key?.publicKey}
    <ol class="ks">
      <li>Copy the cell's key <Copy value={git.key.publicKey} label="the key" /></li>
      <li>Add it to the repository as a deploy key, in its settings. Read access is enough.</li>
    </ol>
    <div class="ax-acts"><button type="button" class="b p" disabled={git.busy} onclick={git.check}>{git.busy ? "Checking" : "I added it: check"}</button></div>
    {#if git.key.hostKey}<p class="ax-note">The cell met {at.host} with the fingerprint <span class="ax-mono">{git.key.hostKey}</span> and trusts no other.</p>{/if}
  {:else}
    <p class="ax-note">The cell makes a key of its own for this repository. You add its public half there; the private half never leaves the cell.</p>
    <div class="ax-acts"><button type="button" class="b p" disabled={git.busy} onclick={git.save}>{git.busy ? "Making it" : "Create a key"}</button></div>
  {/if}
  {#if git.refused}<p class="ax-note bad" role="alert">{git.refused}</p>{/if}
  {#if git.failed}<Failure error={git.failed} doing="letting the cell read {at.path}" />{/if}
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
