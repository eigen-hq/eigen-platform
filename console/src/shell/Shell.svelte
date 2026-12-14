<script lang="ts">
  import { ask } from "./ask.svelte";
  // The frame of every page (E-548): the black sidebar, the sheet the page
  // lies on, the bar with tabs, search and account, the light behind the
  // headline and the agent in the corner. On a phone the sidebar folds into
  // a menu and the sheet takes the full width.
  import type { Snippet } from "svelte";
  import Icon from "../ds/Icon.svelte";
  import Mark from "../ds/Mark.svelte";
  import { theme } from "../lib/theme/theme.svelte";
  import Appearance from "./Appearance.svelte";
  import Aurora, { type Mood } from "./Aurora.svelte";
  import Dock from "./Dock.svelte";
  import { ACCOUNT, at, SIDEBAR, START_TABS, visible, type Place, type Role } from "./nav";
  import Search from "./Search.svelte";

  let {
    role,
    username,
    roleLine,
    path,
    mood = "ok",
    dots = {},
    plan,
    onsignout,
    onremote,
    ontools,
    children,
  }: {
    role: Role;
    username: string;
    roleLine: string;
    path: string;
    mood?: Mood;
    /** A state dot per sidebar place: warn while the agent works on it, bad when it needs someone. */
    dots?: Record<string, "warn" | "bad" | undefined>;
    plan?: string;
    onsignout: () => void;
    onremote?: () => void;
    ontools?: () => void;
    children: Snippet;
  } = $props();

  let menu = $state(false);
  let account = $state(false);
  let look = $state(false);
  let search = $state(false);

  const side = $derived(SIDEBAR.filter((p) => typeof p === "string" || visible(p, role)));
  // A group label with nothing visible under it goes too.
  const shown = $derived(side.filter((p, i) => typeof p !== "string" || (typeof side[i + 1] === "object" && side[i + 1] !== undefined)));
  const tabs = $derived(START_TABS.filter((t) => visible(t, role)));
  const onStart = $derived(tabs.some((t) => at(t, path) && (t.href !== "/" || path === "/")) || path === "/");
  const initials = $derived(username.split(/[^a-zA-Z0-9]+/).filter(Boolean).map((w) => w[0]!.toUpperCase()).join("").slice(0, 2) || "?");
  const mac = /Mac|iPhone|iPad/.test(navigator.platform);

  $effect(() => {
    void path;
    menu = false;
    account = false;
  });

  function keys(e: KeyboardEvent) {
    if (e.isComposing) return;
    const typing = e.target instanceof HTMLElement && (e.target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(e.target.tagName));
    if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) {
      e.preventDefault();
      search = true;
    } else if (e.key === "Escape") {
      menu = account = false;
    }
  }
  const tabOn = (t: Place) => (t.href === "/" ? path === "/" : at(t, path));
  $effect(() => {
    ask.can = role === "admin";
  });
</script>

<svelte:window onkeydown={keys} />
<svelte:document onclick={() => (account = false)} />

