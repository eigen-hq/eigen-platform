<script lang="ts">
  // Access (E-552, E-577): who may open what, as the company's floor with
  // its rooms, changed by a tap on an app and then on a room. Under it what
  // agents do alone, the two locks of signing in, who decides here, and
  // what else uses the cell's accounts. For admins and auditors; an auditor
  // reads it all and changes nothing.
  import { ownOf } from "../../lib/access";
  import { api, must } from "../../lib/api/client";
  import { csv, download } from "../../lib/csv";
  import { slugOf } from "../../lib/groupname";
  import { prefs } from "../../lib/prefs.svelte";
  import { upToDate } from "../../lib/visit.svelte";
  import { appsOf, companyApps, firstName, guestsOf, initials, nameOf, ordered, reach, staffOf, ROLES, type App } from "../../lib/team";
  import { changedSaid, setRules } from "../../lib/signinrule";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import More from "../../ds/page/More.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import { itemPath } from "../../lib/route";
  import type { PageProps } from "../page";
  import Alone from "./Alone.svelte";
  import Board from "./Board.svelte";
  import { didOf, lastSaid, lostWords, readTeam, type TeamData } from "./data";
  import GroupSheet from "./GroupSheet.svelte";
  import Invite from "./Invite.svelte";
  import Roles from "./Roles.svelte";
  import SignIn from "./SignIn.svelte";
  import Sso from "./Sso.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";

  let { admin, me, open, onnavigate }: PageProps = $props();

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
  upToDate(load, { every: 30000 });
  // Nothing on Access waits for anyone: its tab carries no dot.
  $effect(() => dots.set("/access", undefined));

  // A group by the address, the others here.
  let sheet = $state<"new" | "script" | null>(null);
  const show = (group = "") => ((sheet = null), onnavigate(group ? itemPath("/access", group) : "/access"));
  // A group that went says so on the page, where its sheet was.
  let removedSaid = $state("");
  function removed(said: string) {
    show();
    removedSaid = said;
    void load();
  }

  const apps = $derived(d ? companyApps(d.apps) : []);
  const people = $derived(d ? staffOf(d.users) : []);
  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const all = $derived(apps.filter((a) => !a.open && !a.firstSignIn.pending && !a.groups.length).length);
  const some = $derived(apps.filter((a) => !a.open && !a.firstSignIn.pending && a.groups.length).length);

  // The title over the board names its file too.
  const WHO = "Who can use what";
  // Every group, every single person, everyone from outside and every agent with every app, for whoever needs it as a table.
  function exportList() {
    const SAY = { everyone: "everyone", direct: "yes", parent: "through its department" } as const;
    const alone = (a: App, u: string) => ownOf(a, d!.groups)?.members.includes(u);
    const rows = [
      ...ordered(d!.groups).map((g) => [g.title, ...apps.map((a) => { const r = reach(a, g); return r ? SAY[r] : ""; })]),
      ...staffOf(d!.users).filter((u) => apps.some((a) => alone(a, u.username))).map((u) => [`${nameOf(u)} (one by one)`, ...apps.map((a) => (a.open ? "everyone" : alone(a, u.username) ? "yes" : ""))]),
      ...guestsOf(d!.users).map((u) => { const may = new Set(appsOf(u, d!.apps, d!.groups).map((a) => a.name)); return [`${nameOf(u)} (from outside)`, ...apps.map((a) => (a.open ? "everyone" : may.has(a.name) ? "yes" : ""))]; }),
      ...(d!.agents ?? []).map((ag) => [`Agent ${ag.name}`, ...apps.map((a) => (ag.apps.includes("*") || ag.apps.includes(a.name) ? "yes" : ""))]),
    ];
    download(`${slugOf(WHO)}.csv`, csv([["", ...apps.map((a) => a.title || a.name)], ...rows]));
  }

  // An app to start the board with in hand, when a proposal says so.
  let lifted = $state<{ app: string; n: number }>();
  const setFactor = async (on: boolean) => {
    await setRules({ ...d!.policy!, secondFactorRequired: on });
    await load();
  };
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    if (!d || !admin) return [];
    const bare = people.filter((u) => d!.security?.noSecondFactor.includes(u.username));
    const gone = apps.find((a) => !a.open && !a.firstSignIn.pending && a.groups.length && !a.groups.some((g) => d!.groups.some((x) => x.name === g)));
    const admins = d.security?.admins ?? [];
    const loose = people.find((u) => u.active && u.username !== me.username && !d!.groups.some((g) => !g.platform && g.members.includes(u.username)));
    const moved = changedSaid(d.policy, d.users);
    return [
      !!moved && {
        ...moved,
        run: async () => {
          const was = d!.policy!.changed!.was, now = d!.policy!;
          await setRules(was);
          await load();
          return { said: moved.said, undo: moved.settable ? async () => (await setRules(now), await load()) : undefined };
        },
      },
      !moved && !!d.policy && !d.policy.secondFactorRequired && bare.length > 0 && {
        key: `factor-${bare.length}`,
        say: `${bare.length > 1 ? plural(bare.length, "person", "people") : bare[0]!.username === me.username ? "You" : firstName(bare[0]!)} can get in with a password alone.`,
        why: "Then one stolen password opens every app. A second lock is set up at the next sign-in.",
        yes: "Require two-factor sign-in",
        run: async () => (await setFactor(true), { said: "Two locks from now on, for everyone.", undo: () => setFactor(false) }),
      },
      !!gone && { key: `gone-${gone.name}`, say: `Nobody can open ${gone.title || gone.name}.`, why: "The group it was for is gone.", yes: "Give someone access", open: () => (lifted = { app: gone.name, n: (lifted?.n ?? 0) + 1 }) },
      admins.length === 1 && people.length > 1 && { key: "one-admin", say: `Only ${firstName(people.find((u) => u.username === admins[0]) ?? { username: admins[0]!, name: "", groups: [], active: true })} can decide here.`, why: "Nobody else can, when they are ill or away.", yes: "Add a second admin", open: () => show("cell-admins") },
      !!loose && some > 0 && ordered(d.groups).length > 0 && { key: `loose-${loose.username}`, say: `${firstName(loose)} is in no group yet.`, why: `So ${firstName(loose)} opens only what everyone opens.`, yes: "Pick a group", href: `/team/${encodeURIComponent(loose.username)}` },
    ];
  });

  const mine = $derived((d?.actions ?? []).filter((a) => a.action !== "warnAdmins" && (a.targets.some((t) => t.startsWith("group/")) || ["setAccess", "setLoginPolicy", "createSSOClient", "updateSSOClient", "removeSSOClient", "updateAgent", "takeAgentRight"].includes(a.action))));
