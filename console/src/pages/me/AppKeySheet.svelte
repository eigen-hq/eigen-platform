<script lang="ts">
  // One app's key in three connected steps (E-535): make it in the app,
  // paste it here, and the agents work there as the person. The key goes to
  // the API once and is never shown again. A key there is can be replaced
  // or taken back.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import "../../ds/page/sheet.css";
  import Step from "./Step.svelte";

  type S = components["schemas"];
  type Key = S["AppKey"];
  let { app, keys, onclose, onchange }: { /** The app it opens at; empty lets the person pick one. */ app: string; keys: Key[] | null; onclose: () => void; onchange: (keys: Key[]) => void } = $props();

  let apps = $state<S["MyApp"][] | null>(null);
  let lost = $state<unknown>(null);
  async function load() {
    lost = null;
    try {
      apps = must(await api.GET("/v0/me/apps"));
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    load();
  });

  // svelte-ignore state_referenced_locally
  let pick = $state(app);
  let q = $state("");
  const found = $derived((apps ?? []).filter((a) => `${a.title} ${a.name}`.toLowerCase().includes(q.trim().toLowerCase())));
  const it = $derived(apps?.find((a) => a.name === pick));
  const has = $derived(keys?.find((k) => k.app === pick));
  const title = $derived(it?.title || has?.title || pick);

  // How the app takes it, in the words its settings use; the API's names stay underneath.
  type Scheme = "Bearer" | "Basic" | "token" | "Token";
  const HOW: [Scheme, string, string][] = [
    ["Bearer", "An API key or access token", "Most apps take it this way."],
    ["Basic", "An app password, with my login there", "The app made a password for other programs."],
    ["token", 'A token after the word "token"', 'Its docs show "Authorization: token …".'],
    ["Token", 'A token after the word "Token"', 'Its docs show "Authorization: Token …", with a capital T.'],
  ];
  let scheme = $state<Scheme>("Bearer");
  let login = $state("");
  let key = $state("");
  let busy = $state(false);
  let failed = $state<{ error: unknown; doing: string; again: () => void } | null>(null);
  let kept = $state(false);
  let taking = $state(false);

  async function keep() {
    if (!key.trim() || busy) return;
    busy = true;
    failed = null;
    try {
      const k = must(await api.PUT("/v0/me/app-keys/{name}", { params: { path: { name: pick } }, body: { scheme, key: scheme === "Basic" ? `${login.trim()}:${key}` : key.trim() } }));
      key = login = "";
      kept = true;
      onchange([...(keys ?? []).filter((x) => x.app !== pick), k]);
      moment.show("happy");
    } catch (error) {
      failed = { error, doing: `keeping your key for ${title}`, again: keep };
    } finally {
      busy = false;
    }
  }
  async function take() {
    busy = true;
    failed = null;
    try {
      must(await api.DELETE("/v0/me/app-keys/{name}", { params: { path: { name: pick } } }));
      onchange((keys ?? []).filter((x) => x.app !== pick));
      onclose();
    } catch (error) {
      failed = { error, doing: `taking back your key for ${title}`, again: take };
    } finally {
      busy = false;
    }
  }
  function help() {
    // Its name, not its title: a title is someone's free text.
    ask.open(`How do I make an API key or app password for myself in the app ${pick}?`, `the app ${pick}`, true);
    onclose();
  }
</script>

