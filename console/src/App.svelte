<script lang="ts">
  // The console: login, then the shell (cell, tabs, account) with the view
  // the path picks.
  import { onMount } from "svelte";
  import { finishSignIn, signIn, signOut, token } from "./lib/api/auth";
  import { api, must, setCaller, type Caller } from "./lib/api/client";
  import type { components } from "./lib/api/schema";
  import { newest, STALE } from "./lib/newest";
  import { needsYou } from "./lib/rights";
  import { route } from "./lib/route";
  import { tone } from "./lib/tone.svelte";
  import Avatar from "./lib/ui/Avatar.svelte";
  import Button from "./lib/ui/Button.svelte";
  import Icon from "./lib/ui/Icon.svelte";
  import type { IconName } from "./lib/ui/icons";
  import Notice from "./lib/ui/Notice.svelte";
  import Agents from "./views/Agents.svelte";
  import Audit from "./views/Audit.svelte";
  import Boundary from "./views/Boundary.svelte";
  import AppMap from "./views/AppMap.svelte";
  import Apps from "./views/Apps.svelte";
  import Catalog from "./views/Catalog.svelte";
  import DeployPage from "./views/DeployPage.svelte";
  import Assistant from "./views/Assistant.svelte";
  import Guide from "./views/Guide.svelte";
  import RemoteAgents from "./views/RemoteAgents.svelte";
  import MCPServers from "./views/MCPServers.svelte";
  import Backups from "./views/Backups.svelte";
  import Changes from "./views/Changes.svelte";
  import Home from "./views/Home.svelte";
  import Knowledge from "./views/Knowledge.svelte";
  import MyOwnApps from "./views/MyOwnApps.svelte";
  import Machines from "./views/Machines.svelte";
  import Malware from "./views/Malware.svelte";
  import Organization from "./views/Organization.svelte";
  import { adoptZone } from "./views/UpdateWindow.svelte";

  const cell = location.hostname.replace(/^console\./, "");

  let screen = $state<{ kind: "loading" } | { kind: "error"; message: string } | { kind: "ready"; me: Caller }>({ kind: "loading" });
  let path = $state(location.pathname);
  // The first part of the path picks the view; the rest is the view's (for
  // example /apps/<name> opens that app).
  let section = $derived(route(path).section);
  let rest = $derived(route(path).rest);
  const role = $derived(screen.kind === "ready" ? screen.me.role : "none");
  const admin = $derived(role === "admin");
  // What each role is, in its own words, and what it does not see.
  const roles: Record<string, { is: string; not: string }> = {
    admin: { is: "Admin, runs the cell", not: "" },
    manager: {
      is: "Manager, decides for their departments",
      not: "You see the state of the cell and decide on updates, restarts and restores of apps open only to your departments. Everything else waits for an admin (cell-admins).",
    },
    auditor: {
      is: "Auditor, reads the cell and its record",
      not: "You see the state of the cell, the audit log and what gets in and leaves, and change nothing. Agents and what runs inside the apps are for admins (cell-admins).",
    },
    viewer: {
      is: "Viewer, reads the cell",
      not: "You see the state of the cell: apps, changes, backups and machines. People, agents and what runs inside the apps are for admins (cell-admins), as are all changes.",
    },
  };
  // People without a role run nothing; they share knowledge (E-147).
  const runs = $derived(role in roles);

  // Counts on the tabs, from the same API the views read.
  let counts = $state<{ apps?: number; machines?: number; waiting?: number; working?: number; asking?: number }>({});
  const guard = newest();
  async function count() {
    try {
      const answer = await guard(
        Promise.all([api.GET("/v0/apps"), api.GET("/v0/nodes"), api.GET("/v0/changes"), admin ? api.GET("/v0/tasks") : null, admin ? api.GET("/v0/requests", { params: { query: { waits: "true" } } }) : null]),
      );
      if (answer === STALE) return;
      const [a, n, c, t, r] = answer;
      counts = {
        apps: must(a).length,
        machines: must(n).length,
        waiting: must(c).filter((x) => x.phase === "WaitingForApproval").length + (r?.data?.length ?? 0),
        working: t ? must(t).filter((x) => x.phase === "Pending" || x.phase === "Running").length : undefined,
        asking: t ? must(t).filter((x) => x.phase === "WaitingForInput" || needsYou(x)).length : undefined,
      };
    } catch {
      counts = {}; // the view on screen says what broke; the tabs just lose their numbers
    }
  }
  $effect(() => {
    if (screen.kind !== "ready" || !runs) return;
    void path; // a move to another view counts again
    count();
    const t = setInterval(count, 30000);
    return () => clearInterval(t);
  });

  // The cell takes the first admin's time zone without asking (E-416).
  $effect(() => {
    if (screen.kind === "ready" && admin) adoptZone();
  });

  // Where the plan of a hosted cell is managed (E-473); a cell nobody hosts
  // for its company has none and shows nothing of it.
  let hosting = $state<{ plan?: components["schemas"]["Hosting"]["plan"]; failed?: string }>({});
  $effect(() => {
    if (screen.kind !== "ready" || !(admin || role === "auditor")) return;
    (async () => {
      try {
        hosting = { plan: must(await api.GET("/v0/hosting")).plan };
      } catch (e) {
        hosting = { failed: e instanceof Error ? e.message : String(e) };
      }
    })();
  });

  type Tab = { href: string; label: string; icon: IconName; count?: number; live?: boolean };
  const knowledge: Tab = { href: "/knowledge", label: "Knowledge", icon: "draft" };
  const tabs = $derived<Tab[]>(!runs ? [knowledge] : [
    { href: "/", label: "Overview", icon: "overview" },
    { href: "/apps", label: "Apps", icon: "apps", count: counts.apps },
    { href: "/machines", label: "Machines", icon: "server", count: counts.machines },
    { href: "/backups", label: "Backups", icon: "backups" },
    { href: "/changes", label: "Changes", icon: "changes", count: counts.waiting || undefined },
    knowledge,
    // Viewers read the state of the cell only (E-63): no agents, no people.
    ...(admin ? [{ href: "/agents", label: "Agents", icon: "agents", count: (counts.working ?? 0) + (counts.asking ?? 0) || undefined, live: !!counts.working } as Tab] : []),
  ]);

  // Leaving for the identity can fail (no login description, no network):
  // then the console says so instead of staying as it was.
  function leave(go: () => Promise<unknown>) {
    go().catch((e: unknown) => (screen = { kind: "error", message: e instanceof Error ? e.message : String(e) }));
  }

  // Addresses of earlier consoles lead to where their content lives now.
  const moved = (p: string) => p.replace(/^\/(approvals|history)(?=\/|$)/, "/changes");
  function navigate(href: string) {
    // A find opens and closes over its page, which stays where it is.
    const stays = section === "/malware" && route(href).section === "/malware";
    history.pushState(null, "", moved(href));
    path = location.pathname;
    menu = false;
    if (!stays) scrollTo(0, 0);
  }

  let menu = $state(false);
  let remote = $state(false);
  let outsideTools = $state(false);
  onMount(() => {
    if (moved(location.pathname) !== location.pathname) history.replaceState(null, "", moved(location.pathname));
    path = location.pathname;
    addEventListener("popstate", () => (path = moved(location.pathname)));
    // Links inside the console stay in the page instead of loading it again.
    addEventListener("click", (e) => {
      const a = e.target instanceof Element ? e.target.closest("a") : null;
      if (!a || e.defaultPrevented || a.target || a.hasAttribute("download") || a.origin !== location.origin) return;
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
      // A link to a section of this page: the browser scrolls to it.
      if (a.hash && a.pathname === location.pathname && a.search === location.search) return;
      e.preventDefault();
      navigate(a.pathname + a.hash);
    });
    addEventListener("keydown", (e) => e.key === "Escape" && (menu = false));
    (async () => {
      try {
        await finishSignIn();
        path = location.pathname; // the login came back to the page it left
        if (!token()) await signIn();
        const me = must(await api.GET("/v0/whoami"));
        setCaller(me);
        screen = { kind: "ready", me };
      } catch (e) {
        screen = { kind: "error", message: e instanceof Error ? e.message : String(e) };
      }
    })();
  });

  // Pages for everyone, a person without a role too: the guide, their own
  // assistant and their own apps.
  const own = $derived(section === "/guide" || section === "/assistant" || section === "/own");
  // A deploy, the catalog and the map belong to the apps.
  const current = (href: string) => (!runs && !own) || (href === "/" ? section === "/" : section === href || (href === "/apps" && (["/deploys", "/catalog", "/map", "/malware"].includes(section))));

  // On a phone the tabs scroll: the one you are on stays in sight.
  let track = $state<HTMLElement>();
  $effect(() => {
    void section;
    track?.querySelector(".on")?.scrollIntoView({ block: "nearest", inline: "nearest" });
  });
