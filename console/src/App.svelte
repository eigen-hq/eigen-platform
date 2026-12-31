<script lang="ts">
  // The console: login, then the shell (cell, tabs, account) with the view
  // the path picks.
  import { onMount, tick } from "svelte";
  import { asked, change, confirmed, finishSignIn, fullName, handsOver, lasts, linkAgain, signIn, signOut, SomebodyElse } from "./lib/api/auth";
  import { api, ApiError, isEnded, must, noAnswer, onEnded, onWho, setCaller, type Caller } from "./lib/api/client";
  import type { components } from "./lib/api/schema";
  import { say, turned } from "@cell/ui/keyboard";
  import { onAway } from "./lib/api/starts";
  import { newest, STALE } from "@cell/ui/newest";
  import { speak } from "./lib/languages";
  import { route } from "./lib/route";
  import { frames, teach } from "./lib/api/memory";
  import { READS } from "./lib/api/reads";
  import { ready, warm } from "./lib/visit";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { isDown } from "./lib/home";
  import { draw } from "./lib/logos";
  import { turn } from "./ds/alive";
  import { arrived, leaves, OVER, returned, stepped, went } from "./ds/back";
  import Shell from "./shell/Shell.svelte";
  import Page from "./shell/Page.svelte";
  import { Code, TALK } from "./shell/code.svelte";
  import { ONE_APP } from "./pages/apps/one";
  import { inbox } from "./shell/inbox.svelte";
  import { moment } from "./shell/moment.svelte";
  import { provider } from "./shell/provider.svelte";
  import { setup } from "./shell/setup.svelte";
  import Starting from "./shell/Starting.svelte";
  import All from "./shell/All.svelte";
  import Again from "./shell/Again.svelte";
  import { again } from "./shell/again.svelte.ts";
  import { asks, opens, whose, type Role } from "./shell/nav";
  import { ask } from "./shell/ask.svelte";
  import type { Dot } from "./shell/dots.svelte";
  import { settle } from "./lib/appcolor.svelte";
  import { logoKeys, mark } from "./lib/logos";
  import { sees } from "./lib/seen";
  import type { Component } from "svelte";
  import type { PageProps } from "./pages/page";
  import { adoptZone } from "./lib/adoptzone";

  let waiting = $state({ mail: 0, signin: 0, update: 0 });
  onAway((on, what) => (waiting[what] += on ? 1 : -1));
  onWho(again.ask);

  const cell = location.hostname.replace(/^console\./, "");

  let screen = $state<{ kind: "loading" } | { kind: "new"; token: string; /** By an invitation, not the link of a new cell. */ invited?: true } | { kind: "handed"; /** The page that opened this window has the sign-in. */ waited: boolean } | { kind: "error"; /** What happened, where the console itself is fine. */ title?: string; message: string; /** Another account is signed in here: it goes out first. */ out?: boolean; /** Nothing answered: the console looks again by itself. */ away?: boolean } | { kind: "ready"; me: Caller }>({ kind: "loading" });
  let path = $state(location.pathname);
  $effect(() => void (path !== "/" && sees(path)));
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
      not: "You see the state of the cell and decide on updates, restarts and restores of apps open only to your departments. Everything else waits for an admin.",
    },
    auditor: {
      is: "Auditor, reads the cell and its record",
      not: "You see the state of the cell, the audit log and what gets in and leaves, and change nothing. Agents and what runs inside the apps are for admins.",
    },
    viewer: {
      is: "Viewer, reads the cell",
      not: "You see the state of the cell: apps, changes, backups and machines. People, agents and what runs inside the apps are for admins, as are all changes.",
    },
  };
  // People without a role run nothing; they share knowledge (E-147).
  const runs = $derived(role in roles);
  // Someone from outside (E-939) has their apps and their settings here, nothing else.
  const guest = $derived(screen.kind === "ready" && !!screen.me.outside);

  // Where the cell stands, for the light behind the headline and the dots
  // in the sidebar: red when someone is needed, the agent's gradient while
  // it works, calm otherwise. From the same API the pages read.
  let standing = $state<{ working: number; down: number }>({ working: 0, down: 0 });
  // The dot of each area (E-561, E-1798): what the same reads say about it,
  // the same on every page.
  let early = $state<Record<string, Dot>>({});
  const guard = newest();
  // The person's own tasks that run: one that ends while they are elsewhere
  // in the console is said by the agent in the corner.
  let mine = new Set<string>();
  function tell(tasks: components["schemas"]["Task"][], who: string) {
    const own = tasks.filter((x) => x.requester.kind === "Human" && x.requester.name === who && !x.parent);
    for (const x of own) {
      const href = `/agents/${encodeURIComponent(x.name)}`;
      if (!mine.has(x.name) || x.phase === "Pending" || x.phase === "Running" || location.pathname === href) continue;
      if (x.phase === "Succeeded") moment.show("happy", "I have your answer.", undefined, x.name);
      else if (x.phase === "WaitingForInput") moment.show("ask", "I have a question for you.", undefined, x.name);
      else if (!x.stopped) moment.show("sorry", "That did not work. See what I tried.", undefined, x.name);
    }
    mine = new Set(own.filter((x) => x.phase === "Pending" || x.phase === "Running").map((x) => x.name));
  }
  async function count() {
    try {
      const talks = asks(role as Role) ? api.GET("/v0/tasks") : null;
      if (!runs) return void (talks && screen.kind === "ready" && tell(must(await talks), screen.me.username));
      const answer = await guard(Promise.all([api.GET("/v0/apps"), talks, api.GET("/v0/health"), inbox.load(), api.GET("/v0/backup-gaps")]));
      if (answer === STALE) return;
      const [a, t, h, , g] = answer;
      const tasks = t ? must(t) : [];
      if (screen.kind === "ready") tell(tasks, screen.me.username);
      // The cell's own work: a question somebody asks for themselves is none of it (E-892).
      const busy = (admin ? tasks : []).filter((x) => (x.phase === "Pending" && !x.waits) || x.phase === "Running");
      const apps = must(a);
      settle(apps.filter((x) => !mark(logoKeys(x))));
      const down = apps.filter(isDown).length;
      standing = { down, working: busy.length };
      const waits = (...kinds: string[]) => inbox.items.some((i) => kinds.includes(i.kind));
      // The health findings by area: an agent on it is its gradient, a machine or app that is down is red, any other failure waits for somebody.
      const RANK: Dot[] = [undefined, "warn", "wait", "bad"];
      const worst = (a: Dot, b: Dot) => (RANK.indexOf(a) >= RANK.indexOf(b) ? a : b);
      const next: Record<string, Dot> = {
        "/apps": down ? "bad" : busy.some((x) => x.app) ? "warn" : undefined,
        "/ai": waits("question", "proposal", "right", "todo", "budget", "ai") ? "wait" : busy.length ? "warn" : undefined,
        "/team": waits("request") ? "wait" : undefined,
        "/backups": g.data?.some((x) => (x.state === "failed" || x.state === "none") && !x.running) ? "wait" : undefined,
        "/security": waits("alert", "attack", "breach") ? "bad" : undefined,
        "/addresses": waits("hold") ? "wait" : waits("pause") ? "warn" : undefined,
      };
      for (const f of h.response.ok ? (h.data?.findings ?? []) : []) {
        const area = f.id.startsWith("backup") ? "/backups" : /^(disk|volumes|capacity|storage|machine|runtime)/.test(f.id) ? "/storage" : f.layer === "app" ? "/apps" : "";
        if (area) next[area] = worst(next[area], f.task ? "warn" : f.severity === "fail" ? (f.layer === "app" || /^(machine|runtime)/.test(f.id) ? "bad" : "wait") : undefined);
      }
      early = next;
    } catch (e) {
      console.error("the cell's standing did not load", e); // each page says what broke; the frame just stays calm
    }
  }
  $effect(() => {
    if (screen.kind !== "ready" || guest || (!runs && !asks(role as Role))) return;
    void path; // a move to another view counts again
    count();
    const t = setInterval(() => document.hidden || count(), 30000);
    return () => clearInterval(t);
  });
  const mood = $derived(standing.down || inbox.items.some((i) => ["alert", "attack", "breach"].includes(i.kind)) ? "bad" : standing.working ? "warn" : "ok");
  const dots = $derived(early);

  // What a page needs is asked before it opens (E-584): when a person points
  // at its link, and for the pages they use while nothing else happens.
  $effect(() => {
    if (screen.kind !== "ready" || !runs) return;
    let soon: ReturnType<typeof setTimeout> | undefined;
    const to = (e: Event) => {
      const a = e.target instanceof Element ? e.target.closest("a") : null;
      clearTimeout(soon);
      if (!a || a.origin !== location.origin || a.pathname === location.pathname) return;
      const at = a.pathname;
      soon = setTimeout(() => (bring(at), ready(at)), e.type === "pointerover" ? 70 : 0);
    };
    const on = ["pointerover", "pointerdown", "focusin"];
    for (const x of on) addEventListener(x, to, { passive: true });
    if (admin) teach(READS); // recorded as an admin: others learn theirs as they go
    const idle = setTimeout(async () => {
      warm();
      await TALK.bring();
      for (const [at, p] of Object.entries(PAGES)) if (opens(at, role as Role)) await Promise.all([p.page.bring(), p.one?.bring()]);
      for (const at in OTHERS) if (at !== "/welcome") await bring(at);
      await draw();
      for (const x of await Promise.all([import("./ds/viz/solid"), import("./ds/viz/stamps")])) x.warm();
    }, 5000);
    return () => {
      for (const x of on) removeEventListener(x, to);
      clearTimeout(soon);
      clearTimeout(idle);
    };
  });

  // The link of a mail to a conversation (E-892): who has no page of the
  // agents goes on with it in the corner of their start.
  $effect(() => {
    if (screen.kind !== "ready" || admin || guest || section !== "/agents" || !asks(role as Role)) return;
    if (rest) ask.resume(rest);
    history.replaceState(null, "", "/");
    path = "/";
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

  // Leaving for the identity can fail (no login description, no network):
  // then the console says so instead of staying as it was.
  function broke(x: unknown) {
    const e = noAnswer(x);
    if (isEnded(e)) {
      const { error, detail, next } = e.problem;
      return void (screen = { kind: "error", title: `${error}.`, message: [detail, next?.[0]?.text].filter(Boolean).join(" ") });
    }
    if (e instanceof SomebodyElse) return void (screen = { kind: "error", title: "Somebody else is signed in here.", message: e.message, out: true });
    screen = { kind: "error", message: e.message.split(" Details: ")[0]!, away: e instanceof ApiError && e.problem.code === "unavailable" };
  }
  onEnded(broke);
  $effect(() => {
    if (screen.kind !== "error" || !screen.away) return;
    const t = setInterval(() => fetch("/v0/login").then((r) => r.ok && location.reload(), () => {}), 10_000); // not there yet: again in ten seconds
    return () => clearInterval(t);
  });
  function leave(go: () => Promise<unknown>) {
    go().catch(broke);
  }

  // Addresses of earlier consoles lead to where their content lives now.
  const moved = (p: string) => p.replace(/^\/(approvals|history)(?=\/|$)/, "/changes").replace(/^\/organization(?=\/|$)/, "/team");
  let click = 0;
  // The page's code first, so the old page gives way to the new one and not
  // to a wait; after a moment it goes ahead and shows that it waits.
  const soon = (to: string) => Promise.race([bring(to), new Promise((r) => setTimeout(r, 300))]);
  async function go(to: string, show: () => void, from?: Element) {
    const mine = ++click;
    await soon(to);
    if (mine !== click) return false;
    turn(() => {
      show();
      void tick().then(() => turned()); // its name is said, and the keyboard goes on there
    }, from);
    return true;
  }
  function navigate(href: string, from?: Element) {
    const to = moved(href);
    // An item that opens and closes over its page: the page stays where it is.
    const stays = OVER.includes(section) && route(to).section === section;
    const show = () => {
      if (stays && returned(to)) return void (path = to);
      went(to, stays && route(to).rest && path === section ? path : undefined);
      path = location.pathname;
      if (!stays) scrollTo(0, 0);
    };
    if (stays || to.replace(/#.*/, "") === path) {
      click++; // whatever was on its way to another page is called off
      show();
    } else {
      leaves();
      void go(to, () => (show(), arrived()), from).then((went) => went || arrived());
    }
  }

  onMount(() => {
    if (moved(location.pathname) !== location.pathname) history.replaceState(null, "", moved(location.pathname));
    path = location.pathname;
    addEventListener("popstate", () => stepped(path) || go(location.pathname, () => (path = moved(location.pathname))));
    // Links inside the console stay in the page instead of loading it again.
    addEventListener("click", (e) => {
      const a = e.target instanceof Element ? e.target.closest("a") : null;
      if (!a || e.defaultPrevented || a.target || a.hasAttribute("download") || a.origin !== location.origin) return;
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
      // A link to a section of this page: the browser scrolls to it.
      if (a.hash && a.pathname === location.pathname && a.search === location.search) return;
      // What an address asks for behind its "?", such as a new password (E-933), is read as the page loads.
      if (a.search) return;
      e.preventDefault();
      navigate(a.pathname + a.hash, a);
    });
    // The small window of somebody who signed in once more (E-1142).
    if (handsOver((waited) => (screen = { kind: "handed", waited }))) return;
    // The link of a new cell (E-681) or of an invitation (E-1132): nobody can sign in yet.
    if (path === "/welcome" || path === "/invite") {
      screen = { kind: "new", token: location.hash.slice(1), ...(path === "/invite" ? { invited: true } : {}) };
      return;
    }
    (async () => {
      try {
        await finishSignIn();
        path = location.pathname; // the login came back to the page it left
        const link = linkAgain();
        if (link) return location.replace(link);
        // A link of the agent's: straight to the new password or phone (E-933).
        const own = asked();
        if (own) await change(own);
        if (!lasts()) await signIn();
        const [who] = await Promise.all([api.GET("/v0/whoami"), soon(path)]);
        const me = must(who);
        if (me.language) await speak(me.language);
        // Who looks after nothing here begins at the start page (E-981); the
        // pages of their own stay where links lead to them.
        if (me.role === "none" && path === "/" && location.hostname.startsWith("console.")) return location.replace(`https://start.${cell}/`);
        setCaller(me);
        // The next visit asks for them before this code is here.
        frames(me.role in roles ? ["/v0/apps", "/v0/health", "/v0/inbox", ...(me.role === "admin" ? ["/v0/tasks", "/v0/setup", "/v0/learning"] : []), ...(["admin", "auditor"].includes(me.role) ? ["/v0/hosting"] : [])] : []);
        // A new cell opens with its setup (E-652); one in use does not wait for the answer.
        if (me.role === "admin") {
          const isNew = setup.load().catch((e: unknown) => console.error("the setup did not load", e)); // Start stands in for it
          if (!setup.used) await isNew;
        }
        screen = { kind: "ready", me };
        if (confirmed()) moment.show("happy", "Thanks, it is you. Now do it once more.");
      } catch (e) {
        broke(e);
      }
    })();
  });

  // Pages for everyone, a person without a role too: the guide, their own
  // assistant, their own apps, their own computers and what they finish for an AI.
  const own = $derived(section === "/guide" || section === "/assistant" || section === "/own" || section === "/devices" || section === "/finish");

  // The area pages (E-552), by their section; who may open each stands in
  // nav.ts. A page the role may not see leads nowhere, as the sidebar shows.
  // One item's page in it may have code of its own.
  const PAGES: Record<string, { page: Code<Component<PageProps>>; one?: Code }> = {
    "/apps": { page: new Code(() => import("./pages/apps/Apps.svelte")), one: ONE_APP },
    "/catalog": { page: new Code(() => import("./pages/apps/Catalog.svelte")) },
    "/jobs": { page: new Code(() => import("./pages/apps/Jobs.svelte")) },
    "/team": { page: new Code(() => import("./pages/team/Team.svelte")) },
    "/access": { page: new Code(() => import("./pages/team/Access.svelte")) },
    "/backups": { page: new Code(() => import("./pages/backups/Backups.svelte")) },
    "/security": { page: new Code(() => import("./pages/security/Security.svelte")) },
    "/updates": { page: new Code(() => import("./pages/security/Updates.svelte")) },
    "/in-and-out": { page: new Code(() => import("./pages/security/InAndOut.svelte")) },
    "/audit": { page: new Code(() => import("./pages/security/Audit.svelte")) },
    "/evidence": { page: new Code(() => import("./pages/security/Evidence.svelte")) },
    "/privacy": { page: new Code(() => import("./pages/security/Privacy.svelte")) },
    "/storage": { page: new Code(() => import("./pages/storage/Storage.svelte")) },
    "/databases": { page: new Code(() => import("./pages/storage/Databases.svelte")) },
    "/machines": { page: new Code(() => import("./pages/storage/Machines.svelte")) },
    "/addresses": { page: new Code(() => import("./pages/addresses/Addresses.svelte")) },
    "/mail": { page: new Code(() => import("./pages/addresses/Mail.svelte")) },
    "/move": { page: new Code(() => import("./pages/move/Move.svelte")) },
    "/ai": { page: new Code(() => import("./pages/ai/AI.svelte")) },
    "/agents": { page: new Code(() => import("./pages/ai/Agents.svelte")) },
    "/changes": { page: new Code(() => import("./pages/start/Changes.svelte")) },
    "/map": { page: new Code(() => import("./pages/start/Map.svelte")) },
    "/deploys": { page: new Code(() => import("./pages/deploy/Deploy.svelte")) },
    "/malware": { page: new Code(() => import("./pages/malware/Malware.svelte")) },
  };
  // The pages that take something else, or are for everyone.
  const START = new Code(() => import("./pages/Start.svelte"));
  const SETUP = new Code(() => import("./pages/setup/Setup.svelte"));
  const WELCOME = new Code(() => import("./pages/setup/Welcome.svelte"));
  const INVITED = new Code(() => import("./pages/setup/Invited.svelte"));
  const ME = new Code(() => import("./pages/me/Me.svelte"));
  const ASSISTANT = new Code(() => import("./pages/me/Assistant.svelte"));
  const GUIDE = new Code(() => import("./pages/guide/Guide.svelte"));
  const OWN = new Code(() => import("./pages/own/OwnApps.svelte"));
  const DEVICES = new Code(() => import("./pages/team/Devices.svelte"));
  const FINISH = new Code(() => import("./pages/finish/Finish.svelte"));
  const KNOWLEDGE = new Code(() => import("./pages/start/Knowledge.svelte"));
  const MINE = new Code(() => import("./pages/start/Mine.svelte"));
  const OUTSIDE = new Code(() => import("./pages/me/Outside.svelte"));
  const OTHERS: Record<string, Code> = { "/": START, "/setup": SETUP, "/welcome": WELCOME, "/invite": INVITED, "/me": ME, "/assistant": ASSISTANT, "/guide": GUIDE, "/own": OWN, "/devices": DEVICES, "/finish": FINISH, "/knowledge": KNOWLEDGE };
  /** Brings the code of the page at a path; nothing for an address that leads nowhere. */
  const bring = (to: string) => {
    const { section: at, rest } = route(moved(to));
    return Promise.all([(OTHERS[at] ?? PAGES[at]?.page)?.bring(), rest && PAGES[at]?.one?.bring()]);
  };
  bring(location.pathname); // beside the sign-in, not after it

  /** The first setup has the screen to itself, and speaks for itself. */
  const first = $derived(admin && (section === "/setup" || (section === "/" && setup.opens)));
  // Loaded by the browser, the console has its name and its page only a while later: then both are said.
  onMount(() => {
    const t = setInterval(() => {
      const head = document.querySelector("main h1");
      if (screen.kind !== "ready" || (!click && !first && (!head || head.closest("[aria-busy=true]")))) return;
      clearInterval(t);
      if (!click && !first) say(`${document.title}. ${head!.textContent!.trim()}`);
    }, 250);
    return () => clearInterval(t);
  });

  const page = $derived(opens(section, role as Role) ? PAGES[section]?.page : undefined);
</script>

{#if screen.kind === "loading"}
  <div class="notice alone" role="status"><Mascot mood="hello" size={48} /><p>Signing you in …</p></div>
{:else if screen.kind === "new"}
  {@const { token, invited } = screen}
  <Page of={invited ? INVITED : WELCOME}>{#snippet children(P)}<P {cell} {token} />{/snippet}</Page>
{:else if screen.kind === "handed"}
  <div class="notice alone" role="status">
    <Mascot mood="happy" size={48} />
    <h1>You are signed in.</h1>
    {#if screen.waited}<p>Close this window. What you started goes on in the other one.</p>
    {:else}<p>The page you came from is not open any more, and nothing has changed there.</p><a class="b p" href="/">Open the console</a>{/if}
  </div>
{:else if screen.kind === "error"}
  <div class="notice alone" role="alert">
    <Mascot mood="worry" size={48} />
    <h1>{screen.title ?? "I could not open the console."}</h1>
    <p>{screen.message}</p>
    {#if screen.away}
      <p>I keep trying and open it as soon as it answers. If the whole cell is lost, your emergency sheet restores it.</p>
      <button class="b p" onclick={() => location.reload()}>Try again</button>
    {:else if screen.out}<button class="b p" onclick={() => leave(signOut)}>Sign out</button>
    {:else}<button class="b p" onclick={() => leave(() => signIn())}>Sign in again</button>{/if}
  </div>
{:else if first}
  <!-- The first setup has the screen to itself (E-680). -->
  {@const me = screen.me}
  <Page of={SETUP}>{#snippet children(P)}<P {me} onnavigate={navigate} />{/snippet}</Page>
{:else}
  {@const me = screen.me}
  <Shell
    role={role as Role}
    username={me.username}
    roleLine={guest ? "Guest" : (roles[role]?.is ?? "Works with the apps here")}
    {guest}
    {path}
    {mood}
    waits={!!inbox.items.length || !!standing.down}
    {dots}
  >
    {#if !guest && section === "/all"}
      <All role={role as Role} name={fullName() || me.username} roleLine={roles[role]?.is ?? "Works with the apps here"} {dots} />
    {:else if guest && section === "/me"}
      <Page of={OUTSIDE}>{#snippet children(P)}<P {me} onsignout={() => leave(signOut)} />{/snippet}</Page>
    {:else if guest}
      <Page of={MINE}>{#snippet children(P)}<P {role} {admin} {cell} {me} onnavigate={navigate} />{/snippet}</Page>
    {:else if section === "/" && runs}
      <Page of={START}>{#snippet children(P)}<P {admin} {cell} {role} {me} onnavigate={navigate} />{/snippet}</Page>
      {#if !admin}<p class="readonly start" role="status"><Icon name="eye" size={14} />{roles[role]?.not}</p>{/if}
    {:else if section === "/me"}
      <Page of={ME}>{#snippet children(P)}<P {role} {admin} {cell} {me} plan={hosting.plan} onnavigate={navigate} onsignout={() => leave(signOut)} />{/snippet}</Page>
    {:else if section === "/assistant"}
      <Page of={ASSISTANT}>{#snippet children(P)}<P {cell} {admin} />{/snippet}</Page>
    {:else if section === "/guide"}
      <Page of={GUIDE}>{#snippet children(P)}<P open={rest} {admin} onnavigate={navigate} />{/snippet}</Page>
    {:else if section === "/own"}
      <Page of={OWN}>{#snippet children(P)}<P {role} {admin} {cell} {me} onnavigate={navigate} />{/snippet}</Page>
    {:else if section === "/devices"}
      <Page of={DEVICES}>{#snippet children(P)}<P {role} {admin} {cell} {me} onnavigate={navigate} />{/snippet}</Page>
    {:else if section === "/finish" && rest}
      {#key rest}<Page of={FINISH}>{#snippet children(P)}<P id={rest!} />{/snippet}</Page>{/key}
    {:else if runs && page}
      {#key section}<Page of={page}>{#snippet children(P)}<P {role} {admin} {cell} {me} open={rest} plan={hosting.plan} onnavigate={navigate} />{/snippet}</Page>{/key}
    {:else if section === "/"}
      <Page of={MINE}>{#snippet children(P)}<P {role} {admin} {cell} {me} onnavigate={navigate} />{/snippet}</Page>
    {:else if !own && (!runs || section === "/knowledge")}
      <Page of={KNOWLEDGE}>{#snippet children(P)}<P {role} {admin} {cell} {me} open={section === "/knowledge" ? rest : undefined} onnavigate={navigate} />{/snippet}</Page>
    {:else}
      {@const theirs = PAGES[section] && whose(section)}
      {#if theirs}
        <div class="notice"><Mascot mood="neutral" size={48} /><h1>This page is for {theirs.length === 1 ? "the cell's admins" : "admins and auditors"}.</h1><p>{section === "/evidence" && role === "auditor" ? "An admin makes the evidence for you: one file with its proof, for the period you name." : (roles[role]?.not ?? "")} <a class="lk" href="/">Back to the start</a></p></div>
      {:else}
        <div class="notice"><Mascot mood="worry" size={48} /><h1>Nothing lives here.</h1><p>This address leads nowhere I know. <a class="lk" href="/">Back to the start</a></p></div>
      {/if}
    {/if}
  </Shell>
{/if}
{#if provider.now}{#await import("./pages/elsewhere/ElsewhereSheet.svelte") then { default: AtProvider }}<AtProvider {...provider.now} onclose={provider.close} />{/await}{/if}
<Starting {...waiting} />
{#if again.asked}<Again {...again.asked} />{/if}

<style>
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
</style>
