<script module lang="ts">
  import { Code } from "../../shell/code.svelte";
  // One click deeper: its code comes once the page stands.
  const AGENT = new Code(() => import("./AgentCard.svelte"));
  const INVITE = new Code(() => import("./Invite.svelte"));
  const PERSON = new Code(() => import("./Person.svelte"));
  const REQUEST = new Code(() => import("./Request.svelte"));
</script>

<script lang="ts">
  // Team (E-552, E-577): who is in the company and whether each one gets
  // in. The org chart answers "who is here", what colleagues ask for waits
  // on top, who needs a hand stands below with the help under their face,
  // and someone new or someone leaving is one sentence or one tap. For
  // admins and auditors; an auditor reads it all and changes nothing.
  import { api, must } from "../../lib/api/client";
  import { logoKeys, mark } from "../../lib/logos";
  import { upToDate } from "../../lib/visit.svelte";
  import { project, standing, type Request } from "../../lib/request";
  import { AGENTS, appsOf, chart, firstName, guestsOf, initials, justInvited, loudest, marks, nameOf, peopleOf, reach, staffOf, teamsOf, uninvited, untilWords, type App, type Mark, type User } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { soon } from "../../shell/code.svelte";
  import { dots } from "../../shell/dots.svelte";
  import { moment } from "../../shell/moment.svelte";
  import Part from "../../shell/Part.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import { hue } from "../../ds/viz/Wires.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import More from "../../ds/page/More.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import OrgChart, { type OrgBox, type OrgMember } from "../../ds/viz/OrgChart.svelte";
  import { itemPath } from "../../lib/route";
  import { groupNames } from "../../lib/groupname";
  import { moveOffer } from "../../lib/switchover";
  import type { PageProps } from "../page";
  import Asks from "./Asks.svelte";
  import Company from "./Company.svelte";
  import { didOf, lastSaid, lostWords, readTeam, type TeamData } from "./data";
  import Secret from "./Secret.svelte";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Folk from "./Folk.svelte";

  let { admin, me, open, onnavigate }: PageProps = $props();

  let d = $state<TeamData | null>(null);
  let failed = $state<unknown>(null);
  let lost = $state<string[]>([]);
  // Counts the reloads: an open request reads itself anew with each.
  let loads = $state(0);
  async function load(from = api) {
    try {
      const r = await readTeam(admin, ["security", "policy", "agents", "requests", "actions", "company", "settings", "boxes", "revoking", "move"], from);
      loads++;
      d = r.d;
      lost = r.lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // A request or an approved access change shows at once.
  upToDate(load, { every: 30000, on: (e) => e.kind === "Request" || e.kind === "ChangeRequest", wait: 0 });
  soon(() => d, AGENT, INVITE, PERSON, REQUEST);
  $effect.pre(() => {
    if (open) void (open.startsWith("agents/") ? AGENT : PERSON).bring();
  });

  // What is open over the page: a person, an agent, the invite, a request.
  // A person and an agent by the address, the others here.
  type Open = { person: string } | { agent: string } | { invite: "here" | "outside" } | { request: Request } | { pick: "leaving" | "signin" };
  let over = $state<Open | null>(null);
  const sheet = $derived<Open | null>(over ?? (!open ? null : open.startsWith("agents/") ? { agent: open.slice(7) } : { person: open }));
  // Who it is about, before their own page opens where that is done.
  let leaves = $state("");
  function about(u: User, why: "leaving" | "signin") {
    over = null;
    leaves = why === "leaving" ? u.username : "";
    pick(u.username);
  }
  const shut = () => ((leaves = ""), over ? (over = null) : onnavigate("/team"));
  // Start leads right to the invite (E-1320).
  $effect(() => {
    if (location.hash !== "#invite" || !admin) return;
    history.replaceState(history.state, "", location.pathname);
    over = { invite: "here" };
  });
  // An old /organization/<group> link opens the group on Access.
  let opened = false;
  $effect(() => {
    if (!d || opened || !open) return;
    opened = true;
    if (!d.users.some((u) => u.username === open) && d.groups.some((g) => g.name === open)) onnavigate(`/access/${encodeURIComponent(open)}`);
  });

  const people = $derived(d ? peopleOf(d.users).filter((u) => !u.machine) : []);
  const scripts = $derived((d?.users ?? []).filter((u) => u.machine && !u.groups.includes(AGENTS)));
  const here = $derived(staffOf(d?.users ?? []));
  // From outside (E-939): beside the company, not in it.
  const guests = $derived(guestsOf(d?.users ?? []));
  // Whom an admin can help or see off: everyone but themselves.
  const others = $derived(people.filter((u) => u.username !== me.username && !u.deleteAt));
  const agentUsers = $derived((d?.users ?? []).filter((u) => u.groups.includes(AGENTS)));
  // Admins read the agents themselves; an auditor sees their accounts.
  const agents = $derived(d?.agents ? d.agents.map((a) => ({ key: a.name, name: `Agent ${a.name}`, paused: !!a.paused })) : agentUsers.map((u) => ({ key: u.username.replace(/^agent-/, ""), name: nameOf(u), paused: false })));
  const admins = $derived(new Set(d?.security ? [...d.security.admins, ...d.security.adminScripts] : d?.groups.find((g) => g.name === "cell-admins")?.members ?? []));
  const out = $derived(d ? people.map((u) => ({ u, m: marks(u, d!.security, undefined, d!.revoking) })).filter((x) => x.m.length && !(stale.includes(x.u) && !did[x.u.username] && x.m.every((m) => m.kind === "new")) && (did[x.u.username] || !(justInvited(x.u) && x.m.every((m) => m.kind === "new")))) : []);
  // Who let the invitation run out: one press for all of them, so they do not stand below as well.
  const stale = $derived(admin ? here.filter((u) => u.active && u.email && u.invite?.state === "expired" && !u.lastLogin) : []);
  const outside = $derived(here.filter((u) => !u.active || !u.lastLogin));
  const waiting = $derived((d?.requests ?? []).filter((r) => r.waits));
  const asked = $derived((d?.requests ?? []).filter((r) => !r.waits).slice(0, 5));
  const nameFor = (username: string) => d?.users.find((u) => u.username === username)?.name || username;

  const firstOf = (username: string) => nameFor(username).split(/\s+/)[0]!;

  $effect(() => dots.set("/team", waiting.length ? "wait" : undefined));

  const head = $derived.by(() => {
    if (!d) return null;
    if (waiting.length) return { title: waiting.length === 1 ? `${nameFor(waiting[0]!.people[0]?.username ?? "").split(/\s+/)[0]} waits for you.` : `${waiting.length} requests wait for you.`, dot: "wait" as const };
    if (!here.length) return { title: "Nobody is here yet.", dot: "" as const };
    const n = outside.length;
    const names = outside.map(firstName);
    return n ? { title: n > 3 ? `${n} of ${here.length} have not signed in yet.` : `Everyone is in but ${names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names.at(-1)}` : names[0]}.`, dot: "warn" as const } : { title: here.length === 1 ? "You are the first one here." : `All ${here.length} are in.`, dot: "" as const };
  });

  let allAsks = $state(false);
  const appMark = (a: App) => ({ title: a.title || a.name, mark: mark(logoKeys(a)) });
  const member = (u: User): OrgMember => {
    const all = marks(u, d?.security, undefined, d?.revoking), m = loudest(all), k = all[0]?.kind;
    // The press that helps stands under who needs it; an invitation that ran out has the agent's card.
    const may = admin && k && QUICK[k] && out.some((o) => o.u.username === u.username) && !(k === "leave" && (u.leave?.failed || u.username === me.username));
    const help = may ? { label: doing === u.username ? "…" : quickly(u, k)!, aria: k === "leave" ? `${firstName(u)} stays` : `${quickly(u, k)} ${firstName(u)}`, off: !!doing, go: () => quick(u, k) } : undefined;
    return { done: did[u.username], help, key: u.username, name: nameOf(u), initials: initials(nameOf(u)), admin: admins.has(u.username), note: m?.short ?? (u.guest && u.leave ? untilWords(u) : undefined), tone: m?.tone, off: !u.active, fresh: m?.kind === "new" };
  };
  // The apps a group opens itself or through its department; what everyone opens shows under Access.
  const groupApps = (name: string) => {
    const g = d!.groups.find((x) => x.name === name);
    return d!.apps.filter((a) => !a.owner && (reach(a, g) === "direct" || reach(a, g) === "parent")).map(appMark);
  };
  const boxes = $derived.by((): OrgBox[] => {
    if (!d) return [];
    const c = chart(people.filter((u) => !u.guest), d.groups);
    // The boxes that are no group have a key no group can have.
    return [
      ...c.columns.map((col) => ({ key: col.group.name, name: col.group.title, apps: groupApps(col.group.name), members: col.people.map(member), teams: col.teams.map((t) => ({ key: t.group.name, name: t.group.title, members: t.people.map(member) })) })),
      ...(c.nowhere.length ? [{ key: "/nowhere", name: "In no group yet", apps: [], members: c.nowhere.map(member) }] : []),
      ...(guests.length ? [{ key: "/guests", name: "From outside", apps: d.apps.filter((a) => guests.some((u) => u.apps?.includes(a.name))).map(appMark), members: guests.map(member) }] : []),
      ...(scripts.length ? [{ key: "/scripts", name: "Scripts", apps: [], members: scripts.map(member) }] : []),
      ...(agents.length ? [{ key: "/agents", name: "Agents", apps: [], members: agents.map((a) => ({ key: `agents/${a.key}`, name: a.name, agent: true, note: a.paused ? "paused" : undefined, tone: a.paused ? ("sleep" as const) : undefined, off: a.paused })) }] : []),
    ];
  });
  const groupsLine = (u: User) => {
    if (u.guest) return `From outside${u.leave ? `, ${untilWords(u)}` : ""}`;
    const at = groupNames(teamsOf(d?.groups ?? []).filter((g) => u.groups.includes(g.name)).map((g) => g.name)).join(", ") || "no group yet";
    return admins.has(u.username) ? `${at} · Admin` : at;
  };
  const pick = (key: string) => onnavigate(itemPath("/team", key));

  // The latest thing done to people or groups, from the record.
  const mine = $derived((d?.actions ?? []).filter((a) => a.action !== "warnAdmins" && a.targets.some((t) => t.startsWith("user/") || t.startsWith("group/"))));

  // One click on what stands out: unlock, restore, lock, a new link.
  let did = $state<Record<string, string>>({});
  let doing = $state("");
  let slipped = $state<{ who: string; error: unknown; again: () => void } | null>(null);
  let handed = $state<{ who: string; label: string; value: string; note: string }[]>([]);
  const QUICK: Partial<Record<Mark["kind"], string>> = { removed: "Restore", locked: "Unlock", away: "Lock", new: "Remind", leave: "Stays" };
  // Nobody can be reminded of an account they never heard of.
  const quickly = (u: User, k: Mark["kind"]) => (k === "new" && uninvited(u) ? "Invite" : QUICK[k]);
  /** Sends a link to set a password; where no mail can go out, the password to hand over stands here, shown only now. */
  async function invite(u: User): Promise<boolean> {
    const inv = must(await api.POST("/v0/users/{name}/invite", path(u)));
    handed = handed.filter((h) => h.who !== u.username);
    if (!inv.mailed && inv.password) handed.push({ who: u.username, label: `One-time password for ${firstName(u)}`, value: inv.password, note: `Give it only to ${firstName(u)}, with ${inv.link}. It works once.` });
    did[u.username] = inv.mailed ? "Link sent" : "Hand it over";
    return inv.mailed;
  }
  async function quick(u: User, kind: Mark["kind"]) {
    doing = u.username;
    slipped = null;
    try {
      // Lock and unlock show their opposite in place once the row reads anew.
      if (kind === "removed" || kind === "locked") must(await api.POST("/v0/users/{name}/unlock", path(u)));
      else if (kind === "away") must(await api.POST("/v0/users/{name}/lock", path(u)));
      else if (kind === "leave") must(await api.DELETE("/v0/users/{name}/leave", path(u)));
      else if (kind === "new") await invite(u);
      moment.show("happy");
      await load();
    } catch (e) {
      moment.show("sorry");
      slipped = { who: u.username, error: e, again: () => quick(u, kind) };
    } finally {
      doing = "";
    }
  }

  // On a phone one list (E-1613): who may need a hand first, each with the one press that helps.
  const folk = $derived.by(() => {
    if (!d || !phone.current) return [];
    const first = new Map(out.map((o, i) => [o.u.username, i]));
    const at = (u: User) => first.get(u.username) ?? 1e6;
    return [
      ...[...people].sort((x, y) => at(x) - at(y)).map((u) => {
        const m = marks(u, d!.security, undefined, d!.revoking), k = m[0]?.kind, l = loudest(m);
        const gone = k === "removed" && !did[u.username];
        const may = admin && k && !gone && first.has(u.username) && QUICK[k] && !(k === "leave" && (u.leave?.failed || u.username === me.username));
        return { key: u.username, name: nameOf(u), initials: initials(nameOf(u)), is: l?.short ?? groupsLine(u), tone: l?.tone, off: !u.active, gone, done: did[u.username], act: may ? { label: doing === u.username ? "…" : k === "leave" ? "Stays" : quickly(u, k)!, aria: k === "leave" ? `${firstName(u)} stays` : `${quickly(u, k)} ${firstName(u)}`, off: !!doing, go: () => quick(u, k) } : undefined };
      }),
      ...agents.map((a) => ({ key: `agents/${a.key}`, name: a.name, is: a.paused ? "paused" : agentOf(a.key)?.kinds.map((k) => DOES[k] ?? k).join(", ") || "an agent's account", off: a.paused })),
    ];
  });

  const appsMap = $derived(new Map((d?.apps ?? []).map((a) => [a.name, a])));
  const agentOf = (name: string) => d?.agents?.find((a) => a.name === name);
  // What an agent does, in words.
  const DOES: Record<string, string> = { diagnose: "repairs", ask: "answers", request: "finds apps", alert: "looks into alerts", round: "makes routine checks", package: "prepares apps" };

  const path = (u: User) => ({ params: { path: { name: u.username } } });
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    if (!d || !admin) return [];
    const bare = here.filter((u) => u.active && d!.security?.noSecondFactor.includes(u.username));
    return [
      stale.length > 0 && {
        key: `stale-${stale.map((u) => u.username).join("-")}`,
        say: stale.length === 1 ? `${firstName(stale[0]!)}'s invitation ran out.` : `${stale.length} invitations ran out.`,
        why: `${stale.length === 1 ? "The link was" : "The links were"} never used.`,
        yes: "Send a new link",
        run: async () => {
          const mailed: User[] = [], byHand: User[] = [];
          for (const u of stale) ((await invite(u)) ? mailed : byHand).push(u);
          await load();
          const sent = mailed.length ? `On its way to ${mailed.map(firstName).join(", ")}.` : "";
          return { said: byHand.length ? `${sent} No mail can go to ${byHand.map(firstName).join(", ")}: hand over the ${byHand.length > 1 ? "passwords" : "password"} below.`.trim() : sent };
        },
      },
      moveOffer(d.move),
      !!d.policy && !d.policy.secondFactorRequired && bare.length > 0 && { key: `bare-${bare.length}`, say: `${bare.length > 1 ? plural(bare.length, "person", "people") : bare[0]!.username === me.username ? "You" : firstName(bare[0]!)} can get in with a password alone.`, why: "One stolen password would open every app.", yes: "Look at signing in", href: "/access" },
    ];
  });
