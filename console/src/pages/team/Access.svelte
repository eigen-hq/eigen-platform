<script lang="ts">
  // Access (E-552): who may do what. People get their rights through their
  // groups, shown as one table of groups and apps; the console roles say
  // who runs the cell; agents have rules of their own, in lanes from more
  // freedom to more control; and everyone signs in one way. For admins
  // and auditors; an auditor reads it all and changes nothing.
  import { api, must } from "../../lib/api/client";
  import { said, who } from "../../lib/audit";
  import { csv, download } from "../../lib/csv";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { rightDoes } from "../../lib/rights";
  import { asking, companyApps, firstName, initials, nameOf, ordered, peopleOf, reach, ROLES, withKind, type Kind } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import RightsGrid, { type Right, type RightsRow } from "../../ds/viz/RightsGrid.svelte";
  import RuleLanes, { type LaneCard } from "../../ds/viz/RuleLanes.svelte";
  import SignInPath from "../../ds/viz/SignInPath.svelte";
  import type { PageProps } from "../page";
  import AppAccess from "./AppAccess.svelte";
  import { lostWords, readTeam, type TeamData } from "./data";
  import GroupSheet from "./GroupSheet.svelte";
  import Sso from "./Sso.svelte";

  let { admin, me, open }: PageProps = $props();

  let d = $state<TeamData | null>(null);
  let failed = $state<unknown>(null);
  let lost = $state<string[]>([]);
  async function load() {
    try {
      const r = await readTeam(admin, ["security", "policy", "agents", "actions", "sso"]);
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
    return () => (clearInterval(t), reload.stop());
  });
  // Nothing on Access waits for anyone: its tab carries no dot.
  $effect(() => dots.set("/access", undefined));

  type Open = { group: string } | { app: string; start?: string } | { newGroup: true };
  let sheet = $state<Open | null>(null);
  // /access/<group> opens that group, as the org chart's heads lead here.
  let opened = false;
  $effect(() => {
    if (!d || opened || !open) return;
    opened = true;
    if (d.groups.some((g) => g.name === open)) sheet = { group: open };
  });

  const groups = $derived(d ? ordered(d.groups) : []);
  const apps = $derived(d ? companyApps(d.apps) : []);
  const people = $derived(d ? peopleOf(d.users).filter((u) => !u.deleteAt) : []);
  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;

  // The table: a row per group, then the agents for whoever may read them.
  const CELL = { everyone: "all", direct: "yes", parent: "via" } as const;
  const rows = $derived.by((): RightsRow[] => {
    if (!d) return [];
    const of = (name: string) => people.filter((u) => u.groups.includes(name)).map(firstName);
    return [
      ...groups.map((g) => {
        const who = of(g.name);
        return { key: g.name, name: g.name, sub: who.length ? who.slice(0, 4).join(", ") + (who.length > 4 ? ` and ${who.length - 4} more` : "") : g.kind === "department" ? "its teams" : "nobody yet", cells: apps.map((a): Right => { const r = reach(a, g); return r ? CELL[r] : "no"; }) };
      }),
      ...(d.agents ?? []).map((ag) => ({ key: `agent/${ag.name}`, name: `Agent ${ag.name}`, sub: ag.kinds.join(", "), agent: true, cells: apps.map((a): Right => (ag.apps.includes("*") || ag.apps.includes(a.name) ? "yes" : "no")) })),
    ];
  });
  function exportList() {
    const head = ["", ...apps.map((a) => a.title || a.name)];
    const SAY: Record<Right, string> = { yes: "yes", via: "through its department", all: "everyone", no: "" };
    download("who-can-use-what.csv", csv([head, ...rows.map((r) => [r.name, ...r.cells.map((c) => SAY[c])])]));
  }

  // The agents' lanes (E-95, E-205, E-237): restarts and updates move per
  // agent; what the platform fixes stays where it is.
  let moving = $state("");
  let moveFailed = $state<{ error: unknown; again: () => void } | null>(null);
  async function setKind(kind: Kind, on: boolean) {
    moving = kind;
    moveFailed = null;
    try {
      for (const a of d?.agents ?? []) {
        const next = withKind(a.askFirst, kind, on);
        if (next.length !== (a.askFirst ?? []).length) must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: a.name } }, body: { askFirst: next } }));
      }
      await load();
    } catch (e) {
      moveFailed = { error: e, again: () => setKind(kind, on) };
      await load();
    } finally {
      moving = "";
    }
  }
  const FIXED = "Set by the platform";
  const cards = $derived.by((): LaneCard[] => {
    const agents = d?.agents ?? [];
    const kind = (key: Kind, t: string, note: string): LaneCard => {
      const s = asking(agents, key);
      const some = !s.alone && s.ask.length < agents.length ? ` (only ${s.ask.join(", ")} ${s.ask.length === 1 ? "asks" : "ask"})` : "";
      return { key, title: t, note: note + some, lane: s.alone ? 1 : 0, busy: moving === key, move: admin ? () => setKind(key, s.alone) : undefined };
    };
    return [
      kind("restart", "Restart an app", "when it hangs, or after a repair"),
      kind("update", "Update an app", "a new version, or a setting the app names safe; backed up first"),
      { key: "install", title: "Install from the catalog", note: "as the catalog has it; the undo removes it", lane: 1, fixed: `${FIXED}: a catalog app widens nothing` },
      { key: "delete", title: "Delete data or remove an app", note: "or bring an older backup back over today's", lane: -1, fixed: FIXED },
      { key: "money", title: "Spend money or reach outside", note: "a model provider, the budget, mail, domains", lane: -1, fixed: FIXED },
      { key: "rights", title: "Give anyone more rights", note: "who opens an app, what an agent may use", lane: -1, fixed: FIXED },
      { key: "settings", title: "Other settings", note: "the ones an app does not name safe", lane: -1, fixed: FIXED },
    ];
  });
  const alone = $derived(cards.filter((c) => c.lane === 1).length);
  const given = $derived((d?.agents ?? []).flatMap((a) => (a.rights ?? []).map((r) => ({ agent: a.name, r }))));
  let taking = $state("");
  async function takeBack(agent: string, tool: string, app: string) {
    taking = `${agent}/${tool}/${app}`;
    moveFailed = null;
    try {
      must(await api.DELETE("/v0/agents/{name}/rights/{tool}", { params: { path: { name: agent, tool }, query: app ? { app } : {} } }));
      await load();
    } catch (e) {
      moveFailed = { error: e, again: () => takeBack(agent, tool, app) };
    } finally {
      taking = "";
    }
  }

  // Signing in: one rule for everyone, changed here by admins.
  let len = $state<number>();
  let saving = $state(false);
  let policyFailed = $state<{ error: unknown; again: () => void } | null>(null);
  let policySaid = $state("");
  async function savePolicy(change: { secondFactorRequired?: boolean; passwordMinLength?: number }) {
    if (!d?.policy || saving) return;
    saving = true;
    policyFailed = null;
    try {
      const before = d.policy;
      const p = must(await api.PUT("/v0/login-policy", { body: { ...before, ...change } }));
      d.policy = p;
      len = undefined;
      policySaid =
        p.secondFactorRequired && !before.secondFactorRequired
          ? "A second factor is required now. Whoever has none sets one up at their next sign-in."
          : !p.secondFactorRequired && before.secondFactorRequired
            ? "A second factor is up to each person now. Those who have one keep it."
            : `New passwords need ${p.passwordMinLength} characters. Passwords already set stay until they change.`;
    } catch (e) {
      policyFailed = { error: e, again: () => savePolicy(change) };
    } finally {
      saving = false;
    }
  }
  const noFactor = $derived((d?.security?.noSecondFactor ?? []).map((n) => nameOf(d!.users.find((u) => u.username === n) ?? { username: n, name: n, groups: [], active: true })));
  const minLen = $derived(len ?? d?.policy?.passwordMinLength ?? 12);
  const signIn = $derived(people.filter((u) => u.active && !u.machine));
  const withCell = $derived(apps.filter((a) => !a.open));

  // The console roles this cell has a group for.
  const roles = $derived(d ? ROLES.map((r) => ({ r, g: d!.groups.find((g) => g.name === r.group) })).filter((x) => x.g) : []);
  const admins = $derived(d?.security?.admins.length ?? roles.find((x) => x.r.role === "admin")?.g?.members.length ?? 0);

  const head = $derived(
    !d ? null
    : groups.length ? { title: `${groups.length === 1 ? "One group decides" : `${groups.length} groups decide`} who may use what.`, sub: `Whoever joins gets the rights of their group.${d.agents ? " Agents have rules of their own." : ""}` }
    : { title: "Everyone may use every app.", sub: "There is no group yet. Make one to open an app to some people only." },
  );
  const last = $derived(d?.actions?.find((a) => a.action !== "warnAdmins" && (a.targets.some((t) => t.startsWith("group/")) || ["setAccess", "setLoginPolicy", "createSSOClient", "updateSSOClient", "removeSSOClient", "updateAgent", "takeAgentRight"].includes(a.action))));
  // Names people know: a person's name, a role's word, an app's title.
  const targetName = (t: string) => {
    const [k, n = ""] = t.split(/\/(.*)/s);
    if (k === "user") return d?.users.find((u) => u.username === n)?.name || n;
    if (k === "app") return d?.apps.find((a) => a.name === n)?.title || n;
    const role = ROLES.find((r) => r.group === n);
    return role ? `the ${role.label.toLowerCase()}s` : n;
  };
  const lastText = $derived(last ? `Last here: ${said(last.action).toLowerCase().replace(/^./, (x) => x.toUpperCase())}${last.targets.length ? ` for ${last.targets.map(targetName).join(", ")}` : ""}, by ${who(last)}, ${ago(last.startedAt)}` : "");
