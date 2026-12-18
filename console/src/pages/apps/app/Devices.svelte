<script lang="ts">
  // An app on a phone or a computer, in three steps: get the vendor's app
  // where there is one (E-358), give it the address, sign in as on the web.
  import Icon from "../../../ds/Icon.svelte";
  import Code from "../../../ds/viz/Code.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const FOR = { desktop: "Windows, macOS and Linux", ios: "iPhone and iPad", android: "Android" } as const;
  const signs = $derived(app.open ? "It asks for no account of the cell." : s.authMode === "oidc" || app.reach !== "anyone" ? "The same account as here, as on the web." : `With ${s.title}'s own account.`);
</script>

<div class="lay">
  <ol>
    {#if app.downloads.length}
      <li><em>1</em><span><b>Get the app</b><small>It comes from its maker, not from the cell.</small>
        <span class="ax-acts get">{#each app.downloads as d (d.url)}<a class="b" href={d.url} target="_blank" rel="noopener noreferrer" title="From {new URL(d.url).host.replace(/^www\./, '')}">{d.name} for {FOR[d.platform]}<Icon name="go" size={11} /></a>{/each}</span></span></li>
      <li><em>2</em><span><b>Give it the address</b><small>When it asks for a server, this is it. <button class="lk" onclick={() => s.copy(app.url!)}>{s.copied === app.url ? "Copied" : `Copy ${s.host}`}</button></small></span></li>
    {:else}
      <li><em>1</em><span><b>Open it with the camera</b><small>Hold the phone's camera on the code, then tap the link. On a computer, <button class="lk" onclick={() => s.copy(app.url!)}>{s.copied === app.url ? "copied" : "copy the address"}</button>.</small></span></li>
      <li><em>2</em><span><b>Keep it on the home screen</b><small>In the browser's menu, "Add to home screen". It opens like any other app from then on.</small></span></li>
    {/if}
    <li><em>3</em><span><b>Sign in</b><small>{signs}</small></span></li>
  </ol>
  {#if app.url}<figure><Code text={app.url} size={168} /><figcaption>{s.host}</figcaption></figure>{/if}
</div>
{#if s.ruled && app.reach === "network"}<p class="ax-note">{s.title} opens only from your company's network. On the road, the device has to be in the cell's private network first. <a class="lk" href="/addresses">How that works ›</a></p>{/if}
<p class="ax-note">A lost phone? Sign it out under Team, and nothing on it opens {s.title} any more.</p>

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
