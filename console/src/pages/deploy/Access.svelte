<script lang="ts">
  // Read access to one private Git repository (E-499): a token over https,
  // or a key the cell makes over ssh. It goes into the cell and nobody reads
  // it back; onread hears once the cell can read the repository.
  import { api, must } from "../../lib/api/client";
  import { hostName, repo, tokenWay, type GitAccess } from "../../lib/adapted";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Seg from "../../ds/page/Seg.svelte";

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
  let failed = $state<unknown>("");
  let copied = $state(false);

  async function ask(what: () => Promise<GitAccess>) {
    if (busy) return;
    busy = true;
    failed = "";
    try {
      const a = await what();
      if (a.read === "yes") {
        token = "";
        onread(a);
      } else if (a.way === "key") {
        if (key?.url === a.url) failed = a.read === "away" ? `${at.host} does not answer: ${a.why}` : "Not yet: the host does not let this key in. Add it to the repository, then check again.";
        key = a;
      } else failed = a.read === "away" ? `${at.host} does not answer: ${a.why}` : "The host does not let this token in, or there is no repository at the link. Check the link and that the token may read this repository.";
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const save = () => ask(async () => must(await api.PUT("/v0/git-access", { body: { url: link, ...(way === "token" ? { token: token.trim(), ...(user.trim() ? { user: user.trim() } : {}) } : {}) } })));
  // It stands inside other forms, so it is none itself.
  const enter = (e: KeyboardEvent) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    if (token.trim()) save();
  };
  const check = () => ask(async () => must(await api.GET("/v0/git-access", { params: { query: { url: link } } })));
  async function copy(v: string) {
    try {
      await navigator.clipboard.writeText(v);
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
  <Seg bind:value={() => way, (v) => ((picked = v), (failed = ""))} label="How the cell signs in" options={[["token", "With a token"], ["key", "With a key"]]} />
  {#if way === "token"}
    <p class="hint">{tokenWay(at.host)}</p>
    <label class="in"><span>Token</span><input class="tt" type="password" onkeydown={enter} bind:value={token} autocomplete="off" spellcheck="false" maxlength="8192" /></label>
    {#if named}
      <label class="in"><span>User name</span><input class="tt" onkeydown={enter} bind:value={user} autocomplete="off" spellcheck="false" maxlength="200" /></label>
    {/if}
    <div class="act">
      <button type="button" class="b p" disabled={busy || !token.trim()} onclick={save}>{busy ? "Checking" : "Let the cell read it"}</button>
      {#if !named}<button type="button" class="b q" onclick={() => (named = true)}>The host wants a user name too</button>{/if}
    </div>
  {:else if key?.publicKey}
    <p class="hint">Add the cell's key to the repository as a deploy key, in its settings. Read access is enough.</p>
    <div class="key"><code class="tt">{key.publicKey}</code><button type="button" class="b sm" onclick={() => copy(key!.publicKey!)}><Icon name={copied ? "check" : "copy"} />{copied ? "Copied" : "Copy"}</button></div>
    <div class="act"><button type="button" class="b p" disabled={busy} onclick={check}>{busy ? "Checking" : "I added it: check"}</button></div>
    {#if key.hostKey}<p class="hint">The cell met {at.host} with the fingerprint {key.hostKey} and trusts no other.</p>{/if}
  {:else}
    <p class="hint">The cell makes a key of its own for this repository. You add its public half there; the private half never leaves the cell.</p>
    <div class="act"><button type="button" class="b p" disabled={busy} onclick={save}>{busy ? "Making it" : "Make a key"}</button></div>
  {/if}
  {#if failed}<Failure error={failed} />{/if}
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
    box-shadow: inset 0 0 0 1px var(--hl);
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
