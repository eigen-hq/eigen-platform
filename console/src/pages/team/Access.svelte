<script lang="ts">
  // Access (E-552, E-577): who may open what, as the company's floor with
  // its rooms, changed by a tap on an app and then on a room. Under it what
  // agents do alone, the two locks of signing in, who decides here, and
  // what else uses the cell's accounts. For admins and auditors; an auditor
  // reads it all and changes nothing.
  import { api, must } from "../../lib/api/client";
  import { csv, download } from "../../lib/csv";
  import { prefs } from "../../lib/prefs.svelte";
  import { visit } from "../../lib/visit";
  import { companyApps, firstName, initials, nameOf, ordered, peopleOf, reach, ROLES } from "../../lib/team";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import type { PageProps } from "../page";
  import Alone from "./Alone.svelte";
  import Board from "./Board.svelte";
  import { didOf, lastSaid, lostWords, readTeam, type TeamData } from "./data";
  import GroupSheet from "./GroupSheet.svelte";
  import Invite from "./Invite.svelte";
  import Roles from "./Roles.svelte";
  import SignIn from "./SignIn.svelte";
  import Sso from "./Sso.svelte";

  let { admin, me, open }: PageProps = $props();

  let d = $state<TeamData | null>(null);
  let failed = $state<unknown>(null);
  let lost = $state<string[]>([]);
  async function load(from = api) {
    try {
      const r = await readTeam(admin, ["security", "policy", "agents", "actions", "sso"], from);
      d = r.d;
      lost = r.lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const reload = visit(load);
  $effect(() => {
    reload.run();
    const t = setInterval(reload.run, 30000);
    return () => (clearInterval(t), reload.stop());
  });
  // Nothing on Access waits for anyone: its tab carries no dot.
  $effect(() => dots.set("/access", undefined));

  let sheet = $state<{ group: string } | "new" | "script" | null>(null);
  // A group that went says so on the page, where its sheet was.
  let removedSaid = $state("");
  function removed(said: string) {
    sheet = null;
    removedSaid = said;
    void load();
  }
  // /access/<group> opens that group, as the org chart's heads lead here.
  let opened = false;
  $effect(() => {
    if (!d || opened || !open) return;
    opened = true;
    if (d.groups.some((g) => g.name === open)) sheet = { group: open };
  });

  const apps = $derived(d ? companyApps(d.apps) : []);
  const people = $derived(d ? peopleOf(d.users).filter((u) => !u.deleteAt && !u.machine) : []);
  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const all = $derived(apps.filter((a) => !a.open && !a.firstSignIn.pending && !a.groups.length).length);
  const some = $derived(apps.filter((a) => !a.open && !a.firstSignIn.pending && a.groups.length).length);

  // Every group and agent with every app, for whoever needs it as a table.
  function exportList() {
    const SAY = { everyone: "everyone", direct: "yes", parent: "through its department" } as const;
    const rows = [
      ...ordered(d!.groups).map((g) => [g.name, ...apps.map((a) => { const r = reach(a, g); return r ? SAY[r] : ""; })]),
      ...(d!.agents ?? []).map((ag) => [`Agent ${ag.name}`, ...apps.map((a) => (ag.apps.includes("*") || ag.apps.includes(a.name) ? "yes" : ""))]),
    ];
    download("who-can-use-what.csv", csv([["", ...apps.map((a) => a.title || a.name)], ...rows]));
  }

  // An app to start the board with in hand, when a proposal says so.
  let lifted = $state<{ app: string; n: number }>();
  const setFactor = async (on: boolean) => {
    must(await api.PUT("/v0/login-policy", { body: { ...d!.policy!, secondFactorRequired: on } }));
    await load();
  };
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    if (!d || !admin) return [];
    const bare = people.filter((u) => d!.security?.noSecondFactor.includes(u.username));
    const gone = apps.find((a) => !a.open && !a.firstSignIn.pending && a.groups.length && !a.groups.some((g) => d!.groups.some((x) => x.name === g)));
    const admins = d.security?.admins ?? [];
    const loose = people.find((u) => u.active && !ordered(d!.groups).some((g) => g.members.includes(u.username)));
    return [
      !!d.policy && !d.policy.secondFactorRequired && bare.length > 0 && {
        key: `factor-${bare.length}`,
        say: `${bare.length > 1 ? plural(bare.length, "person", "people") : bare[0]!.username === me.username ? "You" : firstName(bare[0]!)} can get in with a password alone.`,
        why: "Then one stolen password opens every app. A second lock is set up at the next sign-in.",
        yes: "Require a second factor",
        run: async () => (await setFactor(true), { said: "Two locks from now on, for everyone.", undo: () => setFactor(false) }),
      },
      !!gone && { key: `gone-${gone.name}`, say: `Nobody can open ${gone.title || gone.name}.`, why: "The group it was for is gone.", yes: "Let someone in", open: () => (lifted = { app: gone.name, n: (lifted?.n ?? 0) + 1 }) },
      admins.length === 1 && people.length > 1 && { key: "one-admin", say: `Only ${firstName(people.find((u) => u.username === admins[0]) ?? { username: admins[0]!, name: "", groups: [], active: true })} can decide here.`, why: "Nobody else can, when they are ill or away.", yes: "Add a second admin", open: () => (sheet = { group: "cell-admins" }) },
      !!loose && ordered(d.groups).length > 0 && { key: `loose-${loose.username}`, say: `${firstName(loose)} is in no group yet.`, why: `So ${firstName(loose)} opens only what everyone opens.`, yes: "Pick a group", href: `/team/${encodeURIComponent(loose.username)}` },
    ];
  });

  const mine = $derived((d?.actions ?? []).filter((a) => a.action !== "warnAdmins" && (a.targets.some((t) => t.startsWith("group/")) || ["setAccess", "setLoginPolicy", "createSSOClient", "updateSSOClient", "removeSSOClient", "updateAgent", "takeAgentRight"].includes(a.action))));
