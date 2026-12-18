<script lang="ts">
  // Where an app's source lies and whether the cell has a key or token of
  // its own for it (E-499); an admin has the cell forget it.
  import { api, must } from "../../../lib/api/client";
  import { hostName, page, repo, type GitAccess } from "../../../lib/adapted";
  import { sourceMark } from "../../../lib/logos";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import type { AppPage } from "./page.svelte";
  import Git from "./Git.svelte";
  import Sure from "./Sure.svelte";

  let { s, url }: { s: AppPage; url: string } = $props();
  const at = $derived(repo(url));
  let a = $state<GitAccess | null>(null);
  let failed = $state<unknown>(null);
  let giving = $state(false);
  async function read() {
    failed = null;
    try {
      a = must(await api.GET("/v0/git-access", { params: { query: { url } } }));
    } catch (e) {
      failed = e;
    }
  }
  read();
  const forget = () =>
    s.act(async () => {
      must(await api.DELETE("/v0/git-access", { params: { query: { url } } }));
      await read();
      return { text: `The cell forgot its ${a?.way === "key" ? "key" : "token"} for ${at.path}.` };
    });
  const says = $derived(!a ? "" : a.read === "yes" ? (a.access ? `The cell reads it with ${a.way === "key" ? "a key of its own" : "the token you gave it"}` : "Everyone may read it, so the cell needs no key") : a.read === "away" ? `${hostName(at.host)} does not answer` : "The cell may not read it");
</script>

<div class="from">
  <AppIcon title={hostName(at.host)} mark={sourceMark("git", page(url))} size={44} />
  <span><b>{at.path || url}</b><small>on {hostName(at.host)}{says ? ` · ${says}` : ""}</small></span>
  {#if page(url)}<a class="b" href={page(url)} target="_blank" rel="noopener noreferrer">Look at it<Icon name="go" size={11} /></a>{/if}
</div>
{#if failed}<Failure error={failed} doing="asking whether the cell may read the source of {s.title}" onretry={read} />
{:else if !a}<p class="ax-note">Asking {hostName(at.host)} …</p>
{:else if giving || (a.read === "private" && !a.access)}
  <Git {url} why={a.why} onread={(x) => ((a = x), (giving = false))} />
{:else}
  <div class="ax-card gap">
    {#if a.access}
      <Row icon="key" title={a.way === "key" ? "A key of the cell's own" : "A token"} note="Read only, for this one repository. Without it, updates from the source stop; {s.title} keeps running.">
        {#snippet trail()}<button class="b" onclick={() => (giving = true)}>Give a new one</button><Sure {s} key="git" label="Forget it" run={forget} />{/snippet}
      </Row>
    {:else if a.read === "yes"}
      <Row icon="globe" title="No key needed" note="The repository is public.">{#snippet trail()}<button class="lk" onclick={() => (giving = true)}>Give it one anyway ›</button>{/snippet}</Row>
    {:else}
      <Row icon="warn" title={says} note={a.why || "I try again with the next update."}>{#snippet trail()}<button class="b" onclick={read}>Try again</button>{/snippet}</Row>
    {/if}
  </div>
  <Tech cells={[["Repository", a.url], ...(a.hostKey ? [["The host's fingerprint", a.hostKey] as [string, string]] : []), ...(a.publicKey ? [["The cell's public key", a.publicKey] as [string, string]] : []), ...(a.project ? [["A copy of", a.project] as [string, string]] : [])]} />
{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
  .from {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .from span {
    display: grid;
    min-width: 0;
  }
  .from b {
    font-size: var(--t-lead);
    overflow-wrap: anywhere;
  }
  .from small {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .from .b {
    background: var(--surface);
  }
</style>