<div class="shell" class:menu>
  <nav class="side" aria-label="Main">
    <div class="glow" aria-hidden="true"><i style="--c:var(--g1);--x:-70%;--t:29s"></i><i style="--c:var(--g2);--x:10%;--t:37s;--o:.9"></i></div>
    <a class="brand" href="/" aria-label="Eigen Console, start"><Mark size={24} />Eigen<span class="sep">Console</span></a>
    {#each shown as p (typeof p === "string" ? p : p.href)}
      {#if typeof p === "string"}
        <span class="group">{p}</span>
      {:else}
        <a href={p.href} class:on={at(p, path)} aria-current={at(p, path) ? "page" : undefined}>
          <Icon name={p.icon} size={18} />{p.label}{#if dots[p.href]}<span class="dot {dots[p.href]}" class:agent={dots[p.href] === "warn"} aria-label={dots[p.href] === "bad" ? "needs you" : "the agent is working on it"}></span>{/if}
        </a>
      {/if}
    {/each}
    <span class="grow"></span>
    <a href="/guide" class:on={path.startsWith("/guide")}><Icon name="book" size={18} />Guide</a>
    <button onclick={() => (look = true)} aria-haspopup="dialog"><Icon name="set" size={18} />Settings</button>
  </nav>

  <div class="sheet">
    <Aurora {mood} />
    <header class="top">
      <button class="burger" aria-label="Menu" aria-expanded={menu} onclick={() => (menu = !menu)}><i></i></button>
      <a class="who" href="/"><Mark size={22} />Eigen</a>
      {#if onStart && tabs.length > 1}
        <nav class="tabs" aria-label="Start">
          {#each tabs as t (t.href)}
            <a href={t.href} class:on={tabOn(t)} aria-current={tabOn(t) ? "page" : undefined}>{t.label}</a>
          {/each}
        </nav>
      {/if}
      <span class="sp"></span>
      <button class="srch" onclick={() => (search = true)} aria-label="Search" title="Search, also with {mac ? '⌘K' : 'Ctrl K'} or /">
        <Icon name="search" size={15} /><span class="lbl">Search</span><kbd class="kbd">{mac ? "⌘K" : "Ctrl K"}</kbd>
      </button>
      <div class="acct">
        <button class="av" aria-label="Account of {username}" aria-expanded={account} onclick={(e) => (e.stopPropagation(), (account = !account))}>{initials}</button>
        {#if account}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="pop" onclick={(e) => e.stopPropagation()}>
            <p class="me"><b>{username}</b><span>{roleLine}</span></p>
            {#each ACCOUNT.filter((p) => visible(p, role)) as p (p.href)}
              <a href={p.href}><Icon name={p.icon} />{p.label}</a>
            {/each}
            {#if plan && role === "admin"}<a href={plan} target="_blank" rel="noopener noreferrer"><Icon name="card" />Plan and bills<small>{new URL(plan).host}</small></a>{/if}
            {#if role === "admin" && onremote}<button onclick={() => ((account = false), onremote())}><Icon name="globe" />Outside agents</button>{/if}
            {#if role === "admin" && ontools}<button onclick={() => ((account = false), ontools())}><Icon name="wrench" />Outside tools</button>{/if}
            <hr />
            <button onclick={() => theme.setMode(theme.dark ? "light" : "dark")}><Icon name={theme.dark ? "sun" : "moon"} />{theme.dark ? "Light" : "Dark"}</button>
            <button onclick={() => ((account = false), (look = true))}><Icon name="palette" />Appearance</button>
            <button onclick={onsignout}><Icon name="out" />Sign out</button>
          </div>
        {/if}
      </div>
    </header>
    <main>{@render children()}</main>
  </div>
</div>

{#if role === "admin"}<Dock admin />{/if}
{#if search}<Search {role} onclose={() => (search = false)} />{/if}
{#if look}<Appearance onclose={() => (look = false)} />{/if}

<style>
  .shell {
    display: grid;
    grid-template-columns: var(--nav-w) minmax(0, 1fr);
    min-height: 100vh;
    background: var(--chrome);
  }
  .side {
    position: sticky;
    top: 0;
    height: 100vh;
    overflow-y: auto;
    isolation: isolate;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding: var(--s5) var(--s3) var(--s4);
    color: var(--white);
    z-index: 3;
  }
  .side :focus-visible {
    outline-color: var(--white);
    outline-offset: -2px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 40px;
    padding: 0 12px;
    margin-bottom: var(--s5);
    font-size: var(--t-lead);
    font-weight: 700;
    letter-spacing: var(--tr-t);
    flex: none;
  }
  .sep {
    font-weight: 400;
    color: rgba(255, 255, 255, 0.6);
    padding-left: 12px;
    border-left: 1px solid rgba(255, 255, 255, 0.3);
    line-height: 1;
  }
  .group {
    padding: var(--s4) 12px 6px;
    font-size: var(--t-micro);
    font-weight: 600;
    letter-spacing: var(--tr-c);
    text-transform: uppercase;
    color: rgba(255, 255, 255, 0.36);
    white-space: nowrap;
    flex: none;
  }
  .side a,
  .side button {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 36px;
    padding: 0 12px;
    flex: none;
    border: 0;
    border-radius: var(--r-pill);
    background: transparent;
    color: rgba(255, 255, 255, 0.6);
    font-size: var(--t-body);
    font-weight: 500;
    text-align: left;
    white-space: nowrap;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .side a:hover,
  .side button:hover {
    color: var(--white);
    background: rgba(255, 255, 255, 0.06);
  }
  .side a.on {
    background: rgba(255, 255, 255, 0.12);
    color: var(--white);
  }
  .side .dot {
    margin-left: auto;
    width: 7px;
    height: 7px;
  }
  .grow {
    flex: 1;
  }
  /* A faint shine behind the mark. */
  .glow {
    display: none;
    position: absolute;
    z-index: -1;
    inset: 0 0 auto;
    height: 380px;
    overflow: hidden;
    pointer-events: none;
    mask-image: linear-gradient(#000, transparent);
  }
  :global(:root[data-lv]) .glow {
    display: block;
  }
  .glow i {
    position: absolute;
    left: var(--x);
    top: -210px;
    width: 150%;
    height: 420px;
    border-radius: 50%;
    opacity: var(--o, 1);
    background: radial-gradient(closest-side, color-mix(in oklch, var(--c) var(--aurn), transparent), color-mix(in oklch, var(--c) calc(var(--aurn) * 0.5), transparent) 48%, transparent);
    animation: drift var(--t) ease-in-out infinite alternate;
    animation-play-state: var(--gplay, running);
  }

  .sheet {
    position: relative;
    isolation: isolate;
    min-width: 0;
    min-height: 100vh;
    background: var(--bg-page);
    border-radius: var(--r-screen) 0 0 var(--r-screen);
  }
  /* The pages measure their width here; the top bar stays outside, so its
     fixed parts on a phone keep to the screen. */
  main {
    container: sheet / inline-size;
  }
  .top {
    display: flex;
    align-items: center;
    gap: var(--s2);
    padding: var(--s5) var(--pad) 0;
  }
  .sp {
    flex: 1;
  }
  .burger,
  .who {
    display: none;
  }
  .tabs {
    display: flex;
    padding: 4px;
    border-radius: var(--r-pill);
    background: var(--surface);
    overflow-x: auto;
    scrollbar-width: none;
  }
  :global(:root[data-lv]) .tabs,
  :global(:root[data-lv]) .srch {
    background: var(--shade);
  }
  .tabs a {
    height: 32px;
    padding: 0 16px;
    display: flex;
    align-items: center;
    border-radius: var(--r-pill);
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--t2);
    white-space: nowrap;
    transition: color var(--d1) var(--ease), background var(--d1) var(--ease);
  }
  .tabs a:hover {
    color: var(--ink);
  }
  .tabs a.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .srch {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 176px;
    height: 40px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .srch .kbd {
    margin-left: auto;
  }
  .acct {
    position: relative;
  }
  .av {
    width: 40px;
    height: 40px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
    flex: none;
  }
  .pop {
    position: absolute;
    right: 0;
    top: calc(100% + 8px);
    z-index: 40;
    width: 260px;
    padding: 8px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg), 0 0 0 1px var(--hl);
    display: grid;
    gap: 2px;
    animation: popin 0.2s var(--ease) both;
    transform-origin: 100% 0;
  }
  .pop .me {
    margin: 0;
    padding: 8px 10px 10px;
    display: grid;
    gap: 2px;
    font-size: var(--t-sm);
  }
  .pop .me span {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .pop a,
  .pop button {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    font-size: var(--t-sm);
    text-align: left;
  }
  .pop a:hover,
  .pop button:hover {
    background: var(--surface);
  }
  .pop small {
    margin-left: auto;
    color: var(--mute);
    font-size: var(--t-micro);
  }
  .pop hr {
    border: 0;
    height: 1px;
    background: var(--hl);
    margin: 4px 6px;
  }
  main {
    min-width: 0;
  }

  /* A phone: the sheet takes the width, the sidebar becomes a menu. */
  @media (max-width: 720px) {
    .shell {
      display: block;
    }
    /* The strip on top lives in the sheet, so the menu, search and account
       on it stack above the page; the open menu starts below it. */
    .sheet::before {
      content: "";
      position: fixed;
      inset: 0 0 auto;
      height: 56px;
      background: var(--chrome);
      z-index: 44;
    }
    .side {
      position: fixed;
      inset: 56px 0 0;
      height: auto;
      background: var(--chrome);
      transform: translateX(-105%);
      opacity: 0;
      transition: transform var(--d2) var(--ease), opacity var(--d2) var(--ease);
      z-index: 50;
      padding-top: var(--s4);
    }
    .menu .side {
      transform: none;
      opacity: 1;
    }
    .side .brand {
      display: none;
    }
    .sheet {
      margin-top: 56px;
      border-radius: var(--r-screen) var(--r-screen) 0 0;
      min-height: calc(100vh - 56px);
    }
    .top {
      padding: var(--s4) var(--s4) 0;
    }
    .burger {
      display: grid;
      place-items: center;
      position: fixed;
      left: 8px;
      top: 8px;
      z-index: 60;
      width: 40px;
      height: 40px;
      border: 0;
      background: transparent;
    }
    .burger i {
      width: 16px;
      height: 2px;
      border-radius: var(--r-2);
      background: var(--white);
      box-shadow: 0 -5px 0 var(--white), 0 5px 0 var(--white);
    }
    .who {
      display: flex;
      align-items: center;
      gap: 12px;
      position: fixed;
      left: 52px;
      top: 0;
      height: 56px;
      color: var(--white);
      font-weight: 700;
      font-size: var(--t-lead);
      letter-spacing: var(--tr-t);
      z-index: 45;
    }
    .srch,
    .acct {
      position: fixed;
      top: 8px;
      z-index: 45;
    }
    .srch {
      right: 56px;
      min-width: 0;
      width: 40px;
      padding: 0;
      justify-content: center;
      background: rgba(255, 255, 255, 0.14) !important;
      color: var(--white);
    }
    .srch .lbl,
    .srch .kbd {
      display: none;
    }
    .acct {
      right: 8px;
    }
    .av {
      background: var(--white);
      color: #000;
    }
    .sp {
      display: none;
    }
  }
</style>
