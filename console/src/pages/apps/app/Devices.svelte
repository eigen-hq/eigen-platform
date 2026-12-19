<script lang="ts">
  // An app on a phone or a computer, in three steps: get the vendor's app
  // where there is one (E-358), give it the address, sign in as on the web.
  import Icon from "../../../ds/Icon.svelte";
  import Code from "../../../ds/viz/Code.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const FOR = { desktop: "Windows, macOS and Linux", ios: "iPhone and iPad", android: "Android" } as const;
  const signs = $derived(app.open ? "No account needed" : s.authMode === "oidc" || app.reach !== "anyone" ? "The same account as here" : `With ${s.title}'s own account`);
</script>

<div class="lay">
  <ol>
    {#if app.downloads.length}
      <li><em>1</em><span><b>Get the app</b>
        <span class="ax-acts get">{#each app.downloads as d (d.url)}<a class="b" href={d.url} target="_blank" rel="noopener noreferrer" title="From {new URL(d.url).host.replace(/^www\./, '')}">{d.name} for {FOR[d.platform]}<Icon name="go" size={11} /></a>{/each}</span></span></li>
      <li><em>2</em><span><b>Give it the address</b><span class="ax-acts get"><button class="b" onclick={() => s.copy(app.url!)}><Icon name={s.copied === app.url ? "check" : "copy"} size={13} />{s.copied === app.url ? "Copied" : s.host}</button></span></span></li>
    {:else}
      <li><em>1</em><span><b>Point its camera at the code</b><span class="ax-acts get"><button class="b" onclick={() => s.copy(app.url!)}><Icon name={s.copied === app.url ? "check" : "copy"} size={13} />{s.copied === app.url ? "Copied" : "Or copy the address"}</button></span></span></li>
      <li><em>2</em><span><b>Keep it on the home screen</b><small>Browser menu › Add to home screen</small></span></li>
    {/if}
    <li><em>3</em><span><b>Sign in</b><small>{signs}</small></span></li>
  </ol>
  {#if app.url}<figure><Code text={app.url} size={168} /><figcaption>{s.host}</figcaption></figure>{/if}
</div>
{#if s.ruled && app.reach === "network"}<p class="ax-note">Opens only from your company's network. <a class="lk" href="/addresses">On the road ›</a></p>{/if}
<p class="ax-note"><a class="lk" href="/team">Lost a phone? Sign it out ›</a></p>

<style>
  .lay {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: var(--s5);
    align-items: center;
  }
  ol {
    display: grid;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    gap: 12px;
    align-items: flex-start;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  li > span {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  em {
    flex: none;
    display: grid;
    place-items: center;
    width: var(--h-s);
    height: var(--h-s);
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-style: normal;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  li small {
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.4;
  }
  .get {
    margin-top: 8px;
  }
  .get .b {
    background: var(--surface);
    height: auto;
    min-height: 30px;
    white-space: normal;
    padding: 6px 12px;
    line-height: 1.25;
  }
  figure {
    display: grid;
    justify-items: center;
    gap: 8px;
    margin: 0;
  }
  figcaption {
    max-width: 190px;
    font-size: var(--t-cap);
    color: var(--mute);
    text-align: center;
    overflow-wrap: anywhere;
  }
  @container sheet (max-width: 520px) {
    .lay {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
