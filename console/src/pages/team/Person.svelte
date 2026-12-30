<script lang="ts">
  // One person, one click deeper (E-552, E-577): their ways in as keys on a
  // ring, each with its help right there (a link to a new password, a lost
  // second factor, signing them out), the apps they open, their groups to
  // tap, and a guided goodbye. Someone from outside (E-939) has the apps they
  // were let in to, to tap, and the day it ends instead. An auditor reads it
  // all and changes nothing.
  import { untrack } from "svelte";
  import { savePersonData } from "../../lib/save";
  import { api, isForbidden, must } from "../../lib/api/client";
  import { imageKey, logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { andList } from "../../lib/deploy";
  import { AGENTS, appsOf, firstName, GUESTS, letsIn, marks, nameOf, ROLES, roleOf, swayed, swayWords, teamsOf, uninvited, untilWords, type User } from "../../lib/team";
  import { bytes } from "../../lib/change";
  import { plural } from "../../lib/text";
  import { ago, localTimes, whenAt } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import type { TeamData } from "./data";
  import AppPick from "./AppPick.svelte";
  import Inside from "./Inside.svelte";
  import Goodbye from "./Goodbye.svelte";
  import Secret from "./Secret.svelte";
  import Until from "./Until.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { groupName } from "../../lib/groupname";

  let { u, d, admin, me, leaves = false, onchanged, onnavigate }: { /** Opens with the way out, for who came to do that. */ leaves?: boolean; u: User; d: TeamData; admin: boolean; me: string; onchanged: () => Promise<void>; onnavigate: (href: string) => void } = $props();

  const first = $derived(firstName(u));
  const stands = $derived(marks(u, d.security, undefined, d.revoking));
  const role = $derived(roleOf(u));
  // A group opens its apps to someone from outside, too: shown where they are in one, to take back.
  const groups = $derived(teamsOf(d.groups).filter((g) => !u.guest || u.groups.includes(g.name)));
  const opens = $derived(appsOf(u, d.apps, d.groups));
  // Where nobody opens their own part after them (E-627): said while they can still share it.
  const sealed = $derived(opens.filter((a) => a.sealed).map((a) => a.usedFor || a.title || a.name));
  const named = $derived(u.apps ?? []);
  const may = $derived([...d.apps.filter((a) => named.includes(a.name)), ...letsIn(d.apps).filter((a) => !named.includes(a.name)).sort((a, b) => (a.title || a.name).localeCompare(b.title || b.name))]);
  const self = $derived(u.username === me);
  const noFactor = $derived(!!d.security?.noSecondFactor.includes(u.username));
  const box = $derived(d.boxes?.mailboxes.find((m) => m.name === u.username));
  const waits = $derived(!!u.invite && u.invite.state !== "accepted" && !u.machine);
  // The roles this cell has a group for, so a pick lands somewhere; least rights first.
  const roles = $derived([...ROLES].reverse().filter((r) => d.groups.some((g) => g.name === r.group)));
  const day = (iso?: string) => (iso ? new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" }) : "");
  const called = (name = "") => {
    const x = d.users.find((x) => x.username === name);
    return x ? nameOf(x) : name;
  };
  const DAYS = 20;
  const left = $derived(u.deleteAt ? Math.max(0, Math.ceil((Date.parse(u.deleteAt) - Date.now()) / 864e5)) : 0);

  let busy = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let said = $state("");
  let secret = $state<{ label: string; value: string; note: string } | null>(null);
  // Whose password was ended just now.
  let ended = $state("");
  let confirm = $state<"" | "factor" | "lock" | "delete" | "withdraw" | "script" | "password" | "end" | "here" | "outside">("");
  let leaving = $state(untrack(() => leaves && admin && !u.leave && !u.guest && u.username !== me));
  let edit = $state<{ name: string; email: string } | null>(null);

  // Where they are signed in right now: each open sign-in with what it opened.
  type S = import("../../lib/api/schema").components["schemas"];
  type Session = S["Session"];
  let sessions = $state<Session[]>([]);
  let sessionsFailed = $state<unknown>(null);
  let reread = $state(0);
  $effect(() => {
    void reread;
    sessions = [];
    sessionsFailed = null;
    if (!admin || u.machine || !u.active || !u.lastLogin) return;
    let gone = false;
    api
      .GET("/v0/users/{name}/sessions", { params: { path: { name: u.username } } })
      .then((r) => !gone && (sessions = must(r)))
      // A superuser's sign-ins are the identity's own business (403): the sheet goes without.
      .catch((e) => !gone && !isForbidden(e) && (sessionsFailed = e));
    return () => {
      gone = true;
    };
  });
  const appOf = (name: string) => d.apps.find((a) => a.name === name);
  const opened = (s: Session) => [...(s.console ? ["Console"] : []), ...(s.start ? ["Start page"] : []), ...(s.terminal ? ["Terminal"] : []), ...s.apps.map((a) => appOf(a)?.title || a)];
  const CONSOLE = { url: "/favicon.svg" };

  const p = () => ({ params: { path: { name: u.username } } });
  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    failed = null;
    secret = null;
    try {
      said = await run();
      confirm = "";
      reread++;
      moment.show("happy");
      await onchanged();
    } catch (e) {
      failed = { error: e, again: () => act(key, run) };
      moment.show("sorry");
    } finally {
      busy = "";
    }
  }

  // A link to set a new password: mailed where there is an address and a
  // mail server, else a one-time password to hand over, shown only now.
  const invite = async (before = "") => sent(must(await api.POST("/v0/users/{name}/invite", p())), before);
  function sent(inv: S["Invite"], before: string): string {
    if (inv.mailed) return `${before}The link is on its way to ${u.email}.`;
    if (!inv.password) throw new Error("The invite came back without a one-time password.");
    secret = { label: `One-time password for ${first}`, value: inv.password, note: `Give it only to ${first}, with ${inv.link}. It works once.` };
    return `${before}No mail went out: hand this over.`;
  }
  const later = (waits?: boolean) => (waits ? " Their mail passwords end once the mail server answers again." : "");

  const sendLink = () => act("invite", () => invite());
  // Someone else may know it: the old one is dead before the new one is on its way (E-930).
  const endPassword = () =>
    act("password", async () => {
      const inv = must(await api.POST("/v0/users/{name}/password", p()));
      ended = u.username;
      return sent(inv, "The old password is dead. ");
    });
  const resetFactor = () =>
    act("factor", async () => {
      const r = must(await api.DELETE("/v0/users/{name}/authenticators", p()));
      if (!r.removed) return `${first} had no phone connected.${later(r.mailRevoking)}`;
      // The password ended with the devices: a new link is the way back.
      return invite(`${plural(r.removed, "device")} removed.${later(r.mailRevoking)} `);
    });
  const signOut = () =>
    act("sessions", async () => {
      const r = must(await api.DELETE("/v0/users/{name}/sessions", p()));
      return `${first} is signed out (${plural(r.ended, "session")}). What agents do for them in apps waits until they write again. Apps keep their own sessions until they run out.`;
    });
  const lock = () =>
    act("lock", async () => {
      const r = must(await api.POST("/v0/users/{name}/lock", p()));
      return `${first} is locked.${later(r.mailRevoking)}`;
    });
  const unlock = () =>
    act("unlock", async () => {
      must(await api.POST("/v0/users/{name}/unlock", p()));
      return u.deleteAt ? `${first} is back.` : `${first} can sign in again.`;
    });
  // Before the date they stay; after it, only what is left undone ends.
  const stays = () =>
    act("stays", async () => {
      must(await api.DELETE("/v0/users/{name}/leave", p()));
      return u.deleteAt ? `${first}'s mailbox stays as it is.` : `${first} stays. Nothing closes.`;
    });
  const deleteNow = () =>
    act("delete", async () => {
      const gone = must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username }, query: { now: true, ...(box && u.mailboxGoes ? { mailbox: true } : {}) } } }));
      return `${nameOf(u)} is deleted, for good.${later(gone?.mailRevoking)}`;
    });
  // They cannot take it themselves any more (E-1261).
  const takeData = () => act("data", async () => `${await savePersonData(u.username)} is in your downloads. Hand it to ${first}: what only ${first} may read is not in it.`);
  const removeScript = () =>
    act("script", async () => {
      must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username } } }));
      return `${nameOf(u)} is removed.`;
    });
  // A question that opens below the fold comes into view, or the click seems to do nothing.
  const seen = (el: HTMLElement) => el.scrollIntoView({ block: "center", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" });
  // An invitation nobody took up goes with its account: nothing of theirs is there yet (E-563).
  const withdraw = () =>
    act("withdraw", async () => {
      must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username }, query: { now: true, ...(box ? { mailbox: true } : {}) } } }));
      return `${first}'s invitation is withdrawn.`;
    });
  const member = (group: string, on: boolean) =>
    act(`g/${group}`, async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: group } }, body: on ? { add: [u.username] } : { remove: [u.username] } }));
      return `${first} ${on ? "is in" : "left"} ${groupName(group)}${swayWords(swayed(u, group, d.apps, d.groups), on)}, from the next sign-in.`;
    });
  // From outside (E-939): one tap opens or closes an app, the day it ends moves with another.
  const letIn = (app: string, on: boolean) =>
    act(`a/${app}`, async () => {
      must(await api.PUT("/v0/users/{name}/apps", { ...p(), body: { apps: on ? [...named, app] : named.filter((x) => x !== app) } }));
      return on ? `${first} opens ${appOf(app)?.title || app} now.` : `${appOf(app)?.title || app} is closed for ${first}.`;
    });
  const setUntil = (at: number) =>
    act("until", async () => {
      if (!at) {
        must(await api.DELETE("/v0/users/{name}/leave", p()));
        return `${first} gets in until you say otherwise.`;
      }
      const leave = { at: new Date(at).toISOString(), mailbox: "stays" as const };
      must(await api.PUT("/v0/users/{name}/leave", { ...p(), body: leave }));
      return `${first} gets in ${untilWords({ leave: { ...leave, by: me } })}. Then it closes by itself.`;
    });
  const endNow = () =>
    act("end", async () => {
      must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username } } }));
      return `${first} gets in nowhere any more.`;
    });
  const worksHere = (yes: boolean) =>
    act(yes ? "here" : "outside", async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: GUESTS } }, body: yes ? { remove: [u.username] } : { add: [u.username] } }));
      return yes ? `${first} works here now and opens what everyone here opens.` : `${first} counts as from outside now. Tap what ${first} may open.`;
    });
  // One role at a time: the new one's group joins, the others leave.
  const setRole = (group: string) =>
    act("role", async () => {
      for (const r of roles) {
        const has = u.groups.includes(r.group);
        if (r.group === group && !has) must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: r.group } }, body: { add: [u.username] } }));
        if (r.group !== group && has) must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: r.group } }, body: { remove: [u.username] } }));
      }
      const r = roles.find((x) => x.group === group);
      return r ? `${first} ${r.says}, from the next sign-in.` : `${first} opens only their apps, from the next sign-in.`;
    });
  // Opened from the foot of the sheet, too: it comes into view, ready to type.
  function shown(el: HTMLFormElement) {
    el.scrollIntoView({ block: "center" });
    el.querySelector<HTMLInputElement>("input[type=email]")?.focus({ preventScroll: true });
  }
  const save = () =>
    act("edit", async () => {
      const body: { name?: string; email?: string } = {};
      if (edit!.name.trim() !== u.name) body.name = edit!.name.trim();
      if (edit!.email.trim() !== (u.email ?? "")) body.email = edit!.email.trim();
      if (body.name !== undefined || body.email !== undefined) must(await api.PATCH("/v0/users/{name}", { ...p(), body }));
      edit = null;
      return "Saved.";
    });
  const appPassword = () =>
    act("token", async () => {
      const t = must(await api.POST("/v0/users/{name}/tokens", p()));
      secret = { label: `App password for ${nameOf(u)}`, value: t.token, note: "Shown only now. The one before stopped working." };
      return "The script needs this one now.";
    });
