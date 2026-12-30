<script lang="ts">
  import { ask } from "./ask.svelte";
  // The frame of every page (E-552): the black sidebar, the sheet the page
  // lies on, the bar with tabs, search and account, the light behind the
  // headline and the agent in the corner. On a phone the sidebar folds into
  // a menu and the sheet takes the full width.
  import { untrack, type Snippet } from "svelte";
  import { fullName } from "../lib/api/auth";
  import { api, signedIn } from "../lib/api/client";
  import { initials } from "../lib/team";
  import Icon from "@cell/ui/Icon.svelte";
  import { skip } from "@cell/ui/keyboard";
  import Mark from "@cell/ui/Mark.svelte";
  import { alive } from "../ds/alive";
  import { strip } from "../ds/more";
  import { look } from "./look.svelte";
  import Aurora, { type Mood } from "./Aurora.svelte";
  import Dock from "./Dock.svelte";
  import { dots as marks, type Dot } from "./dots.svelte";
  import { areaOf, AREAS, asks, at, bar, placeOf, SETTINGS, START_TABS, visible, type Area, type Place, type Role } from "./nav";
  import { route } from "../lib/route";
  import { newPage } from "../lib/gloss.svelte";
  import { Code, soon } from "./code.svelte";
  import { search } from "./chrome.svelte";
  import { provider } from "./provider.svelte";
  import TabBar from "./TabBar.svelte";
  import { phone } from "../ds/phone.svelte";

  let {
    role,
    username,
    roleLine,
    path,
    mood = "ok",
    dots = {},
    waits = false,
    guest = false,
    children,
  }: {
    role: Role;
    username: string;
    roleLine: string;
    path: string;
    mood?: Mood;
    /** A state dot per sidebar place: warn while the agent works on it, wait when it needs someone, bad when it is down or under attack. */
    dots?: Record<string, Dot>;
    /** Something waits for this person. */
    waits?: boolean;
    /** Someone from outside (E-939): their apps and their settings, nothing to search or to ask. */
    guest?: boolean;
    children: Snippet;
  } = $props();

  // Opened with a press: the page does not wait for them.
  const SEARCH = new Code(() => import("./Search.svelte")), LOOK = new Code(() => import("./Appearance.svelte"));
  soon(() => mood, SEARCH, LOOK);
  $effect(() => {
    if (search.open) void SEARCH.bring();
    if (look.open) void LOOK.bring();
  });

  let top = $state<HTMLElement>();

  const side = $derived(AREAS.filter((p) => typeof p === "string" || visible(p, role)));
  // A group label with nothing visible under it goes too.
  const shown = $derived(side.filter((p, i) => typeof p !== "string" || (typeof side[i + 1] === "object" && side[i + 1] !== undefined)));
  const tabs = $derived(guest ? [] : START_TABS.filter((t) => visible(t, role)));
  const onStart = $derived(guest ? path !== SETTINGS.href : tabs.some((t) => at(t, path)));
  // In an area: the way back to Start, its name and its tabs.
  const area = $derived(areaOf(path, role));
  // From one source, whatever page is open, and only what needs a person: the agent at work is said on the page.
  const areaDot = (a: Area) => (dots[a.href] === "warn" ? undefined : dots[a.href]);
  // As everyone else sees them: by their name, not by what they sign in with.
  const name = $derived(fullName() || username);
  const mac = /Mac|iPhone|iPad/.test(navigator.platform);

  $effect(() => {
    newPage(path);
  });

  // A phone (E-1613): the strip on top says where one is and leads back; the bar at the thumb leads everywhere.
  const root = $derived(guest || bar(role).some((t) => t.href === path));
  const here = $derived.by(() => {
    const { section, rest } = route(path);
    return section === "/apps" && rest ? rest[0]!.toUpperCase() + rest.slice(1) : path === "/" || guest ? "" : (placeOf(path)?.label ?? "");
  });
  let moved = 0;
  $effect(() => {
    void path;
    moved++;
  });
  // Where one came from in the console; opened by a link, the page above this one.
  function back() {
    const { section, rest } = route(path);
    // The browser knows whether a page of the console lies behind; one that does not say counts by the pages seen.
    const behind = (window as { navigation?: { canGoBack: boolean } }).navigation?.canGoBack ?? moved > 1;
    if (behind) return ((moved -= 2), history.back());
    history.pushState(null, "", rest ? section : "/all");
    dispatchEvent(new PopStateEvent("popstate"));
  }
  // Under the strip the page goes on: then it gets an edge.
  let under = $state(false);
  const elsewhere = $derived(Object.entries(dots).some(([href, d]) => (d === "bad" || d === "wait") && href !== "/apps" && href !== "/team"));

  // Where the tabs are wider than their room, the open one is in view.
  $effect(() => {
    void path;
    const on = top?.querySelector("[aria-current=page]"), row = on?.closest(".tnav, .tabs");
    if (on && row) row.scrollLeft += Math.max(0, on.getBoundingClientRect().right - row.getBoundingClientRect().right + 12);
  });

  $effect.pre(() => {
    ask.path = path;
  });

  // The browser's tab says where one is; an app's page says which app.
  $effect(() => {
    const app = decodeURIComponent(/^\/apps\/([^/]+)/.exec(path)?.[1] ?? "");
    document.title = [app && app[0]!.toUpperCase() + app.slice(1), placeOf(path)?.label, "Console"].filter(Boolean).join(" · ");
  });

  function keys(e: KeyboardEvent) {
    if (e.isComposing || guest) return;
    const typing = e.target instanceof HTMLElement && (e.target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(e.target.tagName));
    if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing)) {
      e.preventDefault();
      search.open = true;
    }
  }
  const tabOn = (t: Place) => at(t, path);
  $effect(() => {
    ask.can = !guest && (role === "admin" || (asks(role) && ask.brain));
  });
  // Said with the sign-in, and asked again on each page while there is none: it may have been set up meanwhile.
  let looked = false;
  $effect(() => {
    void path;
    if (!looked) {
      looked = true;
      ask.brain = signedIn()?.agentReady ?? true;
      ask.duty = signedIn()?.onDuty ?? "";
    } else if (!untrack(() => ask.brain)) void api.GET("/v0/whoami").then(({ data }) => data && ((ask.brain = !!data.agentReady), (ask.duty = data.onDuty ?? ""))).catch(() => {});
  });
