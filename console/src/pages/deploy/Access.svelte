<script lang="ts">
  // Read access to one private Git repository (E-499): a token over https,
  // or a key the cell makes over ssh. It goes into the cell and nobody reads
  // it back; onread hears once the cell can read the repository.
  import { hostName, tokenWay, type GitAccess } from "../../lib/adapted";
  import { ReadAccess } from "../../lib/gitaccess.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import { toClipboard } from "../../lib/clipboard";

  let { url, why, onread }: { url: string; why?: string; onread: (a: GitAccess) => void } = $props();

  const git = new ReadAccess(() => url, (a) => onread(a));
  const at = $derived(git.at);
  let copied = $state(false);
  async function copy(v: string) {
    try {
      await toClipboard(v);
      copied = true;
      setTimeout(() => (copied = false), 1600);
    } catch (e) {
      console.error("the key could not be copied; it stays selectable", e);
    }
  }
</script>

<div class="acc">
  <div class="ah">
    <span class="mt neu"><Icon name="lock" /></span>
    <span><b>The cell may not read this repository yet</b><small>{why || "It is private, or the link is wrong."} Let it read {at.path} on {hostName(at.host)}: read only, this one repository.</small></span>
  </div>
  <Seg bind:value={() => git.way, git.pick} label="How the cell signs in" options={[["token", "With a token"], ["key", "With a key"]]} />
  {#if git.way === "token"}
    <p class="hint">{tokenWay(at.host)}</p>
    <label class="in"><span>Token</span><input class="tt" type="password" onkeydown={git.enter} bind:value={git.token} autocomplete="off" spellcheck="false" maxlength="8192" /></label>
    {#if git.named}
      <label class="in"><span>User name</span><input class="tt" onkeydown={git.enter} bind:value={git.user} autocomplete="off" spellcheck="false" maxlength="200" /></label>
    {/if}
    <div class="act">
      <button type="button" class="b p" disabled={git.busy || !git.token.trim()} onclick={git.save}>{git.busy ? "Checking" : "Let the cell read it"}</button>
      {#if !git.named}<button type="button" class="b q" onclick={() => (git.named = true)}>The host wants a user name too</button>{/if}
    </div>
  {:else if git.key?.publicKey}
    <p class="hint">Add the cell's key to the repository as a deploy key, in its settings. Read access is enough.</p>
    <div class="key"><code class="tt">{git.key.publicKey}</code><button type="button" class="b sm" onclick={() => copy(git.key!.publicKey!)}><Icon name={copied ? "check" : "copy"} />{copied ? "Copied" : "Copy"}</button></div>
    <div class="act"><button type="button" class="b p" disabled={git.busy} onclick={git.check}>{git.busy ? "Checking" : "I added it: check"}</button></div>
    {#if git.key.hostKey}<p class="hint">The cell met {at.host} with the fingerprint {git.key.hostKey} and trusts no other.</p>{/if}
  {:else}
    <p class="hint">The cell makes a key of its own for this repository. You add its public half there; the private half never leaves the cell.</p>
    <div class="act"><button type="button" class="b p" disabled={git.busy} onclick={git.save}>{git.busy ? "Making it" : "Create a key"}</button></div>
  {/if}
  {#if git.refused || git.failed}<Failure error={git.refused || git.failed} />{/if}
</div>

<style>
  .acc {
    display: grid;
    gap: var(--s3);
    justify-items: start;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .ah {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
  }
  .ah .mt {
    width: 32px;
    height: 32px;
    background: var(--surface);
  }
  .ah b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .ah small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.4;
    margin-top: 2px;
    overflow-wrap: anywhere;
  }
  .hint {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  .in {
    display: grid;
    gap: 4px;
    width: 100%;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .in input {
    height: var(--h-m);
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--surface);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--edge);
    font-size: var(--t-sm);
    outline: 0;
  }
  .in input:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .act {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }
  .key {
    display: flex;
    gap: 8px;
    align-items: center;
    width: 100%;
  }
  .key code {
    flex: 1;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--r-sm);
    background: var(--surface);
    font-size: var(--t-cap);
    overflow-wrap: anywhere;
  }
</style>