</script>

{#snippet door(icon: IconName, name: string, state: string, tone: "" | "warn" | "off", more?: import("svelte").Snippet)}
  <li class={tone}>
    <span class="ki"><Icon name={icon} size={20} /></span><b>{name}</b><small>{state}</small>{@render more?.()}
  </li>
{/snippet}
{#snippet known()}
  <!-- Also while a link waits: until it is used, the old password opens everything. -->
  {#if !self && u.lastLogin && ended !== u.username}<button class="b q sm" disabled={!!busy} onclick={() => (confirm = "password")}>Someone knows it</button>{/if}
{/snippet}
{#snippet sure(text: string, yes: string, run: () => void, bad = false)}
  <div class="ask" class:bad role="alert" {@attach seen}><p>{text}</p><span><button class="b p" class:bad disabled={!!busy} onclick={run}>{busy ? "…" : yes}</button><button class="b" onclick={() => (confirm = "")}>Keep</button></span></div>
{/snippet}

{#snippet wall(apps: typeof opens)}
  <div class="wall" role="group" aria-label="{first} opens {plural(apps.length, 'app')}">
    {#each apps as a (a.name)}<a href={itemPath("/apps", a.name)}><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={40} /><span>{a.title || a.name}</span></a>{/each}
    {#each u.ownApps ?? [] as a (a.name)}<span class="ow"><AppIcon title={a.title} mark={mark([a.image ? imageKey(a.image) : "", a.name].filter(Boolean))} size={40} /><span>{a.title}</span><small>own</small></span>{/each}
  </div>
{/snippet}

{#if leaving}
  <Goodbye {u} {d} {box} {onchanged} {onnavigate} onback={() => (leaving = false)} />
{:else}
  <!-- What came of a click further down is said up here: it comes into view. -->
  {#if said || secret || failed}{#key said}<div {@attach seen}>
    {#if said}<Notice>{said}</Notice>{/if}
    {#if secret}<Secret {...secret} />{/if}
    {#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}
  </div>{/key}{/if}

  {#if u.leave}
    {#if !u.deleteAt && !u.guest}
      <div class="date">
        <span class="ki"><Icon name="clock" size={20} /></span>
        <span><b>{first} leaves {whenAt(u.leave.at)}</b><small>{[u.leave.mailbox === "shared" ? `${called(u.leave.reader)} reads the mail on` : u.leave.mailbox === "goes" ? "The mailbox goes too" : "", `set by ${u.leave.by === me ? "you" : called(u.leave.by)}`].filter(Boolean).join(", ")}</small>{#if sealed.length}<small>Until then {first} can still share what only {first} opens in {andList(sealed)}. Afterwards nobody can.</small>{/if}</span>
        {#if admin && !self}<span class="acts"><button class="b sm" disabled={!!busy} onclick={() => (leaving = true)}>Move</button><button class="b sm" disabled={!!busy} onclick={stays}>{first} stays</button></span>{/if}
      </div>
    {/if}
    {#if u.leave.failed}
      <Failure error={localTimes(u.leave.failed)} />
      {#if admin && u.deleteAt}<p class="more"><button class="b sm" disabled={!!busy} onclick={stays}>Leave the mailbox as it is</button></p>{/if}
    {/if}
  {/if}

  <!-- What people come for stands first (E-1331): someone leaves, or has to be kept out at once. -->
  {#if admin && !self && !u.deleteAt && !u.machine}
    <div class="deeds" role="group" aria-label="What happens with {first}">
      {#if u.guest}<button class="b" disabled={!!busy} onclick={() => (confirm = "end")}><Icon name="out" size={14} />End it now</button>
      {:else if !u.leave}<button class="b" onclick={() => (leaving = true)}><Icon name="out" size={14} />{first} is leaving</button>{/if}
      {#if u.active}<button class="b" disabled={!!busy} onclick={() => (confirm = "lock")}><Icon name="lock" size={14} />Lock</button>{/if}
    </div>
    {#if confirm === "lock"}{@render sure(`${first} gets in nowhere until you unlock. Files and mail stay.`, "Lock", lock)}
    {:else if confirm === "end"}{@render sure(`${first} gets in nowhere from now on. What ${first} created in the apps stays there. You have 20 days to change your mind.`, "End it now", endNow)}{/if}
  {/if}

  {#if u.deleteAt}
    <div class="gone">
      <Bar pct={((DAYS - left) / DAYS) * 100} label="Removed. Deleted on {day(u.deleteAt)}, in {plural(left, 'day')}" />
      <div class="tlx"><span>Removed</span><b>{plural(left, "day")} to change your mind</b><span>{day(u.deleteAt)}</span></div>
      {#if admin}<div class="acts"><button class="b p" disabled={!!busy} onclick={unlock}>Restore</button><button class="b" disabled={!!busy} onclick={() => (confirm = "delete")}>Delete now</button></div>{/if}
      {#if confirm === "delete"}{@render sure(`Delete ${nameOf(u)} for good? This cannot be undone.`, "Delete now", deleteNow, true)}{/if}
    </div>
  {:else}
    <ul class="ring" aria-label="How {first} gets in">
      {#if u.machine}
        {#snippet app()}{#if admin}<button class="b sm" disabled={!!busy} onclick={appPassword}>New app password</button>{/if}{/snippet}
        {@render door("key", "App password", "a script signs in with it", "", app)}
      {:else if !u.active}
        {#snippet un()}{#if admin}<button class="b p sm" disabled={!!busy} onclick={unlock}>Unlock</button>{/if}{/snippet}
        {@render door("lock", "Locked", "no way in", "off", un)}
      {:else}
        {#if waits}
          {#snippet inv()}
            {#if admin}<button class="b p sm" disabled={!!busy} onclick={sendLink}>{busy === "invite" ? "Sending …" : "Send the link again"}</button>
              {@render known()}
              {#if !u.lastLogin && !self}<button class="b q sm" disabled={!!busy} onclick={() => (confirm = "withdraw")}>Withdraw</button>{/if}{/if}
          {/snippet}
          {@render door("mail", u.invite!.state === "expired" ? "Invitation ran out" : "Invitation waits", u.invite!.expires ? `${u.invite!.state === "expired" ? "on" : "until"} ${day(u.invite!.expires)}` : `since ${day(u.invite!.sentAt)}`, u.invite!.state === "expired" ? "warn" : "off", inv)}
        {:else if uninvited(u)}
          {#snippet send()}{#if admin}<button class="b p sm" disabled={!!busy} onclick={sendLink}>{busy === "invite" ? "Sending …" : "Send the invitation"}</button>{/if}{/snippet}
          {@render door("mail", "No invitation yet", `${first} does not know of the account`, "warn", send)}
        {:else}
          {#snippet pw()}{#if admin}<button class="b sm" disabled={!!busy} onclick={sendLink}>{busy === "invite" ? "Sending …" : "Send a link"}</button>
            {@render known()}{/if}{/snippet}
          {@render door("lock", "Password", u.lastLogin ? "set" : "not yet", u.lastLogin ? "" : "off", pw)}
        {/if}
        {#snippet fa()}{#if admin && !self && !noFactor && u.lastLogin}<button class="b sm" disabled={!!busy} onclick={() => (confirm = "factor")}>Lost it</button>{/if}{/snippet}
        {@render door("phone", "Two-factor sign-in", noFactor ? (d.policy?.secondFactorRequired ? "at the next sign-in" : "missing") : u.lastLogin ? "set" : "not yet", noFactor ? "warn" : u.lastLogin ? "" : "off", fa)}
        {#snippet se()}{#if admin && !self && u.lastLogin}<button class="b sm" disabled={!!busy} onclick={signOut}>Sign out everywhere</button>{/if}{/snippet}
        {@render door("login", "Signed in", u.lastLogin ? ago(u.lastLogin) : "never yet", u.lastLogin ? (stands.some((m) => m.kind === "away") ? "warn" : "") : "off", se)}
        {#snippet ma()}{#if admin}<button class="b sm" disabled={!!busy} onclick={() => (edit = { name: u.name, email: u.email ?? "" })}>{u.email ? "Change" : "Add"}</button>{/if}{/snippet}
        {@render door("mail", "Mail goes to", u.email ? (box && u.email.toLowerCase() === box.address.toLowerCase() ? (self ? "your mailbox" : "their mailbox") : u.email) : "nowhere", u.email ? "" : "off", ma)}
        {#if box}
          {#snippet mb()}<a class="b sm" href="/mail">Open</a>{/snippet}
          {@const open = stands.some((m) => m.kind === "mail")}
          {@render door("mx", "Mailbox", open ? "still open" : box.used ? bytes(box.used) : "empty", open ? "warn" : "", mb)}
        {/if}
      {/if}
    </ul>
    {#if admin && edit}
      <form class="edit" use:shown onsubmit={(e) => (e.preventDefault(), save())}>
        <label>Name<input bind:value={edit.name} required autocomplete="off" /></label>
        <label>Mail address<input type="email" spellcheck="false" bind:value={edit.email} autocomplete="off" />{#if box && edit.email.trim().toLowerCase() !== box.address.toLowerCase()}{@const to = box.address}<button type="button" class="lk" onclick={() => (edit!.email = to)}>Use {self ? "my" : "their"} mailbox, {to}</button>{:else if !box}<small>Empty takes it away.</small>{/if}</label>
        <span><button class="b p sm" disabled={!!busy}>Save</button><button type="button" class="b sm" onclick={() => (edit = null)}>Cancel</button></span>
      </form>
    {/if}
    {#if sessions.length}
      <div class="open" role="group" aria-label="{first} is still signed in at {plural(sessions.length, 'place')}">
        <span>Still signed in</span>
        {#each sessions as s, i (i)}
          <span class="ses" role="img" aria-label="{opened(s).join(', ') || 'Signed in'}, {s.system ? `${s.system}, ` : ''}{ago(s.lastSeen)}{s.stays ? ', stays signed in' : ''}">
            {#if s.console}<AppIcon title="Console" mark={CONSOLE} size={22} />{/if}{#if s.start}<AppIcon title="Start page" mark={CONSOLE} size={22} />{/if}
            {#each s.apps.slice(0, 4) as a (a)}{@const ap = appOf(a)}<AppIcon title={ap?.title || a} mark={mark(ap ? logoKeys(ap) : [a])} size={22} />{/each}
            {#if s.apps.length > 4}<small>+{s.apps.length - 4}</small>{/if}
            <small>{[s.system, s.terminal && "Terminal", ago(s.lastSeen), s.stays && "stays signed in"].filter(Boolean).join(", ")}</small>
          </span>
        {/each}
      </div>
    {:else if sessionsFailed}<Failure error={sessionsFailed} doing="loading where {first} is signed in" onretry={() => reread++} />{/if}
    {#if confirm === "factor"}{@render sure(`The lost phone lets nobody in any more. To be safe, ${first}'s password ends too, and ${first} is signed out everywhere. I send ${first} a link to set up both anew.`, "Block it and send the link", resetFactor)}
    {:else if confirm === "password"}{@render sure(`${first}'s password stops working at once, and everyone signed in with it is out. App and mail passwords end too. ${first} then chooses a new one.`, "End it now", endPassword)}
    {:else if confirm === "withdraw"}{@render sure(`The account goes with it. You can invite ${first} again any time.`, "Withdraw", withdraw)}{/if}
  {/if}

  {#if u.guest && !u.deleteAt && u.active}
    <span class="cap2">{first} is from outside and opens only</span>
    {#if admin && may.length}<AppPick apps={may} picked={named} who={first} busy={busy.startsWith("a/") ? busy.slice(2) : busy} onpick={letIn} />
      {#if named.length}<Inside apps={may.filter((a) => named.includes(a.name))} who={first} />{/if}
    {:else if named.length}{@render wall(opens.filter((a) => named.includes(a.name)))}
    {:else}<p class="quiet">{admin ? "There is no app yet to give someone access to." : "No app yet."}</p>{/if}
    <span class="cap2">Until</span>
    {#if admin}<Until at={u.leave ? Date.parse(u.leave.at) : 0} busy={!!busy} onpick={setUntil} />{:else}<p class="quiet">{untilWords(u)}</p>{/if}
  {/if}

  {#if groups.length && !u.deleteAt}
    <span class="cap2">{u.guest ? "Opens more through" : "Works in"}</span>
    <div class="chips" role="group" aria-label="{first}'s groups">
      {#each groups as g (g.name)}
        {@const on = u.groups.includes(g.name)}
        {#if admin}<button type="button" class:on aria-pressed={on} disabled={!!busy} onclick={() => member(g.name, !on)}><Icon name={on ? "check" : "plus"} size={12} />{g.title}</button>
        {:else if on}<span class="on">{g.title}</span>{/if}
      {/each}
    </div>
  {/if}

  {#if !u.deleteAt && u.active && !u.guest}
    <span class="cap2">{opens.length || u.ownApps?.length ? "Opens" : "Opens no app yet"}</span>
    {@render wall(opens)}
  {/if}

  {#if roles.length && !u.machine && !u.guest && !u.deleteAt && (admin || role)}
    <div class="roles" role="group" aria-label="{first}'s role in the console">
      <span class="cap2">{first} in this console</span>
      {#each [{ group: "", label: "No role", says: "opens their apps, and nothing here" }, ...roles] as r (r.group)}
        {@const on = (role?.group ?? "") === r.group}
        {#if admin && !self}<button type="button" class:on aria-pressed={on} disabled={!!busy} onclick={() => !on && setRole(r.group)}><i><Icon name="check" size={12} /></i><b>{r.label}</b><small>{r.says}</small></button>
        {:else if on}<span class="on"><i><Icon name="check" size={12} /></i><b>{r.label}</b><small>{r.says}</small></span>{/if}
      {/each}
    </div>
  {/if}

  <!-- A script has nothing to come back for: its account goes at once (E-880). -->
  {#if admin && u.machine && !u.groups.includes(AGENTS)}
    <div class="bye"><button class="b" disabled={!!busy} onclick={() => (confirm = "script")}><Icon name="out" size={14} />Remove this account</button></div>
    {#if confirm === "script"}{@render sure(`${nameOf(u)} gets in nowhere from now on, and whatever signs in with it stops working. This cannot be undone, but you can create a new account any time.`, "Remove it", removeScript, true)}{/if}
  {/if}
  {#if admin && !self && !u.deleteAt && !u.machine}
    {#if confirm === "here"}{@render sure(`${first} then opens what everyone here opens, and you can add groups.${u.leave ? " The day it was to end no longer counts." : ""}`, `${first} works here`, () => worksHere(true))}
    {:else if confirm === "outside"}{@render sure(`${first} then opens only the apps you pick, and those of ${first}'s groups. What everyone here opens closes for ${first}.`, `${first} is from outside`, () => worksHere(false))}{/if}
  {/if}

  {#if admin && !edit && !u.deleteAt && !u.machine}
    <p class="more"><button class="lk" onclick={() => (edit = { name: u.name, email: u.email ?? "" })}>Change name or mail address</button>{#if u.guest}<button class="lk" onclick={() => (confirm = "here")}>{first} works here now</button>{:else if !self && !role && u.active}<button class="lk" onclick={() => (confirm = "outside")}>{first} is from outside</button>{/if}</p>
  {/if}

  {#if admin && !u.active && !u.machine}
    <p class="more"><button class="lk" disabled={!!busy} onclick={takeData}>{busy === "data" ? "Putting it together …" : `Download what is kept about ${first}`}</button></p>
  {/if}

  <Tech cells={[["Username", u.username], ["Mail address", u.email || "none"], ["Known to apps as", u.address || "not yet"], ["Groups", u.groups.join(", ") || "none"], ...(u.invite ? [["Invited", `${day(u.invite.sentAt)}${u.invite.by ? ` by ${u.invite.by}` : ""}`] as [string, string]] : []), ...sessions.map((s, i): [string, string] => [`Signed in ${i + 1}`, `from ${s.address}, since ${new Date(s.started).toLocaleString()}, last ${ago(s.lastSeen)}${s.stays ? ", stays signed in" : ""}: ${opened(s).join(", ") || "nothing yet"}`])]} />
{/if}

<style>
  .said {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
  }
  .ring {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(7.5rem, 1fr));
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .ring li {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    justify-items: center;
    align-content: start;
    gap: 2px;
    padding: var(--s4) 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: center;
    min-width: 0;
  }
  .ki {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    margin-bottom: 6px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .date {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 4px var(--s3);
    margin-bottom: var(--s3);
    padding: var(--s3) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .date .ki,
  .date .acts {
    margin: 0;
  }
  .date > span:nth-child(2) {
    display: grid;
  }
  .date b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .date small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @container sheet (max-width: 520px) {
    .date {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .date .acts {
      grid-column: 2;
      margin-top: 6px;
    }
  }
  .off .ki {
    background: var(--surface);
    color: var(--mute);
  }
  .warn .ki {
    background: color-mix(in oklch, var(--warn) 16%, transparent);
    color: var(--warn-ink);
  }
  .ring b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .ring small {
    max-width: 100%;
    overflow-wrap: anywhere;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ring .b {
    max-width: 100%;
    height: auto;
    min-height: var(--h-s);
    margin-top: 8px;
    white-space: normal;
    text-decoration: none;
  }
  .ring .b + .b {
    margin-top: 2px;
  }
  /* On a phone each is a row: what it is, how it stands, what one can do. */
  @container sheet (max-width: 520px) {
    .ring {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .ring li {
      grid-template-columns: auto minmax(0, 1fr) auto;
      align-items: center;
      justify-items: start;
      gap: 0 var(--s3);
      padding: 10px 0;
      text-align: left;
    }
    .ring .ki {
      grid-row: 1 / span 2;
      margin: 0;
    }
    .ring b {
      align-self: end;
    }
    .ring small {
      grid-column: 2;
      align-self: start;
    }
    .ring .b {
      grid-column: 3;
      grid-row: 1 / span 2;
      margin: 0;
    }
    .ring .b + .b {
      grid-column: 2 / -1;
      grid-row: auto;
      margin-left: -14px;
    }
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s4);
  }
  .chips button,
  .chips span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 32px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    cursor: pointer;
  }
  .chips span {
    cursor: default;
  }
  .chips .on {
    background: var(--ink);
    color: var(--bg-page);
  }
  button:disabled,
  .roles span.on {
    cursor: default;
  }
  .wall {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.5rem, 1fr));
    gap: var(--s3) 4px;
    margin-top: var(--s4);
    padding: var(--s4) 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .wall > * {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 5px;
    min-width: 0;
    color: inherit;
    text-decoration: none;
  }
  .wall span:not([data-icon]) {
    max-width: 100%;
    font-size: var(--t-micro);
    font-weight: 500;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .wall .ow {
    overflow: visible;
  }
  .wall small {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .open {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: var(--s4);
  }
  .open > span:first-child {
    margin-right: 6px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .ses {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 34px;
    padding: 0 12px 0 6px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  .ses small {
    margin-left: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  /* What each role may do stands beside it: the further down, the more to decide. */
  .cap2 {
    display: block;
    margin: var(--s5) 0 8px;
  }
  .cap2 + .chips,
  .cap2 + .wall {
    margin-top: 0;
  }
  .roles {
    display: grid;
    gap: 2px;
  }
  .roles button,
  .roles .on {
    display: grid;
    grid-template-columns: 20px 76px minmax(0, 1fr);
    gap: 10px;
    align-items: center;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
  }
  .roles button:not(:disabled) {
    cursor: pointer;
  }
  .roles button:hover:not(:disabled),
  .roles .on {
    background: var(--bg-page);
  }
  .roles i {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--line);
    color: transparent;
  }
  .roles .on i {
    background: var(--ink);
    box-shadow: none;
    color: var(--bg-page);
  }
  .roles b {
    font-weight: 600;
  }
  .roles small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .bye,
  .deeds {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s5);
  }
  .deeds {
    margin: 0 0 var(--s4);
  }
  .deeds .b {
    min-height: 32px;
  }
  .ask {
    display: grid;
    gap: 10px;
    margin-top: var(--s3);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    font-size: var(--t-sm);
  }
  .ask.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .ask p {
    margin: 0;
  }
  .ask span,
  .edit span,
  .acts {
    display: flex;
    gap: 6px;
  }
  .b.bad {
    background: var(--bad);
    color: var(--white);
  }
  .gone {
    display: grid;
    gap: 10px;
  }
  .tlx {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tlx b {
    font-weight: 600;
    color: var(--ink);
    text-align: center;
  }
  .acts {
    margin-top: 6px;
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    gap: 4px var(--s4);
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
  }
  .quiet {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .edit {
    display: grid;
    gap: 8px;
    margin-top: var(--s4);
    font-size: var(--t-sm);
  }
  .edit label {
    display: grid;
    gap: 4px;
    color: var(--mute);
  }
  .edit .lk {
    justify-self: start;
    font-size: var(--t-cap);
  }
  .edit input {
    height: 40px;
    padding: 0 14px;
    border-radius: var(--r-md);
    border: 1px solid var(--edge);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
</style>