</script>

{#if failed && !d}
  <Head title="Who may do what" />
  <div class="dwrap dtop"><Failure error={failed} onretry={() => load()} /></div>
{:else if !d}
  <Waiting title="Looking at who may do what" />
{:else}
  <Head title={some ? `${plural(all, "app")} for everyone, ${some} for some.` : apps.length ? "Everyone may open every app." : "No app to open yet."} />
  {#if failed}<div class="dwrap note"><Failure error={failed} onretry={() => load()} /></div>{/if}
  {#if removedSaid}<p class="dwrap said" role="status"><Icon name="check" size={14} />{removedSaid}</p>{/if}
  {#if lost.length}<p class="dwrap missed">I could not read {lostWords(lost)} just now. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}

  <div class="dh">
    <span class="ct"><Icon name="team" /><span>Who can use what</span></span>
    {#if apps.length}<button class="b sm" onclick={exportList}><Icon name="files" />Export as a list</button>{/if}
  </div>
  <div class="dwrap">
    <section class="dsec">
      {#key lifted?.n}<Board {d} {admin} start={lifted?.app} ongroup={(name) => (sheet = { group: name })} onnew={() => (sheet = "new")} onchanged={() => load()} />{/key}
    </section>
  </div>

  <div class="dgrid">
    <Offers about="Access" {offers} />
    <AskBand title="Should someone be allowed more?" sub="" placeholder="Sales may use the CRM too" about="Access" suggest={[...(apps[0] ? [`Who can open ${apps[0].title || apps[0].name}?`] : []), "Someone needs another app", ...(d.agents ? ["What may the agents do alone?"] : [])]} />
    {#if d.agents?.length}<Alone {d} {admin} {title} deciders={people.filter((u) => u.active && u.groups.includes("cell-admins")).map((u) => initials(nameOf(u)))} onchanged={() => load()} />{/if}
    {#if d.policy}<SignIn {d} {admin} people={people.filter((u) => u.active)} apps={apps.filter((a) => !a.open)} />{/if}
    {#if d.groups.some((g) => ROLES.some((r) => r.group === g.name))}<Roles groups={d.groups} {people} onpick={(g) => (sheet = { group: g })} />{/if}
    {#if d.sso}<Sso {d} {admin} {people} onscript={admin && (prefs.tech || d.users.some((u) => u.machine)) ? () => (sheet = "script") : undefined} onchanged={() => load()} />{/if}
    {#if mine[0]}<Last text="Last here: {lastSaid(mine[0], d)}" href="/audit" label="access" did={didOf(mine)} />{/if}
  </div>
{/if}

{#if d && sheet === "new"}
  <Sheet title="New group" icon="plus" onclose={() => (sheet = null)}>
    <GroupSheet {d} {admin} onchanged={() => load()} oncreated={(name) => (sheet = { group: name })} />
  </Sheet>
{:else if d && sheet === "script"}
  <Sheet title="New account for a script" icon="tools" onclose={() => (sheet = null)}><Invite {d} script onchanged={() => load()} /></Sheet>
{:else if d && sheet && typeof sheet === "object"}
  {@const g = d.groups.find((x) => x.name === (sheet as { group: string }).group)}
  {#if g}
    <Sheet title={ROLES.find((r) => r.group === g.name)?.label.concat("s") ?? g.name} icon="team" onclose={() => (sheet = null)}>
      <GroupSheet {g} {d} {admin} me={me.username} onchanged={() => load()} onopen={(name) => (sheet = { group: name })} onremoved={removed} />
    </Sheet>
  {/if}
{/if}

<style>
  .said {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .note {
    margin-top: var(--s3);
  }
</style>