</script>

{#if failed && !d}
  <Head title="Who may do what" />
  <div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>
{:else if !d || !head}
  <Head title="Looking at who may do what …" />
{:else}
  <Head title={head.title} sub={head.sub} />
  {#if failed}<div class="dwrap note"><Failure error={failed} onretry={load} /></div>{/if}
  {#if lost.length}<p class="dwrap missed">I could not read {lostWords(lost)} just now. <button class="lk" onclick={load}>Try again</button></p>{/if}

  <div class="dh">
    <span class="ct"><Icon name="team" /><span>Who can use what</span></span>
    <span class="dh-r">
      {#if admin}<button class="b sm" onclick={() => (sheet = { newGroup: true })}><Icon name="plus" />New group</button>{/if}
      {#if rows.length && apps.length}<button class="b sm" onclick={exportList}><Icon name="files" />Export as a list</button>{/if}
    </span>
  </div>
  <div class="dwrap">
    <section class="dsec rtab">
      {#if apps.length && rows.length}
        <RightsGrid apps={apps.map((a) => ({ name: a.name, title: a.title || a.name, mark: mark(logoKeys(a)) }))} {rows} onrow={(k) => (sheet = { group: k })} oncell={(row, app) => (sheet = { app, start: admin ? row : undefined })} />
        <p class="legend"><span><i class="yes"></i>opens it</span><span><i class="via"></i>through its department</span><span><i class="all"></i>open to everyone</span>{#if admin}<span>Tap a dot to change who may open that app.</span>{/if}</p>
      {:else if !apps.length}
        <p class="none">No company app yet. Once one runs, this shows who may open it.</p>
      {:else}
        <p class="none">No group yet: every app opens to everyone with an account.{#if admin} <button class="lk" onclick={() => (sheet = { newGroup: true })}>Make the first group</button>{/if}</p>
      {/if}
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Should someone be allowed more?" sub="Tell me who needs what. I show you what changes before it counts." placeholder="Who needs what?" about="Access" suggest={[...(apps[0] ? [`Who can open ${apps[0].title || apps[0].name}?`] : []), "Someone needs another app", ...(d.agents ? ["What may the agents do alone?"] : [])]} />

    {#if d.agents}
      <Section icon="todo" title="What agents do alone" statement={alone === 1 ? "One thing they do alone" : `${alone} things they do alone`} caption={admin ? "Move a task to the other lane when agents should do more or less on their own." : "What the agents do on their own, and where they ask."} wide>
        {#if moveFailed}<Failure error={moveFailed.error} onretry={moveFailed.again} />{/if}
        <RuleLanes {cards} />
        {#if given.length}
          <span class="cap2 lg">Rights you gave agents for good</span>
          {#each given as { agent, r } (`${agent}/${r.tool}/${r.app}`)}
            <Row icon="key" title={rightDoes({ tool: r.tool, app: r.app }, title)} note="Agent {agent}, given by {r.by} {ago(r.at)}">
              {#snippet trail()}{#if admin}<button class="b sm" disabled={taking === `${agent}/${r.tool}/${r.app}`} onclick={() => takeBack(agent, r.tool, r.app)}>Take back</button>{/if}{/snippet}
            </Row>
          {/each}
        {/if}
      </Section>
    {/if}

    {#if d.policy}
      {@const p = d.policy}
      <Section icon="login" title="Signing in" statement="One account for everything" caption="People sign in once, then their apps are open. Whoever leaves loses every way in with one lock." wide>
        <SignInPath people={signIn.map((u) => ({ initials: initials(nameOf(u)), name: nameOf(u) }))} account="a password of at least {p.passwordMinLength} characters, a second factor {p.secondFactorRequired ? 'required' : 'recommended'}" apps={withCell.map((a) => ({ title: a.title || a.name, mark: mark(logoKeys(a)) }))} />
        {#if policySaid}<p class="said" role="status"><Icon name="check" size={14} />{policySaid}</p>{/if}
        {#if policyFailed}<Failure error={policyFailed.error} onretry={policyFailed.again} />{/if}
        <div class="two">
        <Row icon="shield" title="Second factor" note={p.secondFactorRequired ? (noFactor.length ? `required: ${noFactor.join(", ")} set one up at the next sign-in` : "required, and everyone has one") : noFactor.length ? `recommended: ${noFactor.join(", ")} sign in with a password alone` : "recommended, and everyone has one"}>
          {#snippet trail()}
            {#if admin}<Seg bind:value={() => (p.secondFactorRequired ? "on" : "off"), (v) => savePolicy({ secondFactorRequired: v === "on" })} options={[["off", "Recommended"], ["on", "Required"]]} label="Second factor" />{/if}
          {/snippet}
        </Row>
        <Row icon="lock" title="New passwords" note={`at least ${p.passwordMinLength} characters; passwords already set stay until they change`}>
          {#snippet trail()}
            {#if admin}
              <Stepper value="{minLen} characters" label="Password length" down={() => (len = Math.max(8, minLen - 1))} up={() => (len = Math.min(128, minLen + 1))} min={minLen <= 8} max={minLen >= 128} />
              {#if len !== undefined && len !== p.passwordMinLength}<button class="b p sm" disabled={saving} onclick={() => savePolicy({ passwordMinLength: len })}>Save</button>{/if}
            {/if}
          {/snippet}
        </Row>
        </div>
      </Section>
    {/if}

    {#if roles.length}
      <Section icon="home" title="Console roles" statement={admins === 1 ? "One admin runs the cell" : `${admins} admins run the cell`} caption="A role decides what someone sees in this console. Everyone else sees only their apps.">
        {#each roles as { r, g } (r.group)}
          {@const us = people.filter((u) => g!.members.includes(u.username))}
          <Row icon={r.role === "admin" ? "key" : r.role === "manager" ? "todo" : "eye"} title="{r.label}s" note={r.says}>
            {#snippet trail()}<button class="lk" onclick={() => (sheet = { group: r.group })}>{us.length ? us.slice(0, 2).map(firstName).join(", ") + (us.length > 2 ? ` +${us.length - 2}` : "") : "nobody"} ›</button>{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if d.sso}<Sso {d} {admin} onchanged={load} />{/if}

    {#if lastText}<Last text={lastText} href="/audit" label="access" />{/if}
  </div>
{/if}

{#if d && sheet}
  {@const s = sheet}
  {#if "group" in s}
    {@const g = d.groups.find((x) => x.name === s.group)}
    {#if g}
      <Sheet title={g.name} icon="team" onclose={() => (sheet = null)}>
        <GroupSheet {g} {d} {admin} me={me.username} onchanged={load} />
      </Sheet>
    {/if}
  {:else if "app" in s}
    {@const a = d.apps.find((x) => x.name === s.app)}
    {#if a}
      <Sheet title="Who may open {a.title || a.name}" icon="key" page="/apps/{encodeURIComponent(a.name)}" onclose={() => (sheet = null)}>
        {#key a.name}<AppAccess {a} {d} {admin} start={s.start} onchanged={load} />{/key}
      </Sheet>
    {/if}
  {:else}
    <Sheet title="New group" icon="plus" onclose={() => (sheet = null)}>
      <GroupSheet {d} {admin} onchanged={load} oncreated={(name) => (sheet = { group: name })} />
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
  .rtab {
    padding: var(--s3) var(--s5);
  }
  .none {
    margin: var(--s3) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    margin: var(--s3) 0 var(--s2);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .legend i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ink);
  }
  .legend i.via {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .legend i.all {
    background: color-mix(in oklch, var(--ink) 35%, transparent);
  }
  .cap2.lg {
    margin: var(--s5) 0 4px;
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 8px;
    font-size: var(--t-sm);
  }
  /* Narrow: what one can do goes under the row instead of squeezing it. */
  @container sec (max-width: 480px) {
    .two :global(.prow) {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .two :global(.prow .tr) {
      grid-column: 2;
      justify-self: start;
      flex-wrap: wrap;
    }
  }
</style>
