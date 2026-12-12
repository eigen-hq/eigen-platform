<script lang="ts">
  // Read access to one private Git repository (E-499): a token over https,
  // or a key the cell makes over ssh. It goes into the cell and nobody reads
  // it back; onread hears once the cell can read the repository.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import { hostName, repo, tokenWay, type GitAccess } from "../lib/adapted";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";

  let { url, why, onread }: { url: string; why?: string; onread: (a: GitAccess) => void } = $props();

  const at = $derived(repo(url));
  const ssh = $derived(!/^https?:/i.test(url.trim()));
  let picked = $state<"token" | "key" | null>(null);
  const way = $derived(picked ?? (ssh ? "key" : "token"));
  // The same repository's link for each way.
  const link = $derived(way === "key" ? (ssh ? url.trim() : `ssh://git@${at.host}/${at.path}.git`) : ssh ? `https://${at.host}/${at.path}` : url.trim());
  let token = $state("");
  let user = $state("");
  let key = $state<GitAccess | null>(null);
  let busy = $state(false);
  let failed = $state<unknown>("");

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
</script>

<section class="access" aria-labelledby="h-git-access">
  <div class="head">
    <span class="badge" aria-hidden="true"><Icon name="lock" size={16} stroke={2} /></span>
    <div>
      <h3 id="h-git-access">The cell may not read this repository yet</h3>
      <p>{why || "It is private, or the link is wrong."} Let the cell read <strong class="mono">{at.path}</strong> on {hostName(at.host)}: read only, this one repository.</p>
    </div>
  </div>
  <Segmented label="How the cell signs in" value={way} onpick={(w) => ((picked = w), (failed = ""))} options={[["token", "With a token"], ["key", "With a key"]]} />
  {#if way === "token"}
    <div class="fields">
      <p class="hint">{tokenWay(at.host)}</p>
      <label class="field">Token
        <input class="mono" type="password" onkeydown={enter} bind:value={token} autocomplete="off" spellcheck="false" maxlength="8192" /></label>
      <details>
        <summary>The host wants a user name too</summary>
        <label class="field">User name
          <input class="mono" onkeydown={enter} bind:value={user} autocomplete="off" spellcheck="false" maxlength="200" /></label>
      </details>
      <div><Button disabled={busy || !token.trim()} onclick={save}>{busy ? "Checking" : "Let the cell read it"}</Button></div>
    </div>
  {:else if key?.publicKey}
    <ol>
      <li>Copy the cell's key:<CopyValue box value={key.publicKey} label="the key" /></li>
      <li>Add it to the repository as a deploy key, in the repository's settings. Read access is enough.</li>
      <li><Button disabled={busy} onclick={check}>{busy ? "Checking" : "I added it: check"}</Button></li>
    </ol>
    {#if key.hostKey}<p class="hint">The cell met {at.host} with the fingerprint <span class="mono">{key.hostKey}</span> and trusts no other.</p>{/if}
  {:else}
    <p class="hint">The cell makes a key of its own for this repository. You add its public half there; the private half never leaves the cell.</p>
    <div><Button disabled={busy} onclick={save}>{busy ? "Making it" : "Make a key"}</Button></div>
  {/if}
  {#if failed}<div class="failbox"><Failure error={failed} /></div>{/if}
</section>

<style>
  .access {
    display: grid;
    gap: 14px;
    justify-items: start;
    padding: 18px 20px;
    border: 1px solid var(--color-line-strong);
    border-radius: var(--radius-box);
    background: var(--color-surface);
  }
  .access > * {
    max-width: 100%;
  }
  .head {
    display: flex;
    gap: 12px;
  }
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 34px;
    height: 34px;
    border-radius: 11px;
    background: var(--color-tile);
    color: var(--color-ink);
  }
  h3 {
    margin: 0;
    font-size: 15px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .head p {
    margin: 3px 0 0;
    font-size: 13.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .fields {
    display: grid;
    gap: 12px;
    width: 100%;
  }
  .field input {
    width: 100%;
  }
  summary {
    width: fit-content;
    font-size: 12.5px;
    color: var(--color-muted);
    cursor: pointer;
  }
  details .field {
    margin-top: 10px;
  }
  .hint {
    margin: 0;
    font-size: 13px;
    line-height: 1.5;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  ol {
    display: grid;
    gap: 12px;
    width: 100%;
    margin: 0;
    padding-left: 18px;
    font-size: 13.5px;
    color: var(--color-ink);
  }
  li :global(.box) {
    margin-top: 8px;
  }
  .failbox {
    margin: 0;
    width: 100%;
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