</script>

<svelte:document onclick={() => (menu = false)} />

{#if screen.kind === "loading"}
  <Notice title="Signing you in" />
{:else if screen.kind === "error"}
  <Notice title="Something went wrong">
    <p>{screen.message}</p>
    <Button onclick={() => leave(signIn)}>Sign in again</Button>
  </Notice>
{:else}
  {@const me = screen.me}
  <header class="bar">
    <div class="in">
      <a class="cell" href="/" aria-label="{cell}, overview"><span class="dot pulse-ok" aria-hidden="true"></span>{cell}</a>
      <nav aria-label="Main">
        <div class="track" bind:this={track}>
          {#each tabs as t (t.href)}
            <a href={t.href} class:on={current(t.href)} aria-current={current(t.href) ? "page" : undefined}>
              <Icon name={t.icon} /><span class="label">{t.label}</span>{#if t.live}<span class="live pulse" aria-hidden="true"></span>{/if}{#if t.count !== undefined}<span class="n" aria-hidden="true">{t.count}</span>{/if}
            </a>
          {/each}
        </div>
      </nav>
      <a class="guide" class:on={section === "/guide"} href="/guide" aria-label="Guide" title="Guide: how to run the cell"><Icon name="book" /><span class="label">Guide</span></a>
      <div class="me">
        <button class="avatar" aria-label="Account of {me.username}" aria-expanded={menu} onclick={(e) => { e.stopPropagation(); menu = !menu; }}>
          <Avatar name={me.username} />
        </button>
        {#if menu}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="menu" onclick={(e) => e.stopPropagation()}>
            <p class="who"><strong>{me.username}</strong><span>{roles[role]?.is ?? "Shares knowledge with the cell"}</span></p>
            {#if admin || role === "auditor"}<a href="/organization"><Icon name="users" />Organization</a>{/if}
            {#if admin || role === "auditor"}<a href="/audit"><Icon name="logs" />Audit log</a>{/if}
            {#if admin || role === "auditor"}<a href="/in-and-out"><Icon name="shield" />In and out</a>{/if}
            {#if hosting.plan && admin}
              <a class="plan" href={hosting.plan.url} target="_blank" rel="noopener noreferrer" onclick={() => (menu = false)}>
                <Icon name="external" /><span>Plan and bills<small>opens {new URL(hosting.plan.url).host}</small></span>
              </a>
            {/if}
            <a href="/assistant"><Icon name="spark" />Your assistant</a>
            <a href="/own"><Icon name="apps" />Your own apps</a>
            {#if admin}<button onclick={() => { remote = true; menu = false; }}><Icon name="globe" />Outside agents</button>{/if}
            {#if admin}<button onclick={() => { outsideTools = true; menu = false; }}><Icon name="wrench" />Outside tools</button>{/if}
            <button onclick={() => tone.toggle()}><Icon name={tone.current === "night" ? "sun" : "moon"} />{tone.current === "night" ? "Paper tone" : "Night tone"}</button>
            <button onclick={() => leave(signOut)}><Icon name="out" />Sign out</button>
          </div>
        {/if}
      </div>
    </div>
  </header>
  <main class="page" class:wide={!rest || section === "/malware"} class:docs={section === "/guide"}>
    {#if runs && !admin && section !== "/knowledge" && !own}
      <p class="readonly" role="status"><Icon name="eye" size={14} />{roles[role]?.not}</p>
    {/if}
    {#if section === "/guide"}
      <Guide open={rest} {admin} onnavigate={navigate} />
    {:else if section === "/assistant"}
      <Assistant {cell} {admin} />
    {:else if section === "/own"}
      <MyOwnApps />
    {:else if !runs || section === "/knowledge"}
      <Knowledge {me} seesApps={runs} open={section === "/knowledge" ? rest : undefined} onnavigate={navigate} />
    {:else if section === "/apps"}
      <Apps open={rest} {admin} me={me.username} onnavigate={navigate} />
    {:else if section === "/catalog" && admin}
      <Catalog {cell} />
    {:else if section === "/map" && admin}
      <AppMap onnavigate={navigate} />
    {:else if section === "/malware" && admin}
      <Malware open={rest} onnavigate={navigate} />
    {:else if section === "/deploys" && admin && rest}
      {#key rest}<DeployPage name={rest} me={me.username} onnavigate={navigate} />{/key}
    {:else if section === "/changes"}
      <Changes open={rest} {admin} />
    {:else if section === "/organization" && (admin || role === "auditor")}
      <Organization open={rest} {admin} {hosting} onnavigate={navigate} />
    {:else if section === "/audit" && (admin || role === "auditor")}
      <Audit />
    {:else if section === "/in-and-out" && (admin || role === "auditor")}
      <Boundary {admin} onnavigate={navigate} />
    {:else if section === "/agents" && admin}
      <Agents open={rest} {admin} />
    {:else if section === "/machines"}
      <Machines {cell} {admin} />
    {:else if section === "/backups"}
      <Backups {admin} />
    {:else}
      <Home {admin} {cell} />
    {/if}
  </main>
  {#if remote}<RemoteAgents onclose={() => (remote = false)} />{/if}
  {#if outsideTools}<MCPServers onclose={() => (outsideTools = false)} />{/if}
{/if}

<style>
  /* The bar stays while the page scrolls under it; the line below it shows
     only once something is under it. */
  .bar {
    position: sticky;
    top: 0;
    z-index: 10;
    background: color-mix(in srgb, var(--color-bg) 82%, transparent);
    backdrop-filter: blur(14px) saturate(1.5);
  }
  @supports (animation-timeline: scroll()) {
    .bar {
      animation: edge linear both;
      animation-timeline: scroll(root);
      animation-range: 0 40px;
    }
    @keyframes edge {
      to {
        box-shadow: 0 1px 0 var(--color-line);
      }
    }
  }
  .in {
    max-width: var(--size-page);
    margin: 0 auto;
    padding: 0 32px;
    height: 64px;
    display: flex;
    align-items: center;
    gap: 24px;
  }
  .cell {
    flex: none;
    display: flex;
    align-items: center;
    gap: 9px;
    height: 34px;
    padding: 0 8px;
    border-radius: var(--radius-control);
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  .cell:hover {
    background: var(--color-hover);
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--color-ok);
  }
  nav {
    display: flex;
    flex: 1;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .track {
    display: inline-flex;
    gap: 2px;
    padding: 3px;
    border-radius: var(--radius-tile);
    background: var(--color-track);
  }
  .track a {
    height: 30px;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 0 12px 0 10px;
    border-radius: 9px;
    color: var(--color-text);
    font-weight: 500;
    white-space: nowrap;
  }
  .track a :global(svg) {
    opacity: 0.75;
  }
  .track a:hover {
    color: var(--color-ink);
  }
  .track a.on {
    background: var(--color-surface);
    box-shadow: var(--shadow-tab);
    color: var(--color-ink);
  }
  .track a.on :global(svg) {
    opacity: 1;
  }
  .n {
    font-size: 12px;
    font-weight: 400;
    color: var(--color-muted);
  }
  .live {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--color-agent);
  }
  .guide {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    height: 34px;
    padding: 0 10px;
    border-radius: var(--radius-control);
    color: var(--color-text);
    font-weight: 500;
  }
  .guide:hover,
  .guide.on {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .me {
    position: relative;
    flex: none;
  }
  .avatar {
    display: block;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
  }
  .menu {
    position: absolute;
    z-index: 20;
    right: 0;
    top: 42px;
    width: 240px;
    display: grid;
    padding: 6px;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    box-shadow: var(--shadow-menu);
  }
  .who {
    display: grid;
    margin: 0 0 4px;
    padding: 8px 10px 10px;
    border-bottom: 1px solid var(--color-hairline);
  }
  .who span {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .menu a,
  .menu button {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 36px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    text-align: left;
  }
  .menu .plan {
    height: auto;
    padding: 7px 10px;
  }
  .plan span {
    display: grid;
    min-width: 0;
  }
  .plan small {
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: 12px;
    color: var(--color-muted);
  }
  .menu a:hover,
  .menu button:hover {
    background: var(--color-hover);
  }
  .page {
    max-width: var(--size-page);
    margin: 0 auto;
    padding: 32px 32px 64px;
  }
  .page.wide {
    padding-top: 52px;
  }
  /* The guide: a menu, the page and its parts side by side. */
  .page.docs {
    max-width: 1320px;
    padding-top: 40px;
  }
  .readonly {
    display: flex;
    align-items: center;
    gap: 9px;
    margin: -20px 0 32px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  @media (max-width: 720px) {
    .in,
    .page {
      padding-left: 16px;
      padding-right: 16px;
    }
    .in {
      gap: 12px;
    }
    .cell {
      display: none;
    }
    /* Tabs you are not on show their icon; the name stays for screen readers. */
    .track a:not(.on) {
      position: relative;
      padding: 0 9px;
    }
    .guide .label,
    .track a:not(.on) .label {
      position: absolute;
      width: 1px;
      height: 1px;
      overflow: hidden;
      clip-path: inset(50%);
    }
  }
</style>
