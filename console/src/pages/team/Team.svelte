<script lang="ts">
  // Team (E-552): who is in the company and whether each one gets in. The
  // org chart answers "who is here", what stands out says whom to help,
  // and someone new or someone leaving is one sentence to the agent or one
  // click. Every face opens that person. For admins and auditors; an
  // auditor reads it all and changes nothing.
  import { api, must } from "../../lib/api/client";
  import { said, who } from "../../lib/audit";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { names, standing, type Request } from "../../lib/request";
  import { AGENTS, appsOf, chart, firstName, initials, isRoleGroup, marks, nameOf, peopleOf, reach, ROLES, type App, type Mark, type User } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Ghost from "../../ds/page/Ghost.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import OrgChart, { type OrgBox, type OrgMember } from "../../ds/viz/OrgChart.svelte";
  import WhoSees from "../../ds/viz/WhoSees.svelte";
  import type { PageProps } from "../page";
  import Asks from "./Asks.svelte";
  import Company from "./Company.svelte";
  import { lostWords, readTeam, type TeamData } from "./data";
  import Invite from "./Invite.svelte";
  import Person from "./Person.svelte";
  import RequestView from "./Request.svelte";
  import Secret from "./Secret.svelte";

  let { admin, me, open, onnavigate }: PageProps = $props();

  let d = $state<TeamData | null>(null);
  let failed = $state<unknown>(null);
  let lost = $state<string[]>([]);
  // Counts the reloads: an open request reads itself anew with each.
  let loads = $state(0);
  async function load() {
    loads++;
    try {
      const r = await readTeam(admin, ["security", "policy", "agents", "requests", "actions", "company", "settings", "boxes"]);
      d = r.d;
      lost = r.lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const reload = coalesce(load);
  $effect(() => {
    reload.run();
    const t = setInterval(reload.run, 30000);
    // A request or an approved access change shows at once.
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      (e) => (e.kind === "Request" || e.kind === "ChangeRequest") && reload.run(),
      () => {},
    );
    return () => (clearInterval(t), reload.stop(), stop());
  });

  // What is open over the page: a person, an agent, the invite, a request.
  type Open = { person: string } | { agent: string } | { invite: true } | { request: Request };
  let sheet = $state<Open | null>(null);
  // A link to /team/<name> opens that person; an old /organization/<group> link opens the group on Access.
  let opened = false;
  $effect(() => {
    if (!d || opened || !open) return;
    opened = true;
    if (open.startsWith("agents/")) sheet = { agent: open.slice(7) };
    else if (d.users.some((u) => u.username === open)) sheet = { person: open };
    else if (d.groups.some((g) => g.name === open)) onnavigate(`/access/${encodeURIComponent(open)}`);
  });

  const people = $derived(d ? peopleOf(d.users) : []);
  const here = $derived(people.filter((u) => !u.deleteAt));
  const agentUsers = $derived((d?.users ?? []).filter((u) => u.groups.includes(AGENTS)));
  // Admins read the agents themselves; an auditor sees their accounts.
  const agents = $derived(d?.agents ? d.agents.map((a) => ({ key: a.name, name: `Agent ${a.name}`, paused: !!a.paused })) : agentUsers.map((u) => ({ key: u.username.replace(/^agent-/, ""), name: nameOf(u), paused: false })));
  const admins = $derived(new Set(d?.security?.admins ?? d?.groups.find((g) => g.name === "cell-admins")?.members ?? []));
  const out = $derived(d ? people.map((u) => ({ u, m: marks(u, d!.security) })).filter((x) => x.m.length) : []);
  const fresh = $derived(here.filter((u) => marks(u, d?.security)[0]?.kind === "new").length);
  const waiting = $derived((d?.requests ?? []).filter((r) => r.waits));
  const asked = $derived((d?.requests ?? []).filter((r) => !r.waits).slice(0, 5));
  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const nameFor = (username: string) => d?.users.find((u) => u.username === username)?.name || username;

  $effect(() => dots.set("/team", waiting.length ? "bad" : undefined));

  const head = $derived.by(() => {
    if (!d) return null;
    const n = out.length;
    if (waiting.length) {
      const r = waiting[0]!;
      return waiting.length === 1
        ? { title: `${nameFor(r.people[0]?.username ?? "")} waits for you.`, sub: `${r.title}. ${n ? `Besides, ${plural(n, "thing stands", "things stand")} out.` : "Everyone else has their access."}`, dot: "bad" as const }
        : { title: `${waiting.length} requests wait for you.`, sub: `From ${[...new Set(waiting.flatMap((x) => x.people.map((p) => nameFor(p.username))))].join(", ")}.`, dot: "bad" as const };
    }
    if (!here.length) return { title: "Nobody is here yet.", sub: "Invite the first person: I make the account and send the link.", dot: "" as const };
    return {
      title: "Everyone has their access.",
      sub: `${plural(here.length, "person", "people")}${agents.length ? ` and ${plural(agents.length, "agent")}` : ""}. ${n ? `${n === 1 ? "One thing stands" : `${n} things stand`} out.` : "Nothing stands out."}`,
      dot: (n ? "warn" : "") as "" | "warn",
    };
  });

  let view = $state<"org" | "cards">("org");
  let allAsks = $state(false);
  const appMark = (a: App) => ({ title: a.title || a.name, mark: mark(logoKeys(a)) });
  const member = (u: User): OrgMember => {
    const m = marks(u, d?.security)[0];
    return { key: u.username, name: nameOf(u), initials: initials(nameOf(u)), admin: admins.has(u.username), note: m?.short, tone: m?.tone, off: !u.active, fresh: m?.kind === "new" };
  };
  // The apps a group opens itself or through its department; what everyone opens shows under Access.
  const groupApps = (name: string) => {
    const g = d!.groups.find((x) => x.name === name);
    return d!.apps.filter((a) => !a.owner && (reach(a, g) === "direct" || reach(a, g) === "parent")).map(appMark);
  };
  const boxes = $derived.by((): OrgBox[] => {
    if (!d) return [];
    const c = chart(people, d.groups);
    return [
      ...c.columns.map((col) => ({ key: col.group.name, name: col.group.name, apps: groupApps(col.group.name), members: col.people.map(member), teams: col.teams.map((t) => ({ key: t.group.name, name: t.group.name, members: t.people.map(member) })) })),
      ...(c.nowhere.length ? [{ key: "", name: "In no group yet", apps: [], members: c.nowhere.map(member) }] : []),
      ...(agents.length ? [{ key: "agents", name: "Agents", apps: [], members: agents.map((a) => ({ key: `agents/${a.key}`, name: a.name, agent: true, note: a.paused ? "paused" : undefined, tone: a.paused ? ("sleep" as const) : undefined, off: a.paused })) }] : []),
    ];
  });
  const groupsLine = (u: User) => [u.groups.filter((g) => !isRoleGroup(g)).join(", ") || "no group yet", admins.has(u.username) ? "Admin" : ""].filter(Boolean).join(" · ");
  const pick = (key: string) => (sheet = key.startsWith("agents/") ? { agent: key.slice(7) } : { person: key });

  // Who sees what after signing in: each role with its people, then everyone else.
  const SEES: Record<string, { icon: "home" | "todo" | "eye"; sees: string; note: string }> = {
    "cell-admins": { icon: "home", sees: "This console", note: "with every to-do, and every change" },
    "cell-managers": { icon: "todo", sees: "Their departments' changes", note: "updates, restarts and restores to decide" },
    "cell-auditors": { icon: "eye", sees: "This console, to read", note: "and the record of who did what" },
    "cell-viewers": { icon: "eye", sees: "This console, to read", note: "the state of the apps" },
  };
  const sees = $derived.by(() => {
    if (!d) return [];
    const face = (u: User) => ({ initials: initials(nameOf(u)), name: nameOf(u) });
    const roled = (u: User) => ROLES.some((r) => u.groups.includes(r.group));
    const rows = ROLES.map((r) => ({ r, us: here.filter((u) => u.active && u.groups.includes(r.group) && !ROLES.slice(0, ROLES.indexOf(r)).some((x) => u.groups.includes(x.group))) }))
      .filter((x) => x.us.length)
      .map(({ r, us }) => ({ who: `${r.label}s`, faces: us.map(face), ...SEES[r.group]! }));
    const rest = here.filter((u) => u.active && !u.machine && !roled(u));
    return rest.length ? [...rows, { who: "Everyone else", faces: rest.map(face), icon: "apps" as const, sees: "Only their apps", note: "the ones their groups open, and their own" }] : rows;
  });
  const deciders = $derived(here.filter((u) => u.active && u.groups.includes("cell-admins")).length);

  // The latest thing done to people or groups, from the record.
  const last = $derived(d?.actions?.find((a) => a.action !== "warnAdmins" && a.targets.some((t) => t.startsWith("user/") || t.startsWith("group/"))));
  const targetName = (t: string) => {
    const [k, n = ""] = t.split(/\/(.*)/s);
    if (k === "user") return nameFor(n);
    const role = ROLES.find((r) => r.group === n);
    return role ? `the ${role.label.toLowerCase()}s` : n;
  };
  const lastText = $derived(last ? `Last here: ${said(last.action).toLowerCase().replace(/^./, (x) => x.toUpperCase())} for ${last.targets.map(targetName).join(", ")}, by ${who(last)}, ${ago(last.startedAt)}` : "");

  // One click on what stands out: unlock, restore, lock, a new link.
  let did = $state<Record<string, string>>({});
  let doing = $state("");
  let slipped = $state<{ who: string; error: unknown; again: () => void } | null>(null);
  let handed = $state<{ who: string; label: string; value: string; note: string } | null>(null);
  const QUICK: Partial<Record<Mark["kind"], string>> = { removed: "Restore", locked: "Unlock", away: "Lock", new: "Send again" };
  async function quick(u: User, kind: Mark["kind"]) {
    const path = { params: { path: { name: u.username } } };
    doing = u.username;
    slipped = null;
    try {
      if (kind === "removed" || kind === "locked") must(await api.POST("/v0/users/{name}/unlock", path)), (did[u.username] = kind === "removed" ? "restored" : "unlocked");
      else if (kind === "away") must(await api.POST("/v0/users/{name}/lock", path)), (did[u.username] = "locked");
      else if (kind === "new") {
        const inv = must(await api.POST("/v0/users/{name}/invite", path));
        if (!inv.mailed && inv.password) handed = { who: u.username, label: `One-time password for ${firstName(u)}`, value: inv.password, note: `Hand it over yourself, with the address ${inv.link}. It works once, and only ${firstName(u)} should get it.` };
        did[u.username] = inv.mailed ? "link sent" : "hand it over";
      }
      await load();
    } catch (e) {
      slipped = { who: u.username, error: e, again: () => quick(u, kind) };
    } finally {
      doing = "";
    }
  }

  // Quick help in the list of what stands out; the rest opens the person.
  const appsMap = $derived(new Map((d?.apps ?? []).map((a) => [a.name, a])));
  const agentOf = (name: string) => d?.agents?.find((a) => a.name === name);
</script>

{#if failed && !d}
  <Head title="Your team" />
  <div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>
{:else if !d || !head}
  <Head title="Looking at your team …" />
{:else}
  <Head title={head.title} sub={head.sub} dot={head.dot} />
  {#if failed}<div class="dwrap note"><Failure error={failed} onretry={load} /></div>{/if}
  {#if lost.length}<p class="dwrap missed">I could not read {lostWords(lost)} just now. <button class="lk" onclick={load}>Try again</button></p>{/if}

  {#if waiting.length}
    <Need>
      <Asks requests={allAsks ? waiting : waiting.slice(0, 2)} apps={d.apps} {nameFor} onlook={(r) => (sheet = { request: r })} onchanged={load} />
      {#if waiting.length > 2}<p class="more"><button class="lk" onclick={() => (allAsks = !allAsks)}>{allAsks ? "Show fewer" : `${plural(waiting.length - 2, "more waits", "more wait")} for you`}</button></p>{/if}
    </Need>
  {/if}

  <div class="dh">
    <span class="ct"><Icon name="team" /><span>{plural(here.length, "person", "people")}{agents.length ? `, ${plural(agents.length, "agent")}` : ""}{fresh ? `, ${fresh} not signed in yet` : ""}</span></span>
    <Seg bind:value={view} options={[["org", "Org chart"], ["cards", "Cards"]]} label="View" />
  </div>

  {#if view === "org"}
    <div class="dwrap">
      <section class="dsec">
        <OrgChart root={d.company?.name || "Your company"} sub={`${plural(here.length, "person", "people")}${boxes.length ? ` in ${plural(boxes.filter((b) => b.key && b.key !== "agents").length, "group")}` : ""}`} {boxes} onpick={pick} onbox={(k) => k && k !== "agents" && onnavigate(`/access/${encodeURIComponent(k)}`)} />
        <div class="og-f">
          {#if admin}<button type="button" class="og-add" onclick={() => (sheet = { invite: true })}><Icon name="plus" size={14} />Invite someone</button>{/if}
          <span class="small">Tap a person or an agent. A group's head shows the apps it opens and leads to Access.</span>
        </div>
      </section>
    </div>
  {:else}
    <div class="cgrid">
      {#each people as u, i (u.username)}
        {@const m = marks(u, d.security)[0]}
        {@const apps = appsOf(u, d.apps, d.groups)}
        <button type="button" class="pa" class:off={!u.active} class:fresh={m?.kind === "new"} style:--i={i} onclick={() => pick(u.username)} aria-label="{nameOf(u)}: open">
          <span class="pa-t"><span class="fa">{initials(nameOf(u))}</span><span class="pa-n"><b>{nameOf(u)}</b><small>{groupsLine(u)}</small></span></span>
          <span class="pa-b">
            <span class="zs {m?.tone ?? ''}"><i></i><span>{m?.short ?? (u.lastLogin ? `in ${ago(u.lastLogin)}` : "all set")}</span></span>
            {#if u.active && apps.length}
              <span class="pi" title={plural(apps.length, "app")}>{#each apps.slice(0, 3) as a (a.name)}<AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={18} />{/each}{#if apps.length > 3}<em>+{apps.length - 3}</em>{/if}</span>
            {/if}
          </span>
        </button>
      {/each}
      {#each agents as a, i (a.key)}
        <button type="button" class="pa" class:off={a.paused} style:--i={people.length + i} onclick={() => pick(`agents/${a.key}`)} aria-label="{a.name}: open">
          <span class="pa-t"><Mascot mood="neutral" size={44} ring /><span class="pa-n"><b>{a.name}</b><small>{agentOf(a.key)?.kinds.join(", ") || "an agent's account"}</small></span></span>
          <span class="pa-b"><span class="zs {a.paused ? 'sleep' : ''}"><i></i><span>{a.paused ? "paused" : "works when there is work"}</span></span></span>
        </button>
      {/each}
      {#if admin}<Ghost title="Invite someone" sub="I set up everything" onclick={() => (sheet = { invite: true })} />{/if}
    </div>
  {/if}

  <div class="dgrid">
    <AskBand title="Is someone joining or leaving?" sub="Tell me who starts, moves or cannot get in. I prepare the invite, the groups and their apps, and you approve once." placeholder="What is happening?" about="Team" suggest={["Someone starts on Monday", "Someone is leaving us", "Someone cannot sign in"]} />

    <Section icon="sec" title="Stands out" statement={out.length ? `${["One thing stands", "Two things stand", "Three things stand"][out.length - 1] ?? `${out.length} things stand`} out` : "Nothing stands out"} caption={out.length ? "You decide, I do the rest: links, unlocking, locking, tidying up." : "Everyone signed in lately and has a second factor."}>
      {#each out as { u, m } (u.username)}
        {@const k = m[0]!.kind}
        <div class="prow" class:off={!u.active}>
          <span class="fa">{initials(nameOf(u))}</span>
          <button type="button" class="nm" onclick={() => pick(u.username)}>{nameOf(u)}<small>{groupsLine(u)} · {[m[0]!.text, ...m.slice(1).map((x) => x.short)].join(", ")}</small></button>
          <span class="tr">
            {#if did[u.username]}<Ok text={did[u.username]!} />
            {:else if admin && QUICK[k]}<button class="b" disabled={!!doing} onclick={() => quick(u, k)}>{doing === u.username ? "…" : QUICK[k]}</button>
            {:else if admin && k === "factor" && !d.policy?.secondFactorRequired}<a class="b" href="/access">Require it</a>
            {:else}<button class="b" onclick={() => pick(u.username)}>Open</button>{/if}
          </span>
        </div>
        {#if slipped?.who === u.username}<Failure error={slipped.error} onretry={slipped.again} />{/if}
        {#if handed?.who === u.username}<Secret label={handed.label} value={handed.value} note={handed.note} />{/if}
      {/each}
    </Section>

    {#if sees.length}
      <Section icon="todo" title="Who sees what" statement={deciders ? `${deciders === 1 ? "One decides" : `${deciders} decide`}` : "Nobody runs the cell"} caption="The role decides what someone has in front of them after signing in.">
        <WhoSees rows={sees} />
        <p class="more"><a class="lk" href="/access">Roles and rights ›</a></p>
      </Section>
    {/if}

    {#if asked.length}
      <Section icon="chat" title="Asked by colleagues" statement={plural(asked.length, "request")} caption="What people asked for lately, and where each stands.">
        {#each asked as r (r.id)}
          <div class="prow">
            <span class="fa">{initials(r.people[0]?.username ?? "?")}</span>
            <button type="button" class="nm" onclick={() => (sheet = { request: r })}>{r.title}<small>{names(r)} · {standing(r).label}</small></button>
            <span class="tr"><time>{ago(r.changedAt)}</time></span>
          </div>
        {/each}
      </Section>
    {/if}

    <Company name={d.company?.name} zone={d.settings?.timeZone} {admin} onchanged={load} />

    {#if lastText}<Last text={lastText} href="/audit" label="the team" />{/if}
  </div>
{/if}

{#if d && sheet}
  {@const s = sheet}
  {#if "person" in s}
    {@const u = d.users.find((x) => x.username === s.person)}
    {#if u}
      <Sheet title={nameOf(u)} icon="user" mid onclose={() => (sheet = null)}>
        {#snippet lead()}<span class="fa">{initials(nameOf(u))}</span>{/snippet}
        <Person {u} {d} {admin} me={me.username} onchanged={load} {onnavigate} />
      </Sheet>
    {/if}
  {:else if "agent" in s}
    {@const a = agentOf(s.agent)}
    <Sheet title="Agent {s.agent}" icon="robot" mid onclose={() => (sheet = null)}>
      {#snippet lead()}<Mascot mood="neutral" size={32} ring />{/snippet}
      {#if a}
        <div class="blk">
          <Row icon="tools" title="Takes" note={a.kinds.length ? `${a.kinds.join(", ")} tasks` : "no kind of task"} />
          <Row icon="apps" title="For" note={a.apps.includes("*") ? "every app and the whole cell" : a.apps.map(title).join(", ")} />
          <Row icon="todo" title="Asks you first" note={a.askFirst?.length ? `before ${a.askFirst.map((k) => (k === "update" ? "updates" : "restarts")).join(" and ")}` : "restarts and updates it does alone; the rest waits for you"}>
            {#snippet trail()}<a class="lk" href="/access">Rules ›</a>{/snippet}
          </Row>
          <Row icon="key" title="Rights you gave it" note={a.rights?.length ? plural(a.rights.length, "right") + " for good" : "none past its tools"} />
          <Row icon="log" title="Its work" note={a.paused ? "paused: its tasks wait for another agent" : "every task it took, with its receipts"}>
            {#snippet trail()}<a class="lk" href="/agents">Agents ›</a>{/snippet}
          </Row>
        </div>
      {:else}
        <p class="says">An agent's account: it signs in with a password the platform keeps. What it may do is for admins to see.</p>
      {/if}
    </Sheet>
  {:else if "invite" in s}
    <Sheet title="Invite someone" icon="plus" onclose={() => (sheet = null)}>
      <Invite {d} onchanged={load} />
    </Sheet>
  {:else}
    {@const r = s.request}
    <Sheet title={r.title} icon="chat" wide onclose={() => (sheet = null)}>
      {#snippet lead()}<span class="fa">{initials(nameFor(r.people[0]?.username ?? "?"))}</span>{/snippet}
      {#key r.id}<RequestView id={r.id} apps={appsMap} seen={loads} {admin} {nameFor} onchange={load} />{/key}
    </Sheet>
  {/if}
{/if}

<style>
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .note {
    margin-top: var(--s3);
  }
  .og-f {
    display: flex;
    align-items: center;
    gap: var(--s4);
    flex-wrap: wrap;
    margin-top: var(--s4);
  }
  .og-add {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 16px 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--line);
    cursor: pointer;
  }
  .og-add:hover,
  .og-add:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
  }

  /* People as cards. */
  .cgrid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--s3);
    padding: 0 var(--pad);
    margin-top: var(--s3);
  }
  .pa {
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    padding: var(--s4);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--surface);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    min-width: 0;
    animation: rise 0.4s var(--ease) both;
    animation-delay: calc(var(--i, 0) * 35ms);
    transition: box-shadow var(--d2) var(--ease);
  }
  .pa:hover,
  .pa:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .pa.off {
    opacity: 0.55;
  }
  .pa.fresh .fa {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--line);
    color: var(--mute);
  }
  .pa-t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .pa .fa {
    width: 44px;
    height: 44px;
  }
  .pa-n {
    min-width: 0;
    flex: 1;
    display: grid;
    gap: 1px;
  }
  .pa-n b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .pa-n small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .pa-b {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
    margin-top: auto;
    min-height: 20px;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
    color: var(--mute);
    min-width: 0;
    white-space: nowrap;
  }
  .zs span {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
  }
  .zs.warn {
    color: var(--ink);
  }
  .zs.warn i {
    background: var(--warn);
  }
  .zs.idle i,
  .zs.sleep i {
    background: color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .pi {
    display: flex;
    align-items: center;
    flex: none;
  }
  .pi :global(.tile) {
    box-shadow: 0 0 0 1.5px var(--surface);
  }
  .pi :global(.tile + .tile) {
    margin-left: -6px;
  }
  .pi em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
    margin-left: 4px;
  }
  .fa {
    width: 32px;
    height: 32px;
    flex: none;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-mark);
    font-weight: 600;
  }

  /* Rows that open a person. */
  .prow.off > .fa {
    opacity: 0.4;
  }
  button.nm {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-weight: 600;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  button.nm:hover {
    color: var(--link);
  }
  .more {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
  .blk {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .blk :global(.prow .mt.neu) {
    background: var(--surface);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }

  @container sheet (max-width: 1001px) {
    .cgrid {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 751px) {
    .cgrid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 520px) {
    .cgrid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .cgrid {
      padding: 0 var(--s4);
    }
  }
</style>