</script>

{#if failed && !d}
  <Unread what="your team" error={failed} onretry={() => load()} />
{:else if !d || !head}
  <Waiting title="Looking at your team" />
{:else}
  <Head title={head.title} dot={head.dot} />
  {#if failed}<div class="dwrap note"><Failure error={failed} onretry={() => load()} /></div>{/if}
  {#if lost.length}<p class="dwrap missed">I could not read {lostWords(lost)} just now. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}

  <Front>
    {#snippet side()}{#if d}
      {#if waiting.length}
        <Need>
          <Asks requests={allAsks ? waiting : waiting.slice(0, 3)} apps={d.apps} {nameFor} onlook={(r) => (over = { request: r })} onchanged={() => load()} />
          {#if waiting.length > 3}<p class="more"><button class="lk" onclick={() => (allAsks = !allAsks)}>{allAsks ? "Show fewer" : `${plural(waiting.length - 3, "more waits", "more wait")} for you`}</button></p>{/if}
        </Need>
      {/if}
        <Offers about="Team" {offers} />
        {#if handed.length}<section class="dsec wide"><Fence>{#each handed as h (h.who)}<Secret label={h.label} value={h.value} note={h.note} />{/each}</Fence></section>{/if}
        {#if slipped && !phone.current}<section class="dsec wide"><Failure error={slipped.error} onretry={slipped.again} /></section>{/if}
    {/if}{/snippet}
    {#snippet asks()}
      <AskBand
        title="Is someone joining or leaving?"
        placeholder="Jonas no longer works here"
        about="Team"
        deeds={admin ? [
          { icon: "plus", label: "Invite someone", go: () => (over = { invite: "here" }) },
          { icon: "login", label: "Let someone in from outside", go: () => (over = { invite: "outside" }) },
          others.length > 0 && { icon: "out", label: "Someone is leaving", go: () => (over = { pick: "leaving" }) },
          others.length > 0 && { icon: "key", label: "Someone cannot sign in", go: () => (over = { pick: "signin" }) },
        ] : []}
      />
    {/snippet}
    {#if phone.current}
      <div class="dwrap"><Folk rows={folk} onpick={pick} />{#if slipped}<Failure error={slipped.error} onretry={slipped.again} />{/if}</div>
    {:else}
    <section class="dsec"><Fence>
    <div class="ch">
      <span class="ct"><Icon name="team" /><h2>{plural(here.length, "person", "people")}{guests.length ? `, ${guests.length} from outside` : ""}{agents.length ? `, ${plural(agents.length, "agent")}` : ""}</h2></span>
    </div>

    <OrgChart root={d.company?.name || "Your company"} {boxes} onpick={pick} onbox={(k) => onnavigate(`/access/${encodeURIComponent(k)}`)} />
    </Fence></section>
  {/if}
  </Front>

  <div class="dgrid">
    <More
      title="More"
      wide
      lines={[
        asked.length > 0 && { key: "asked", icon: "chat", name: "Asked by colleagues", is: plural(asked.length, "earlier wish", "earlier wishes"), body: wishes },
        (d.company?.name !== undefined || !!d.settings) && { key: "company", icon: "home", name: "Your company", is: d.company?.name || "no name yet", body: company },
      ]}
    />

    {#if mine[0]}<Last text="Last here: {lastSaid(mine[0], d)}" href="/audit" label="the team" did={didOf(mine)} />{/if}
  </div>
{/if}

{#snippet wishes()}
    {#if asked.length}
      <Section icon="chat" title="Asked by colleagues" statement={plural(asked.length, "earlier wish", "earlier wishes")}>
        <ul class="asked">
          {#each asked as r (r.id)}
            {@const st = standing(r)}
            {@const a = r.plan?.app ?? r.app?.name}
            {@const what = r.app?.title || r.plan?.title || r.title}
            {@const now = r.state === "question" ? `Waits for ${firstOf(r.people.find((p) => p.state === "question")?.username ?? "")}` : st.label}
            <li>
              <button type="button" onclick={() => (over = { request: r })} aria-label="{what} {now}. {nameFor(r.people[0]?.username ?? '')} asked for it">
                <span class="fa" data-i={initials(nameFor(r.people[0]?.username ?? "?"))}></span><Thread state="rest" color={st.tone === "ok" ? hue(0.2) : undefined} dashed={st.tone !== "ok"} />
                <span class="th"><AppIcon title={what} mark={mark(a && appsMap.has(a) ? logoKeys(appsMap.get(a)!) : [a ?? project(r.product ?? r.title)])} size={40} />{#if st.tone === "ok" || r.state === "declined"}<i class={st.tone}><Icon name={st.tone === "ok" ? "check" : "x"} size={11} /></i>{/if}</span>
                <span class="nt"><b>{what}</b>{" "}<small>{now}</small></span>
              </button>
            </li>
          {/each}
        </ul>
      </Section>
    {/if}

{/snippet}
{#snippet company()}<Company name={d?.company?.name} language={d?.company?.language} zone={d?.settings?.timeZone} {admin} onchanged={() => load()} />{/snippet}

{#if d && sheet}
  {@const s = sheet}
  {@const team = d}
  {#if "person" in s}
    {@const u = d.users.find((x) => x.username === s.person)}
    {#if u}
      <Sheet title={nameOf(u)} icon="user" mid onclose={shut}>
        {#snippet lead()}<span class="fa" data-i={initials(nameOf(u))}></span>{/snippet}
        <Part of={PERSON} height={220}>{#snippet children(P)}<P {u} d={team} leaves={leaves === u.username} {admin} me={me.username} onchanged={() => load()} {onnavigate} />{/snippet}</Part>
      </Sheet>
    {/if}
  {:else if "agent" in s}
    {@const a = agentOf(s.agent)}
    <Sheet title="Agent {s.agent}" icon="robot" mid onclose={shut}>
      {#snippet lead()}<Mascot mood="neutral" size={32} ring />{/snippet}
      <Part of={AGENT} height={220}>{#snippet children(P)}<P {a} apps={team.apps} />{/snippet}</Part>
    </Sheet>
  {:else if "invite" in s}
    <Sheet title={s.invite === "outside" ? "Let someone in from outside" : "Invite someone"} icon={s.invite === "outside" ? "login" : "plus"} still onclose={shut}>
      <Part of={INVITE} height={220}>{#snippet children(P)}<P d={team} outside={s.invite === "outside"} onlook={() => (over = null)} onchanged={() => load()} />{/snippet}</Part>
    </Sheet>
  {:else if "pick" in s}
    <Sheet title={s.pick === "leaving" ? "Who is leaving?" : "Who cannot sign in?"} icon={s.pick === "leaving" ? "out" : "key"} onclose={shut}>
      <ul class="whom">{#each others as u (u.username)}<li><button type="button" onclick={() => about(u, s.pick)}><span class="fa" data-i={initials(nameOf(u))}></span><b>{nameOf(u)}</b><small>{groupsLine(u)}</small></button></li>{/each}</ul>
    </Sheet>
  {:else}
    {@const r = s.request}
    <Sheet title={r.title} icon="chat" wide onclose={shut}>
      {#snippet lead()}<span class="fa" data-i={initials(nameFor(r.people[0]?.username ?? "?"))}></span>{/snippet}
      {#key r.id}<Part of={REQUEST} height={220}>{#snippet children(P)}<P id={r.id} apps={appsMap} seen={loads} {admin} users={team.users} onchange={() => load()} />{/snippet}</Part>{/key}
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

  ul {
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .asked {
    display: grid;
    gap: 6px;
  }
  .asked button {
    display: grid;
    grid-template-columns: 32px minmax(16px, 1fr) 40px minmax(0, 2.2fr);
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .asked button:hover,
  .asked button:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .asked .fa {
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
  }
  .th {
    position: relative;
  }
  .th i {
    position: absolute;
    right: -6px;
    bottom: -6px;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--surface);
    color: var(--mute);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .th i.ok {
    background: var(--ok);
    color: var(--white);
  }
  .nt {
    min-width: 0;
  }
  .nt b,
  .nt small {
    display: block;
    overflow-wrap: anywhere;
  }
  .nt b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .nt small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .more {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
</style>