</script>

<svelte:window onkeydown={keys} onscroll={() => (under = scrollY > 8)} />

<div class="shell">
  <!-- Past the areas and tabs, which stand before every page. -->
  <button type="button" class="skip" onclick={skip}>Skip to the content</button>
  {#if !phone.current}
  <nav class="side" aria-label="Main">
    <div class="glow" aria-hidden="true"><i class="g1"></i><i class="g2"></i></div>
    <a class="brand" href="/" aria-label="Eigen Console, start"><Mark size={24} />Eigen{" "}<span class="sep">Console</span></a>
    <a href="/" class:on={onStart} aria-current={onStart ? "page" : undefined}><Icon name={guest ? "apps" : "home"} size={18} />{guest ? "Your apps" : "Start"}</a>
    {#each shown as p (typeof p === "string" ? p : p.href)}
      {#if typeof p === "string"}
        <span class="group">{p}</span>
      {:else}
        {@const on = area?.href === p.href}
        {@const d = areaDot(p)}
        <a href={p.href} class:on aria-current={on ? "page" : undefined}>
          <Icon name={p.icon} size={18} />{p.label}{#if d}<span class="dot {d}" aria-label="needs you"></span>{/if}
        </a>
      {/if}
    {/each}
    <span class="grow"></span>
    <a href={SETTINGS.href} class:on={path === SETTINGS.href} aria-current={path === SETTINGS.href ? "page" : undefined}><Icon name="set" size={18} />Settings</a>
  </nav>
  {/if}

  <div class="sheet">
    <Aurora {mood} />
    {#if phone.current}
    <header class="strip" class:under>
      {#if root}<a class="av" href={SETTINGS.href} aria-label="Settings of {name}" data-i={initials(name)}></a>
      {:else}<button type="button" class="rd" aria-label="Back" onclick={back}><Icon name="back" size={18} /></button>{/if}
      {#if here}<b>{here}</b>{:else}<Mark size={24} />{/if}
      {#if !guest}<button type="button" class="rd" aria-label="Search" onclick={() => (search.open = true)}><Icon name="search" size={18} /></button>{:else}<span></span>{/if}
    </header>
    {:else}
    <header class="top" bind:this={top}>
      {#if area}
        <div class="tnav" use:strip={path}>
          <div class="crumb"><a class="bk" href="/" aria-label="Back to Start" title="Back to Start"><Icon name="back" size={14} /></a><b>{area.label}</b></div>
          {#if area.tabs.length > 1}
            <nav class="ptabs" aria-label={area.label}>
              {#each area.tabs as t (t.href)}
                {@const d = tabOn(t) ? undefined : marks.get(t.href)}
                <a href={t.href} class:on={tabOn(t)} aria-current={tabOn(t) ? "page" : undefined}>{t.label}{#if d && d !== "warn"}<i class="tdot {d}" title="Something waits here"></i>{/if}</a>
              {/each}
            </nav>
          {/if}
        </div>
      {:else if onStart && tabs.length > 1}
        <nav class="tabs" aria-label="Start" use:strip={path}>
          {#each tabs as t (t.href)}
            <a href={t.href} class:on={tabOn(t)} aria-current={tabOn(t) ? "page" : undefined}>{t.label}</a>
          {/each}
        </nav>
      {/if}
      <span class="sp"></span>
      {#if !guest}<button class="srch" onclick={() => (search.open = true)} aria-label="Search" title="Search, also with {mac ? '⌘K' : 'Ctrl K'} or /">
        <Icon name="search" size={15} /><span class="lbl">Search</span><kbd class="kbd" data-i={mac ? "⌘K" : "Ctrl K"}></kbd>
      </button>{/if}
      <a class="av" href={SETTINGS.href} aria-label="Settings of {name}" title="{name}, {roleLine}" data-i={initials(name)}></a>
    </header>
    {/if}
    <main use:alive tabindex="-1">{@render children()}</main>
  </div>
</div>

{#if ask.can}
  <Dock admin={role === "admin"}>
    {#snippet bar(agent)}<TabBar {role} {path} {waits} marked={elsewhere} mood={agent.mood} open={agent.open} onask={agent.ask} bind:face={() => undefined, agent.face} />{/snippet}
  </Dock>
{:else if phone.current && !guest}
  <div class="alone"><TabBar {role} {path} {waits} marked={elsewhere} /></div>
{/if}
{#if search.open && SEARCH.page}<SEARCH.page {role} onclose={() => (search.open = false)} />{/if}
{#if provider.now}{#await import("../pages/elsewhere/ElsewhereSheet.svelte") then { default: AtProvider }}<AtProvider {...provider.now} onclose={provider.close} />{/await}{/if}
{#if look.open && LOOK.page}<LOOK.page onclose={() => (look.open = false)} />{/if}

<style>
  .skip {
    position: fixed;
    z-index: 60;
    top: var(--s3);
    left: var(--s3);
    min-height: 40px;
    padding: 0 var(--s4);
    border: 0;
    border-radius: var(--r-pill);
    background: var(--white);
    color: var(--chrome);
    font-size: var(--t-sm);
    font-weight: 600;
    box-shadow: var(--shadow-lg);
  }
  .skip:not(:focus-visible) {
    opacity: 0;
    pointer-events: none;
  }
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
    color: rgba(255, 255, 255, 0.56);
    flex: none;
  }
  .side a {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 36px;
    padding: 4px 12px;
    flex: none;
    border: 0;
    border-radius: var(--r-pill);
    background: transparent;
    color: rgba(255, 255, 255, 0.6);
    font-size: var(--t-body);
    font-weight: 500;
    line-height: 1.25;
    text-align: left;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .side a:hover {
    color: var(--white);
    background: rgba(255, 255, 255, 0.06);
  }
  .side a.on {
    background: rgba(255, 255, 255, 0.12);
    color: var(--white);
  }
  .side .dot.wait {
    background: var(--white);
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
  /* Classes, not style attributes: the CSP refuses static inline styles. */
  .glow .g1 {
    --c: var(--g1);
    --x: -70%;
    --t: 29s;
  }
  .glow .g2 {
    --c: var(--g2);
    --x: 10%;
    --t: 37s;
    --o: 0.9;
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
  /* The page makes room for the conversation beside it, so that it never
     covers what it is about (E-1284); the page lays itself out anew. */
  @media (min-width: 1180px) {
    :global(body:has(.dock.open)) main {
      margin-right: calc(var(--dock-w) + var(--s5));
    }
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
  /* Where an area's tabs need the room, search gives its own: first the keys, then its word. */
  .srch {
    container: srch / inline-size;
    flex: 0 100000 176px;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    min-width: 40px;
    height: 40px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--mute);
    font-size: var(--t-sm);
  }
  .srch .lbl {
    margin-right: auto;
  }
  @container srch (max-width: 128px) {
    .srch .kbd {
      display: none;
    }
  }
  @container srch (max-width: 56px) {
    .srch .lbl {
      display: none;
    }
  }
  .av {
    text-decoration: none;
    width: 40px;
    height: 40px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
    font-size: min(var(--t-sm), 20px);
    font-weight: 600;
    flex: none;
  }
  main {
    min-width: 0;
  }

  /* Beside the sidebar on a tablet the tabs need the room: search is its sign, the area is named in the sidebar.
     In em, since large letters take the room as a narrow window does. */
  @media (max-width: 62.5em) {
    .srch {
      min-width: 0;
      width: 40px;
      padding: 0;
      justify-content: center;
      flex: none;
    }
    .srch .lbl,
    .srch .kbd,
    .tnav .crumb b {
      display: none;
    }
  }

  /* A phone (E-1613): the page is the whole screen, with a strip on top and the bar at the thumb. */
  .strip {
    position: sticky;
    top: 0;
    z-index: 25;
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) 44px;
    align-items: center;
    gap: 8px;
    padding: calc(6px + env(safe-area-inset-top)) 12px 6px;
    transition: background var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  .strip.under {
    background: color-mix(in oklch, var(--bg-page) 86%, transparent);
    -webkit-backdrop-filter: blur(20px) saturate(1.6);
    backdrop-filter: blur(20px) saturate(1.6);
    box-shadow: 0 1px 0 var(--hl);
  }
  .strip > :global(:nth-child(2)) {
    justify-self: center;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .rd {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: var(--shade);
    color: var(--ink);
  }
  .alone {
    position: fixed;
    z-index: 30;
    left: var(--s3);
    right: var(--s3);
    bottom: max(var(--s3), env(safe-area-inset-bottom));
  }
  @media (max-width: 720px) {
    .shell {
      display: block;
      background: var(--bg-page);
    }
    .sheet {
      border-radius: 0;
    }
    /* The last of a page ends above the bar, and so does what the keyboard comes to. */
    main {
      padding-bottom: calc(64px + var(--s3) + var(--s6) + env(safe-area-inset-bottom));
    }
    :global(html) {
      scroll-padding: 64px 0 calc(64px + 2 * var(--s3) + env(safe-area-inset-bottom));
    }
  }
  :global(:root[data-lv]) .ptabs {
    background: var(--shade);
  }
  .tnav {
    flex: 0 1 auto;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
</style>