{#snippet lead()}<AppIcon {title} mark={mark([pick, title])} size={32} />{/snippet}

<Sheet title={pick ? `Your own key for ${title}` : "In which app?"} icon="key" lead={pick ? lead : undefined} mid asks={false} {onclose}>
  {#if !pick}
    {#if lost}<Failure error={lost} doing="reading your apps" onretry={load} />
    {:else if !apps}<p class="sh-p">Looking for your apps …</p>
    {:else}
      <p class="sh-p">Only an app with a sign-in of its own needs a key. If yours needs none, I say so.</p>
      {#if apps.length > 8}<div class="frm sr"><input bind:value={q} type="search" placeholder="Search your apps" aria-label="Search your apps" /></div>{/if}
      <div class="apps">
        {#each found as a (a.name)}
          <button type="button" onclick={() => (pick = a.name)}>
            <span class="ic"><AppIcon title={a.title} mark={mark([a.name, a.title])} size={48} />{#if keys?.some((k) => k.app === a.name)}<i><Icon name="key" size={10} /></i>{/if}</span>
            <span>{a.title}</span>
          </button>
        {:else}<p class="sh-p">{apps.length ? `No app called "${q.trim()}".` : "You can open no app yet. An admin gives you one."}</p>{/each}
      </div>
    {/if}
  {:else}
    {#if has && !kept}
      <div class="have">
        <span><b>I work there as you, since {ago(has.at)}.</b> The key stays in the cell and shows nowhere.</span>
        {#if taking}
          <span class="cf"><span>I then work there only with my own rights. The key itself stays valid in {title} until you delete it there.</span><button type="button" class="b" disabled={busy} onclick={take}>{busy ? "Taking it back …" : "Yes, take it back"}</button><button type="button" class="b" disabled={busy} onclick={() => (taking = false)}>Keep it</button></span>
        {:else}<button type="button" class="b" onclick={() => (taking = true)}>Take it back</button>{/if}
      </div>
      <h3 class="sh-h">Replace it with a new one</h3>
    {/if}
    <ol class="steps">
      <Step n={1} title="Make a key in {title}" done={kept || !!key}>
        <p>Open your own settings there and look for API tokens, access tokens or app passwords. Name it so you know it again, such as "agents".</p>
        <span class="acts">
          {#if it?.url}<a class="b" href={it.url} target="_blank" rel="noopener"><Icon name="go" size={14} />Open {title}</a>{/if}
          {#if ask.can}<button type="button" class="b" onclick={help}><Icon name="chat" size={14} />Show me how</button>{/if}
        </span>
      </Step>
      <Step n={2} title="Paste it here" done={kept}>
        {#if kept}
          <p>Kept. I do not show it again.</p>
        {:else}
          <form class="frm" onsubmit={(e) => (e.preventDefault(), keep())}>
            <label>What {title} gave you<select bind:value={scheme} disabled={busy}>{#each HOW as [v, label] (v)}<option value={v}>{label}</option>{/each}</select><small>{HOW.find(([v]) => v === scheme)![2]}</small></label>
            {#if scheme === "Basic"}<label>Your login there<input bind:value={login} required autocomplete="off" pattern="[^:]+" disabled={busy} /></label>{/if}
            <label>{scheme === "Basic" ? "The app password" : "The key"}<input type="password" bind:value={key} required maxlength="4096" autocomplete="new-password" disabled={busy} /></label>
            {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.again} />{/if}
            <div class="acts"><button class="b p" disabled={busy || !key.trim()}>{busy ? "Keeping it …" : has ? "Replace the key" : "Keep the key"}</button></div>
          </form>
        {/if}
      </Step>
      <Step n={3} title="I work in {title} as you" done={kept}>
        <p>{kept ? "From now on" : "From then on"} your agents and your own assistant see and do there what you may, when you ask for it. The key goes to {title} only, never to an AI model.</p>
        {#if kept}<button type="button" class="b p" onclick={onclose}>Done</button>{/if}
      </Step>
    </ol>
  {/if}
</Sheet>

<style>
  .sr {
    margin-bottom: var(--s3);
  }
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(88px, 1fr));
    gap: 4px;
  }
  .apps button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 8px;
    padding: 12px 4px 10px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    font-size: var(--t-cap);
    font-weight: 500;
    line-height: 1.25;
    text-align: center;
    overflow-wrap: anywhere;
    transition: background var(--d1) var(--ease);
  }
  .apps button:hover {
    background: var(--bg-page);
  }
  .ic {
    position: relative;
  }
  .ic i {
    position: absolute;
    right: -5px;
    bottom: -5px;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .have {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 16px;
    padding: 14px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.45;
  }
  .have > span:first-child {
    flex: 1 1 240px;
  }
  .have .b {
    background: var(--surface);
  }
  .cf {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .cf span {
    flex: 1 1 100%;
    color: var(--t2);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
</style>
