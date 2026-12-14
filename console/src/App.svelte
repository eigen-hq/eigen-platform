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
  import Icon from "./ds/Icon.svelte";
  import Mascot from "./ds/Mascot.svelte";
  import { isDown } from "./lib/home";
  import Shell from "./shell/Shell.svelte";
  import type { Role } from "./shell/nav";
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
  import Start from "./pages/Start.svelte";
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

  // Where the cell stands, for the light behind the headline and the dots
  // in the sidebar: red when someone is needed, the agent's gradient while
  // it works, calm otherwise. From the same API the pages read.
  let standing = $state<{ waiting: number; working: number; down: number }>({ waiting: 0, working: 0, down: 0 });
  const guard = newest();
  async function count() {
    try {
      const answer = await guard(
        Promise.all([api.GET("/v0/apps"), api.GET("/v0/changes"), admin ? api.GET("/v0/tasks") : null, admin ? api.GET("/v0/requests", { params: { query: { waits: "true" } } }) : null]),
      );
      if (answer === STALE) return;
      const [a, c, t, r] = answer;
      standing = {
        down: must(a).filter(isDown).length,
        waiting: must(c).filter((x) => x.phase === "WaitingForApproval").length + (r?.data?.length ?? 0) + (t ? must(t).filter((x) => x.phase === "WaitingForInput" || needsYou(x)).length : 0),
        working: t ? must(t).filter((x) => x.phase === "Pending" || x.phase === "Running").length : 0,
      };
    } catch (e) {
      console.error("the cell's standing did not load", e); // each page says what broke; the frame just stays calm
    }
  }
  $effect(() => {
    if (screen.kind !== "ready" || !runs) return;
    void path; // a move to another view counts again
    count();
    const t = setInterval(count, 30000);
    return () => clearInterval(t);
  });
  const mood = $derived(standing.waiting || standing.down ? "bad" : standing.working ? "warn" : "ok");
  const dots = $derived<Record<string, "warn" | "bad" | undefined>>({ "/apps": standing.down ? "bad" : undefined });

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
    if (!stays) scrollTo(0, 0);
  }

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
</script>

{#if screen.kind === "loading"}
  <div class="notice" role="status"><Mascot mood="hello" size={48} /><p>Signing you in …</p></div>
{:else if screen.kind === "error"}
  <div class="notice" role="alert">
    <Mascot mood="worry" size={48} />
    <h1>I could not open the console.</h1>
    <p>{screen.message}</p>
    <button class="b p" onclick={() => leave(signIn)}>Sign in again</button>
  </div>
{:else}
  {@const me = screen.me}
  <Shell
    role={role as Role}
    username={me.username}
    roleLine={roles[role]?.is ?? "Shares knowledge with the cell"}
    {path}
    {mood}
    {dots}
    plan={hosting.plan?.url}
    onsignout={() => leave(signOut)}
    onremote={() => (remote = true)}
    ontools={() => (outsideTools = true)}
  >
    {#if section === "/" && runs}
      <Start {admin} {cell} {role} onnavigate={navigate} />
      {#if !admin}<p class="readonly start" role="status"><Icon name="eye" size={14} />{roles[role]?.not}</p>{/if}
    {:else}
      <div class="legacy" class:docs={section === "/guide"}>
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
          <div class="notice"><Mascot mood="worry" size={48} /><h1>Nothing lives here.</h1><p>This address leads nowhere I know. <a class="lk" href="/">Back to the start</a></p></div>
        {/if}
      </div>
    {/if}
  </Shell>
  {#if remote}<RemoteAgents onclose={() => (remote = false)} />{/if}
  {#if outsideTools}<MCPServers onclose={() => (outsideTools = false)} />{/if}
{/if}

<style>
  /* The pages not yet rebuilt sit on the sheet at their old width. */
  .legacy {
    max-width: var(--size-page);
    padding: 40px var(--pad) 120px;
  }
  .legacy.docs {
    max-width: 1320px;
  }
  .readonly.start {
    margin: 0 var(--pad);
    padding-bottom: 96px;
  }
  .readonly {
    display: flex;
    align-items: center;
    gap: 9px;
    margin: 0 0 24px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .notice {
    min-height: 70vh;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 12px;
    padding: 32px;
    text-align: center;
  }
  .notice h1 {
    margin: 8px 0 0;
    font-size: var(--t-title);
    font-weight: var(--fw-h);
    letter-spacing: var(--tr-t);
  }
  .notice p {
    margin: 0;
    max-width: 52ch;
    color: var(--mute);
  }
  @media (max-width: 720px) {
    .legacy {
      padding: 24px var(--s4) 120px;
    }
  }
</style>