</script>

{#if failed && !d}
  <Unread what="who may do what" error={failed} onretry={() => load()} />
{:else if !d}
  <Waiting title="Looking at who may do what" />
{:else}
  <Head title={some ? `${plural(all, "app")} for everyone, ${some} for some.` : apps.length ? "Everyone may open every app." : "No app to open yet."} />
  {#if failed}<div class="dwrap note"><Failure error={failed} onretry={() => load()} /></div>{/if}
  {#if removedSaid}<div class="dwrap"><Notice>{removedSaid}</Notice></div>{/if}
  {#if lost.length}<p class="dwrap missed">I could not read {lostWords(lost)} just now. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}

  <Front>
    {#snippet side()}{#if d}
      <Offers about="Access" {offers} />
      {#if !phone.current}{@render rules()}{/if}
    {/if}{/snippet}
    {#snippet asks()}{#if d}
      <AskBand
        title="Should someone be allowed more?"
        placeholder="Sales may use the CRM too"
        about="Access"
        deeds={admin ? [
          (d.security?.admins ?? []).length > 0 && { icon: "key", label: "Add an admin", go: () => show("cell-admins") },
        ] : []}
        suggest={[...(apps[0] ? [`Who can open ${apps[0].title || apps[0].name}?`] : []), ...(d.agents ? ["What may the agents do alone?"] : [])]}
      />
    {/if}{/snippet}
    {#if phone.current}
      <div class="dwrap folk"><Board {d} {admin} ongroup={show} onnew={() => (sheet = "new")} onchanged={() => load()} /></div>
    {:else}
        <section class="dsec"><Fence>
      <div class="ch">
        <span class="ct"><Icon name="team" /><h2>{WHO}</h2></span>
        {#if apps.length}<button class="b sm" onclick={exportList}><Icon name="files" />Export as a list</button>{/if}
      </div>
          {#key lifted?.n}<Board {d} {admin} start={lifted?.app} ongroup={show} onnew={() => (sheet = "new")} onchanged={() => load()} />{/key}
        </Fence></section>
    {/if}
  </Front>

  <div class="dgrid">
    {#if !phone.current}{@render alonePart()}{/if}
    {#if phone.current}{@render rules()}{/if}
    {#if mine[0]}<Last text="Last here: {lastSaid(mine[0], d)}" href="/audit" label="access" did={didOf(mine)} />{/if}
  </div>
{/if}

{#snippet alonePart()}{#if d}
    {#if d.agents?.length}<Alone {d} {admin} {title} deciders={people.filter((u) => u.active && u.groups.includes("cell-admins")).map((u) => initials(nameOf(u)))} onchanged={() => load()} />{/if}{/if}{/snippet}
{#snippet rules()}{#if d}
    <More
      title="Rules and other ways in"
      wide
      lines={[
        phone.current && !!d.agents?.length && { key: "alone", icon: "robot", name: "What agents do alone", is: "all that can be undone", body: alonePart, wide: true },
        !!d.policy && { key: "sign-in", icon: "login", name: "Signing in", is: d.policy.secondFactorRequired ? "password and phone" : "password alone is enough", tone: d.policy.secondFactorRequired ? undefined : "warn", body: signingIn, wide: true },
        d.groups.some((g) => ROLES.some((r) => r.group === g.name)) && { key: "roles", icon: "home", name: "Console roles", is: plural((d.groups.find((g) => g.name === "cell-admins")?.members ?? []).filter((m) => people.some((u) => u.username === m)).length, "admin"), body: roles },
        !!d.sso && { key: "services", icon: "globe", name: "Other services", is: d.sso.length ? `${d.sso.length} with your accounts` : "none yet", body: services },
      ]}
    />
{/if}{/snippet}
{#snippet signingIn()}{#if d}<SignIn {d} {admin} people={people.filter((u) => u.active)} apps={apps.filter((a) => !a.open)} />{/if}{/snippet}
{#snippet roles()}{#if d}<Roles groups={d.groups} {people} onpick={show} />{/if}{/snippet}
{#snippet services()}{#if d}<Sso {d} {admin} {people} onscript={admin && (prefs.tech || d.users.some((u) => u.machine)) ? () => (sheet = "script") : undefined} onchanged={() => load()} />{/if}{/snippet}

{#if d && sheet === "new"}
  <Sheet title="New group" icon="plus" onclose={() => (sheet = null)}>
    <GroupSheet {d} {admin} onchanged={() => load()} oncreated={show} />
  </Sheet>
{:else if d && sheet === "script"}
  <Sheet title="New account for a script" icon="tools" onclose={() => (sheet = null)}><Invite {d} script onchanged={() => load()} /></Sheet>
{:else if d && open}
  {@const g = d.groups.find((x) => x.name === open)}
  {#if g}
    <Sheet title={ROLES.find((r) => r.group === g.name)?.all ?? g.title} icon="team" onclose={() => show()}>
      <GroupSheet {g} {d} {admin} me={me.username} onchanged={() => load()} onopen={show} onremoved={removed} />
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
</style>
