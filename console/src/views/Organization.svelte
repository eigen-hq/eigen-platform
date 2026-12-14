<script lang="ts">
  // The security overview, people, groups and agent accounts, the system
  // mail and mailboxes. Single sign-on, support, warning channels and the AI
  // models are components of their own. Apps are attached to groups; everyone in a group gets them.
  // A department holds teams, and a team also gets its department's apps.
  // One group opens under /organization/<group> to change its members and
  // its kind; every other form opens in a drawer. An auditor reads people,
  // groups and the security overview without any control to change them.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, applied, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import { newest, STALE, turns } from "../lib/newest";
  import { replaced } from "../lib/draft";
  import { bytes, obj } from "../lib/change";
  import Avatar from "../lib/ui/Avatar.svelte";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import { agentIcon } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import { imageKey } from "../lib/logos";
  import { made } from "../lib/deploy";
  import MailRecords from "../lib/ui/MailRecords.svelte";
  import MailStates from "../lib/ui/MailStates.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import { resultRow } from "../lib/row";
  import Segmented from "../lib/ui/Segmented.svelte";
  import GroupDrawer, { KINDS, kindHint } from "./GroupDrawer.svelte";
  import OrgChannels from "./OrgChannels.svelte";
  import OrgCompany from "./OrgCompany.svelte";
  import OrgModels from "./OrgModels.svelte";
  import OrgSSO from "./OrgSSO.svelte";
  import OrgSupport from "./OrgSupport.svelte";
  import OutsideServices from "./OutsideServices.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  type User = components["schemas"]["User"];
  type Group = components["schemas"]["Group"];
  type App = components["schemas"]["App"];
  type Mail = components["schemas"]["Mail"];
  type Security = components["schemas"]["Security"];
  type LoginPolicy = components["schemas"]["LoginPolicy"];
  type Mailboxes = components["schemas"]["Mailboxes"];

  const ADMINS = "cell-admins";
  const AGENTS = "cell-agents";

  // hosting: where the plan of a hosted cell is managed (E-473); empty on
  // any other cell.
  let {
    open,
    admin,
    hosting,
    onnavigate,
  }: { open?: string; admin: boolean; hosting: { plan?: components["schemas"]["Hosting"]["plan"]; failed?: string }; onnavigate: (href: string) => void } = $props();
  let users = $state<User[] | null>(null);
  let groups = $state<Group[]>([]);
  let apps = $state<App[]>([]);
  let failed = $state<unknown>("");
  let mail = $state<Mail | null>(null);

  // A poll that started before a save may answer after the reload: drop it.
  const guard = newest();
  async function load() {
    try {
      const answer = await guard(Promise.all([api.GET("/v0/users"), api.GET("/v0/groups"), api.GET("/v0/apps")]));
      if (answer === STALE) return;
      const [u, g, a] = answer;
      users = must(u);
      groups = must(g).sort((x, y) => x.name.localeCompare(y.name));
      apps = must(a);
      failed = "";
    } catch (e) {
      failed = e;
    }
    loadSecurity();
    if (admin && mail?.ownServer) loadBoxes();
  }

  // Admins, people without a second factor and unused accounts, and the
  // sign-in rules; a failure stays in its own panel.
  let security = $state<Security | null>(null);
  let policy = $state<LoginPolicy | null>(null);
  let securityFailed = $state<unknown>("");
  const securityGuard = newest();
  async function loadSecurity() {
    try {
      const answer = await securityGuard(Promise.all([api.GET("/v0/security"), api.GET("/v0/login-policy")]));
      if (answer === STALE) return;
      security = must(answer[0]);
      policy = must(answer[1]);
      securityFailed = "";
    } catch (e) {
      securityFailed = e;
    }
  }

  // Mail settings are for admins only; a failure stays in their panel.
  let mailFailed = $state<unknown>("");
  async function loadMail() {
    try {
      mail = must(await api.GET("/v0/mail"));
      mailFailed = "";
      if (mail.ownServer) loadBoxes();
    } catch (e) {
      mailFailed = e;
    }
  }
  // Whose mail passwords wait to be revoked (E-215), apart from the mail
  // settings. One read at a time, so a slow one still lands; a refresh asked
  // for meanwhile runs right after it.
  let waiting = $state<string[]>([]);
  let waitingFailed = $state("");
  let reading = false;
  let readAgain = false;
  async function loadWaiting() {
    if (reading) {
      readAgain = true;
      return;
    }
    reading = true;
    try {
      waiting = must(await api.GET("/v0/mail/revoking")).revoking;
      waitingFailed = "";
    } catch (e) {
      waitingFailed = msg(e);
    } finally {
      reading = false;
      if (readAgain) {
        readAgain = false;
        loadWaiting();
      }
    }
  }
  // A lock, reset or removal whose mail passwords wait for a mail server that is gone.
  const mailLater = (waits?: boolean) => (waits ? " Their mail passwords are not revoked yet: no mail server runs, and the platform revokes them once one answers." : "");

  $effect(() => {
    load();
    if (admin) {
      loadMail();
      loadWaiting();
    }
    const t = setInterval(() => {
      load();
      if (admin) loadWaiting();
    }, 15000);
    return () => clearInterval(t);
  });

  // The person form and the group form, each with its own outcome.
  let adding = $state(false);
  let person = $state({ username: "", name: "", email: "", password: "", machine: false, groups: [] as string[] });
  let personNote = $state<{ text: string; bad?: boolean } | null>(null);
  let newGroup = $state({ name: "", kind: "group" as Group["kind"], parent: "" });
  let creatingGroup = $state(false);
  let groupNote = $state<{ text: string; bad?: boolean } | null>(null);
  // A credential on screen: an app password or an invite link, shown once.
  let token = $state<{ title: string; text: string; value: string } | null>(null);
  let tokenError = $state("");
  // The person the note, credential or error above is about: it shows in
  // that person's row, where the button was, so nothing moves under the
  // pointer. null shows it above the list (resultRow).
  let about = $state<string | null>(null);

  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  async function addPerson(e: SubmitEvent) {
    e.preventDefault();
    if (minting) return;
    minting = true;
    personNote = null;
    try {
      const machine = person.machine;
      const body = { username: person.username.trim(), name: person.name.trim(), email: machine ? undefined : person.email.trim() || undefined, password: machine ? undefined : person.password || undefined, machine, groups: person.groups };
      const u = must(await api.POST("/v0/users", { body }));
      person = { username: "", name: "", email: "", password: "", machine: false, groups: [] };
      adding = false;
      // A machine account gets its app password; a person without a first
      // password sets one through an invite.
      if (machine) {
        minting = false;
        await appPassword(u);
      } else if (body.password) {
        about = null;
        personNote = { text: `${u.name || u.username} can sign in now.` };
      }
      else await issueInvite(u);
      await load();
    } catch (err) {
      about = null;
      personNote = { text: msg(err), bad: true };
    } finally {
      minting = false;
    }
  }

  async function addGroup(e: SubmitEvent) {
    e.preventDefault();
    groupNote = null;
    const { name, kind, parent } = newGroup;
    try {
      must(await api.POST("/v0/groups", { body: { name: name.trim(), kind, parent: kind === "team" ? parent : undefined } }));
      groupNote = { text: `${KINDS.find(([k]) => k === kind)?.[1]} ${name.trim()} is there. Open it to add people.` };
      newGroup = { name: "", kind: "group", parent: "" };
      creatingGroup = false;
      await load();
    } catch (err) {
      groupNote = { text: msg(err), bad: true };
    }
  }

  // One credential at a time (app password, invite, a new person's invite):
  // each request makes one, and only the one on screen can be copied. Every
  // button that asks for one is off while another is on its way.
  let minting = $state(false);
  async function appPassword(u: User) {
    if (minting) return;
    minting = true;
    token = null;
    tokenError = "";
    personNote = null;
    about = u.username;
    try {
      token = { title: `App password for ${u.username}`, text: "shown only now. A script signs in to the API with it as that account.", value: must(await api.POST("/v0/users/{name}/tokens", { params: { path: { name: u.username } } })).token };
    } catch (err) {
      tokenError = `${u.username}: ${msg(err)}`;
    } finally {
      minting = false;
    }
  }

  async function invite(u: User) {
    if (minting) return;
    minting = true;
    try {
      await issueInvite(u);
    } finally {
      minting = false;
    }
  }
  // An invite says in front of its note what came before it, if anything.
  async function issueInvite(u: User, before = "") {
    token = null;
    tokenError = "";
    personNote = null;
    about = u.username;
    try {
      const inv = must(await api.POST("/v0/users/{name}/invite", { params: { path: { name: u.username } } }));
      if (inv.mailed) personNote = { text: `${before}Invite mailed to ${u.email}. The link works until ${new Date(inv.expires ?? "").toLocaleDateString()}.` };
      else if (inv.password) {
        if (before) personNote = { text: `${before}The one-time password below is the way back in.` };
        token = { title: `One-time password for ${u.name || u.username}`, text: `hand it over yourself, with the address ${inv.link}. The first sign-in replaces it; until then it signs in as that person, so give it only to them.`, value: inv.password };
      } else throw new Error("the invite came back without a password");
    } catch (err) {
      if (before) personNote = { text: `${before}Send an invite: it is the way back in.`, bad: true };
      tokenError = `${u.username}: ${msg(err)}`;
    }
  }

  // A person's name and address change in a drawer; only what changed is
  // sent, so two admins editing one person keep each other's fields.
  let editing = $state<User | null>(null);
  let edit = $state({ name: "", email: "" });
  let editError = $state("");
  // A save waits in line with the credentials (minting), so its answer
  // cannot clear one shown after it. A save answered after its drawer was
  // closed or another person's opened reports in the list instead of
  // touching the open drawer.
  const editTurns = turns();
  let editTurn = 0;
  function editPerson(u: User) {
    editTurn = editTurns.open();
    editing = u;
    edit = { name: u.name, email: u.email ?? "" };
    editError = "";
    confirming = null;
  }
  function closeEdit() {
    editTurns.close();
    editing = null;
  }
  async function savePerson(e: SubmitEvent) {
    e.preventDefault();
    const u = editing;
    const turn = editTurn;
    if (!u || minting) return;
    const body: { name?: string; email?: string } = {};
    if (edit.name.trim() !== u.name) body.name = edit.name.trim();
    if (edit.email.trim() !== (u.email ?? "")) body.email = edit.email.trim();
    if (body.name === undefined && body.email === undefined) {
      closeEdit();
      return;
    }
    minting = true;
    editError = "";
    token = null;
    tokenError = "";
    personNote = null;
    about = u.username;
    try {
      const saved = must(await api.PATCH("/v0/users/{name}", { params: { path: { name: u.username } }, body }));
      if (editTurns.current(turn)) closeEdit();
      personNote = { text: `${saved.name || saved.username} is saved.` };
      await load();
    } catch (err) {
      if (editTurns.current(turn)) editError = msg(err);
      else personNote = { text: `${u.username} is not saved: ${msg(err)}`, bad: true };
    } finally {
      minting = false;
    }
  }

  // Account help from the Edit drawer. The drawer closes and the outcome
  // shows in the person's row. Lock and second-factor reset ask once more.
  type Help = "lock" | "unlock" | "sessions" | "factor";
  let confirming = $state<Help | null>(null);
  async function help(u: User, what: Help) {
    if (minting) return;
    closeEdit();
    minting = true;
    token = null;
    tokenError = "";
    personNote = null;
    about = u.username;
    const who = u.name || u.username;
    const path = { params: { path: { name: u.username } } };
    try {
      if (what === "lock") {
        const locked = must(await api.POST("/v0/users/{name}/lock", path));
        personNote = { text: `${who} is locked: no sign-in, and their sessions, app passwords and open invite ended.${mailLater(locked.mailRevoking)}` };
      } else if (what === "unlock") {
        must(await api.POST("/v0/users/{name}/unlock", path));
        personNote = { text: `${who} ${u.deleteAt ? "is restored and can" : "can"} sign in again. Their old app passwords stay revoked.` };
      } else if (what === "sessions") {
        must(await api.DELETE("/v0/users/{name}/sessions", path));
        personNote = { text: `${who} is signed out of the cell. Apps keep their own sessions until those run out.` };
      } else {
        // The password ended with the devices: an invite is the way back.
        const reset = must(await api.DELETE("/v0/users/{name}/authenticators", path));
        const n = reset.removed;
        const done = `${plural(n, "second-factor device")} of ${who} removed, the password, app passwords and sessions ended.${mailLater(reset.mailRevoking)}`;
        if (!n) personNote = { text: reset.mailRevoking ? `${who} had no second factor.${mailLater(true)}` : `${who} had no second factor; nothing changed.` };
        else if (!u.active) personNote = { text: `${done} Unlock ${who}, then send an invite.` };
        else await issueInvite(u, `${done} `);
      }
      // Whose mail passwords wait, without waiting for the people list.
      if (admin) loadWaiting();
      await load();
    } catch (err) {
      // A failed lock or reset may also leave a name waiting.
      if (admin) loadWaiting();
      tokenError = `${u.username}: ${msg(err)}`;
    } finally {
      minting = false;
    }
  }
  function resetLink(u: User) {
    closeEdit();
    invite(u);
  }

  // Removing a person asks once more in their row. It locks them at once;
  // the platform deletes them 20 days later, and Restore brings them back
  // until then (E-271). Delete now asks once more too, and cannot be undone.
  let removing = $state<string | null>(null);
  let deletingNow = $state<string | null>(null);
  // The mailbox goes with the person (E-272), checked by default: a later
  // person of the name starts with an empty one.
  let withBox = $state(true);
  const day = (at: string) => new Date(at).toLocaleDateString("en", { month: "long", day: "numeric" });
  // Their own apps go with them, their assistant too (E-524): the removal
  // step lists them, and one to keep becomes a company app first (E-193).
  const titles = (apps: { title: string }[]) => apps.map((a) => a.title).join(", ").replace(/, ([^,]*)$/, " and $1");
  const goes = (apps?: { title: string }[]) =>
    apps?.length ? ` ${apps.length === 1 ? "Their own app" : "Their own apps"}, ${titles(apps)}, ${apps.length === 1 ? "goes" : "go"} with them, with ${apps.length === 1 ? "its" : "their"} data; Changes shows ${apps.length === 1 ? "its removal" : "the removals"}.` : "";
  async function share(u: User, app: string) {
    if (minting) return;
    minting = true;
    tokenError = "";
    about = u.username;
    try {
      onnavigate(itemPath("/deploys", made(must(await api.POST("/v0/deploys", { body: { kind: "app", app } }))).name));
    } catch (err) {
      tokenError = `${app}: ${msg(err)}`;
    } finally {
      minting = false;
    }
  }
  async function remove(u: User, now = false) {
    if (minting) return;
    minting = true;
    token = null;
    tokenError = "";
    personNote = null;
    about = u.username;
    const who = u.name || u.username;
    try {
      const mailbox = hasBox(u.username) && (withBox || !!u.mailboxGoes);
      const gone = must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username }, query: { ...(now ? { now: true } : {}), ...(mailbox ? { mailbox: true } : {}) } } }));
      removing = null;
      deletingNow = null;
      const box = !hasBox(u.username) ? "" : mailbox ? (now ? " Their mailbox and its mail are gone too." : " Their mailbox and its mail go with them.") : " Their mailbox and its mail stay under Mailboxes until you remove them.";
      if (now) {
        about = null;
        personNote = { text: `${who} is deleted: their account, sessions and app passwords are gone.${goes(gone?.ownApps)}${box}${mailLater(gone?.mailRevoking)}` };
      } else {
        const at = gone && "deleteAt" in gone ? gone.deleteAt : undefined;
        personNote = { text: `${who} is removed: locked at once, and deleted on ${at ? day(at) : "the 20th day"}. Until then Restore brings them back, in their groups.${goes(gone?.ownApps)}${box}${mailLater(gone?.mailRevoking)}` };
      }
      if (admin) loadWaiting();
      await load();
    } catch (err) {
      // A failed removal may also leave a name waiting.
      if (admin) loadWaiting();
      removing = null;
      deletingNow = null;
      tokenError = `${u.username}: ${msg(err)}`;
    } finally {
      minting = false;
    }
  }

  // Sign-in rules: a second factor for everyone, and how long new passwords are.
  let editingPolicy = $state(false);
  let policyForm = $state<LoginPolicy>({ secondFactorRequired: false, passwordMinLength: 12 });
  let policyNote = $state<{ text: string; bad?: boolean } | null>(null);
  let savingPolicy = $state(false);
  function editPolicy() {
    if (!policy) return;
    policyForm = { ...policy };
    policyNote = null;
    editingPolicy = true;
  }
  async function savePolicy(e: SubmitEvent) {
    e.preventDefault();
    if (savingPolicy) return;
    savingPolicy = true;
    policyNote = null;
    try {
      const before = policy;
      policy = must(await api.PUT("/v0/login-policy", { body: { ...policyForm } }));
      editingPolicy = false;
      policyNote = { text: policy.secondFactorRequired && !before?.secondFactorRequired ? "People without a second factor set one up at their next sign-in." : `Saved. New passwords need ${policy.passwordMinLength} characters.` };
    } catch (err) {
      policyNote = { text: msg(err), bad: true };
    } finally {
      savingPolicy = false;
    }
  }


  // System mail: invites and warnings to the admins go out through this server.
  let editingMail = $state(false);
  let mailForm = $state({ host: "", port: "", username: "", password: "", from: "", tls: false });
  let mailNote = $state<{ text: string; bad?: boolean } | null>(null);
  let savingMail = $state(false);
  function editMail() {
    // A relay replaces the own server: nothing of it to keep.
    const m = mail?.own ? null : mail;
    mailForm = { host: m?.host ?? "", port: m?.port ? String(m.port) : "", username: m?.username ?? "", password: "", from: m?.from ?? "", tls: m?.tls ?? false };
    mailNote = null;
    editingMail = true;
  }
  async function saveMail(e: SubmitEvent) {
    e.preventDefault();
    if (savingMail) return;
    savingMail = true;
    mailNote = null;
    try {
      const f = mailForm;
      const body = { host: f.host.trim(), port: f.port ? Number(f.port) : undefined, username: f.username.trim() || undefined, password: f.password || undefined, from: f.from.trim(), tls: f.tls };
      mail = applied(await api.PUT("/v0/mail", { body }));
      editingMail = false;
      mailNote = { text: `The server took the login. Invites and warnings go out by mail now.` };
    } catch (err) {
      mailNote = { text: msg(err), bad: true };
    } finally {
      savingMail = false;
    }
  }

  // The cell's own mail server (E-84): no outside service, but receivers
  // take its mail only with the DNS records below and port 25 open.
  let usingOwn = $state(false);
  async function useOwnMail() {
    if (usingOwn) return;
    usingOwn = true;
    mailNote = null;
    try {
      mail = applied(await api.PUT("/v0/mail", { body: { own: true } }));
      mailNote = { text: "The cell sends its own mail now." };
    } catch (err) {
      mailNote = { text: msg(err), bad: true };
    } finally {
      usingOwn = false;
    }
  }


  const isAgent = (u: User) => u.groups.includes(AGENTS);
  let people = $derived((users ?? []).filter((u) => !isAgent(u)));
  let row = $derived(resultRow(about, people));
  let agentAccounts = $derived((users ?? []).filter(isAgent));
  let teams = $derived(groups.filter((g) => g.name !== AGENTS));
  let departments = $derived(teams.filter((g) => g.kind === "department"));
  // Departments, each followed by its teams, then the other groups.
  let tree = $derived.by(() => {
    const out = departments.flatMap((d) => [d, ...teams.filter((g) => g.kind === "team" && g.parent === d.name)]);
    const placed = new Set(out.map((g) => g.name));
    return [...out, ...teams.filter((g) => !placed.has(g.name))];
  });
  const teamsOf = (g: Group) => teams.filter((t) => t.parent === g.name).map((t) => t.name);
  // A department's members leave out the people in its teams.
  const groupLine = (g: Group, n: number) =>
    g.kind === "department" ? `${plural(teamsOf(g).length, "team")}, ${plural(n, "person", "people")} of its own` : plural(n, "person", "people");
  // Apps by the group they are attached to; "" holds the apps for everyone.
  let byGroup = $derived.by(() => {
    const m = new Map<string, App[]>();
    for (const a of apps) {
      if (a.open) continue;
      for (const g of a.groups.length ? new Set(a.groups) : [""]) m.set(g, [...(m.get(g) ?? []), a]);
    }
    return m;
  });
  // The apps a group gets through its parent, a team's department.
  const inherited = (g: Group) => (g.parent ? (byGroup.get(g.parent) ?? []).filter((a) => !a.groups.includes(g.name)) : []);
  let admins = $derived(new Set(groups.find((g) => g.name === ADMINS)?.members ?? []).size);
  let lede = $derived(
    `${plural(people.length, "person", "people")} in ${plural(teams.length, "group")}, ${plural(admins, "admin")}. Apps are attached to groups; everyone in a group gets them.`,
  );
  // The credential on screen, copied on request.
  let copied = $state("");
  let copiedValue = $state("");
  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      copiedValue = value;
      copied = "Copied";
    } catch {
      copied = "Copy failed";
    }
    setTimeout(() => (copied = ""), 1600);
  }
  const name = (u: string) => users?.find((x) => x.username === u)?.name || u;
  const title = (a: App) => a.title || a.name;
  let current = $derived(teams.find((g) => g.name === open));
  let noFactor = $derived(new Set(security?.noSecondFactor ?? []));
  let dormant = $derived(new Set(security?.dormant ?? []));
  let findings = $derived(
    security
      ? [
          { key: "admins", icon: "key" as const, warn: false, names: security.admins, title: `${plural(security.admins.length, "account")} can change everything`, none: "No admin yet", why: "Members of cell-admins and superusers of the identity. Keep this list short." },
          policy?.secondFactorRequired
            ? { key: "factor", icon: "shield" as const, warn: security.noSecondFactor.length > 0, names: security.noSecondFactor, title: `${plural(security.noSecondFactor.length, "person", "people")} without a second factor yet`, none: "Everyone signs in with a second factor", why: "Their next sign-in sets one up, so whoever has their password could set it up instead. Ask them to sign in soon, and lock accounts nobody uses." }
            : { key: "factor", icon: "shield" as const, warn: security.noSecondFactor.length > 0, names: security.noSecondFactor, title: `${plural(security.noSecondFactor.length, "person", "people")} sign in with a password alone`, none: "Everyone signs in with a second factor", why: "A stolen password is enough to sign in as them. Require a second factor in the sign-in rules, or send an invite." },
          { key: "dormant", icon: "clock" as const, warn: security.dormant.length > 0, names: security.dormant, title: `${plural(security.dormant.length, "account")} unused for ${security.dormantAfterDays} days`, none: `Every account was used in the last ${security.dormantAfterDays} days`, why: "Nobody signed in as them. Lock or remove the ones nobody needs." },
        ]
      : [],
  );



  // People's mailboxes on the cell's own mail server (E-120), for admins.
  // One opens in a drawer: its mail passwords, a new one shown only once,
  // and removing it with its mail.
  let boxes = $state<Mailboxes | null>(null);
  let boxesFailed = $state("");
  const boxesGuard = newest();
  async function loadBoxes() {
    try {
      const answer = await boxesGuard(api.GET("/v0/mailboxes"));
      if (answer === STALE) return;
      boxes = must(answer);
      boxesFailed = "";
    } catch (e) {
      boxesFailed = msg(e);
    }
  }
  // The mail domain (E-340): the cell domain, or the company's own once
  // DNS answers with its DKIM record. A check shows the records first.
  type MailServer = components["schemas"]["MailServer"];
  let domainOpen = $state(false);
  let domainName = $state("");
  let domainPreview = $state<MailServer | null>(null);
  let domainError = $state("");
  let domainBusy = $state(false);
  function openDomain() {
    domainOpen = true;
    domainName = mail?.ownServer && mail.ownServer.domain !== mail.ownServer.cellDomain ? mail.ownServer.domain : "";
    domainPreview = null;
    domainError = "";
  }
  async function checkDomain(e: SubmitEvent) {
    e.preventDefault();
    const name = domainName.trim();
    if (domainBusy || !name) return;
    domainBusy = true;
    domainError = "";
    try {
      domainPreview = must(await api.GET("/v0/mail/domain", { params: { query: { name } } }));
    } catch (err) {
      domainPreview = null;
      domainError = msg(err);
    } finally {
      domainBusy = false;
    }
  }
  async function switchDomain(domain: string) {
    if (domainBusy) return;
    domainBusy = true;
    domainError = "";
    try {
      const m = applied(await api.PUT("/v0/mail/domain", { body: { domain } }));
      mail = m;
      domainOpen = false;
      boxNote = { text: `Mail is on ${m.ownServer?.domain} now. Mail apps sign in with the new addresses.` };
      await loadBoxes();
    } catch (err) {
      domainError = msg(err);
    } finally {
      domainBusy = false;
    }
  }
  const hasBox = (name: string) => !!boxes?.mailboxes.some((m) => m.name === name);
  let withoutBox = $derived(people.filter((u) => u.active && !hasBox(u.username)));
  let boxNote = $state<{ text: string; bad?: boolean } | null>(null);
  let boxError = $state("");
  let boxBusy = $state(false);
  let addingBox = $state(false);
  let boxPerson = $state("");
  // Apps that reach people's mailboxes (E-446), and the app of a mailbox's
  // list entry, for its logo.
  const mailboxApps = $derived(apps.filter((a) => obj(obj(a.spec).needs).mailboxes === true));
  const appOf = (x: { name: string }) => apps.find((a) => a.name === x.name) ?? { name: x.name };
  let boxOpen = $state<string | null>(null);
  let box = $derived(boxes?.mailboxes.find((m) => m.name === boxOpen));
  let passwordFor = $state("");
  let secret = $state<{ id: string; description: string; value: string } | null>(null);
  let removingBox = $state(false);
  function openBox(name: string) {
    boxOpen = name;
    passwordFor = "";
    secret = null;
    boxError = "";
    removingBox = false;
  }
  function closeBox() {
    boxOpen = null;
    secret = null;
  }
  async function addBox(e: SubmitEvent) {
    e.preventDefault();
    const name = boxPerson;
    if (boxBusy || !name) return;
    boxBusy = true;
    boxError = "";
    try {
      must(await api.POST("/v0/users/{name}/mailbox", { params: { path: { name } } }));
      addingBox = false;
      await loadBoxes();
      openBox(name);
    } catch (err) {
      boxError = msg(err);
    } finally {
      boxBusy = false;
    }
  }
  async function addMailPassword(e: SubmitEvent) {
    e.preventDefault();
    const name = boxOpen;
    if (!name || boxBusy) return;
    boxBusy = true;
    boxError = "";
    secret = null;
    try {
      const p = must(await api.POST("/v0/users/{name}/mailbox/passwords", { params: { path: { name } }, body: { description: passwordFor.trim() } }));
      // A drawer closed meanwhile drops the secret; the password can go.
      if (boxOpen === name) {
        secret = { id: p.id, description: p.description, value: p.secret };
        passwordFor = "";
      }
      await loadBoxes();
    } catch (err) {
      boxError = msg(err);
    } finally {
      boxBusy = false;
    }
  }
  async function removeMailPassword(id: string) {
    const name = boxOpen;
    if (!name || boxBusy) return;
    boxBusy = true;
    boxError = "";
    try {
      must(await api.DELETE("/v0/users/{name}/mailbox/passwords/{id}", { params: { path: { name, id } } }));
      if (secret?.id === id) secret = null;
      await loadBoxes();
    } catch (err) {
      boxError = msg(err);
    } finally {
      boxBusy = false;
    }
  }
  async function removeBox() {
    const name = boxOpen;
    const address = box?.address ?? name;
    if (!name || boxBusy) return;
    boxBusy = true;
    boxError = "";
    try {
      must(await api.DELETE("/v0/users/{name}/mailbox", { params: { path: { name } } }));
      closeBox();
      boxNote = { text: `${address} is removed with its mail. Mail to it bounces now.` };
      await loadBoxes();
    } catch (err) {
      boxError = msg(err);
      removingBox = false;
    } finally {
      boxBusy = false;
    }
  }
</script>

<!-- A failed poll keeps what is on screen, open edits included. -->
{#if failed}<Failure error={failed} />{/if}
{#if users}
  <header class="page-head">
    <div>
      <h1>Organization</h1>
      <p>{lede}</p>
    </div>
  </header>

  <OrgCompany {admin} />

  <section class="sec" aria-labelledby="h-security">
    <div class="sec-head">
      <h2 id="h-security">Security</h2>
      <span>who can sign in, and how</span>
      <span class="end"><GuideHelp slug="sign-in-rules" here="/organization" {admin} />{#if policy && admin}<Button kind="outline" size="sm" onclick={editPolicy}>Sign-in rules</Button>{/if}</span>
    </div>
    {#if securityFailed}<Failure error={securityFailed} />{/if}
    {#if policyNote && !editingPolicy}<p class="note" class:fail={policyNote.bad} role="status">{policyNote.text}</p>{/if}
    {#if policy}
      <div class="panel">
        <p class="line"><Tile icon="lock" tone={policy.secondFactorRequired ? "ok" : "neutral"} size={28} /><span>{policy.secondFactorRequired ? "A second factor is required: whoever has none sets one up at the next sign-in." : "A second factor is up to each person."} New passwords need at least {policy.passwordMinLength} characters.</span></p>
      </div>
    {/if}
    {#if security}
      <ul class="list">
        {#each findings as f (f.key)}
          <li>
            <div class="finding">
              <Tile icon={f.icon} tone={f.warn ? "warn" : f.names.length ? "neutral" : "ok"} size={30} />
              <span class="who"><strong>{f.names.length ? f.title : f.none}</strong><small>{f.why}</small></span>
              <span class="in">
                {#each f.names as n (n)}
                  {@const u = users?.find((x) => x.username === n)}
                  {#if u && admin}<Button kind="plain" size="sm" onclick={() => editPerson(u)}>{u.name || n}</Button>{:else}<Tag>{u?.name || n}</Tag>{/if}
                {/each}
              </span>
            </div>
          </li>
        {/each}
      </ul>
    {/if}
  </section>

  <section class="sec" aria-labelledby="h-people">
    <div class="sec-head">
      <h2 id="h-people">People</h2>
      <span>{people.length}</span>
      <span class="end"><GuideHelp slug="people" here="/organization" {admin} />{#if admin}<Button kind="outline" size="sm" onclick={() => { adding = true; personNote = null; }}>Add a person</Button>{/if}</span>
    </div>
    {#if row === null && !adding}{@render results()}{/if}
    {#snippet results()}
      {#if personNote}<p class="note" class:fail={personNote.bad} role="status">{personNote.text}</p>{/if}
      {#if token}
        <div class="token" role="status">
          <p><strong>{token.title}</strong>, {token.text}</p>
          <div class="copy">
            <code class="mono">{token.value}</code>
            <Button kind="outline" size="sm" onclick={() => copy(token!.value)}>{copied || "Copy"}</Button>
            <Button kind="plain" size="sm" onclick={() => (token = null)}>Done</Button>
          </div>
        </div>
      {/if}
      {#if tokenError}<p class="fail" role="alert">{tokenError}</p>{/if}
    {/snippet}
    <ul class="list">
      {#each people as u (u.username)}
        <li>
          <div class="person row">
            <Avatar name={u.name || u.username} size={30} />
            <span class="who"><strong>{u.name || u.username}</strong><small>{u.username}{u.email ? `, ${u.email}` : u.address ? `, ${u.address} in apps` : ""}</small></span>
            <span class="in">{#if u.machine}<Tag>Machine</Tag>{/if}{#if u.deleteAt}<Tag tone="warn">Removed, deleted on {day(u.deleteAt)}{u.mailboxGoes ? " with the mailbox" : ""}</Tag>{:else if !u.active}<Tag tone="warn">Locked</Tag>{/if}{#if noFactor.has(u.username)}<Tag tone="warn">No second factor</Tag>{/if}{#if dormant.has(u.username)}<Tag>Unused</Tag>{/if}{#each [...new Set(u.groups)] as g (g)}<Tag>{g}</Tag>{/each}</span>
            <span class="acts">
              {#if admin && removing === u.username}
                <small>Remove {u.name || u.username}? Locked now, deleted in 20 days.</small>
                {#if hasBox(u.username)}<label class="pick"><input type="checkbox" bind:checked={withBox} />with the mailbox</label>{/if}
                <Button kind="warn" size="sm" disabled={minting} onclick={() => remove(u)}>Remove</Button>
                <Button kind="plain" size="sm" disabled={minting} onclick={() => (removing = null)}>Keep</Button>
              {:else if admin && deletingNow === u.username}
                <small>Delete {u.name || u.username} for good? No undo.</small>
                {#if hasBox(u.username) && !u.mailboxGoes}<label class="pick"><input type="checkbox" bind:checked={withBox} />with the mailbox</label>{/if}
                <Button kind="warn" size="sm" disabled={minting} onclick={() => remove(u, true)}>Delete now</Button>
                <Button kind="plain" size="sm" disabled={minting} onclick={() => (deletingNow = null)}>Keep</Button>
              {:else if admin && u.deleteAt}
                <Button kind="outline" size="sm" disabled={minting} onclick={() => help(u, "unlock")}>Restore</Button>
                <Button kind="plain" size="sm" disabled={minting} onclick={() => { deletingNow = u.username; withBox = true; }}>Delete now</Button>
              {:else if admin}
                <Button kind="plain" size="sm" onclick={() => editPerson(u)}>Edit</Button>
                {#if u.machine}
                  <Button kind="plain" size="sm" disabled={minting} onclick={() => appPassword(u)}>App password</Button>
                {:else}
                  <Button kind="plain" size="sm" disabled={minting} onclick={() => invite(u)}>Invite</Button>
                {/if}
                <Button kind="plain" size="sm" disabled={minting} onclick={() => { removing = u.username; withBox = true; }}>Remove</Button>
              {/if}
            </span>
          </div>
          {#if admin && u.ownApps?.length && !u.deleteAt && (removing === u.username || deletingNow === u.username)}
            {@const n = u.ownApps.length}
            <div class="goes" role="group" aria-label="What goes with {u.name || u.username}">
              <p><strong>{n === 1 ? "Their own app goes" : `Their ${n} own apps go`} with them, with {n === 1 ? "its" : "their"} data.</strong> Nobody could open {n === 1 ? "it" : "them"} any more, and Restore does not bring {n === 1 ? "it" : "them"} back.</p>
              <ul>
                {#each u.ownApps as a (a.name)}
                  <li>
                    <Logo keys={[a.image ? imageKey(a.image) : "", a.name].filter((k) => k)} title={a.title} size={28} />
                    <span class="who"><strong>{a.title}</strong><small>{a.assistant ? "Their assistant, which works with their rights" : a.title === a.name ? "Their own app" : a.name}</small></span>
                    {#if !a.assistant}<Button kind="outline" size="sm" disabled={minting} onclick={() => share(u, a.name)}>Make it a company app</Button>{/if}
                  </li>
                {/each}
              </ul>
              {#if u.ownApps.some((a) => !a.assistant)}<small>To keep one, make it a company app first: the cell installs it anew for the company, without its data, once you approve it. Then come back and remove {u.name || u.username}.</small>{/if}
            </div>
          {/if}
          {#if row === u.username}<div class="result">{@render results()}</div>{/if}
        </li>
      {:else}
        <li class="empty">No person yet.</li>
      {/each}
    </ul>
  </section>

  <section class="sec" aria-labelledby="h-groups">
    <div class="sec-head">
      <h2 id="h-groups">Groups</h2>
      <span>{teams.length}</span>
      <span class="end"><GuideHelp slug="groups" here="/organization" {admin} />{#if admin}<Button kind="outline" size="sm" onclick={() => { creatingGroup = true; groupNote = null; }}>New group</Button>{/if}</span>
    </div>
    {#if groupNote && !creatingGroup}<p class="note" class:fail={groupNote.bad} role="status">{groupNote.text}</p>{/if}
    <ul class="list" aria-label="Who gets which apps">
      <li>
        <div class="group">
          <Tile icon="users" size={30} />
          <span class="who"><strong>Everyone</strong><small>{plural(people.length, "person", "people")}</small></span>
          <span class="faces"></span>
          <span class="apps">
            {#each byGroup.get("") ?? [] as a (a.name)}<Logo app={a} title={title(a)} size={24} />{:else}<small>no app yet</small>{/each}
          </span>
        </div>
      </li>
      {#each tree as g (g.name)}
        {@const members = [...new Set(g.members)]}
        <li class:sub={g.kind === "team" && departments.some((d) => d.name === g.parent)}>
          <a class="group row" href={admin ? itemPath("/organization", g.name) : undefined}>
            <Tile icon={g.name === ADMINS ? "key" : g.kind === "department" ? "building" : "users"} size={30} />
            <span class="who"><strong>{g.name}</strong><small>{groupLine(g, members.length)}</small></span>
            <span class="faces">{#each members.slice(0, 4) as m (m)}<Avatar name={name(m)} size={22} />{/each}{#if members.length > 4}<small>+{members.length - 4}</small>{/if}</span>
            <span class="apps">
              {#each byGroup.get(g.name) ?? [] as a (a.name)}<Logo app={a} title={title(a)} size={24} />{/each}
              {#each inherited(g) as a (a.name)}<span class="from" title="{title(a)}, from {g.parent}"><Logo app={a} title={title(a)} size={24} /></span>{/each}
              {#if g.name === ADMINS}<Tag>runs the console</Tag>{/if}
            </span>
          </a>
        </li>
      {/each}
    </ul>
  </section>

  {#if admin}<OutsideServices {admin} />{/if}

  <OrgSSO {admin} {teams} />

  {#if hosting.plan || hosting.failed}
    <section class="sec" aria-labelledby="h-plan">
      <div class="sec-head">
        <h2 id="h-plan">Plan and bills</h2>
        <span>on the website of the company that hosts this cell for you</span>
      </div>
      {#if hosting.plan}
        {@const host = new URL(hosting.plan.url).host}
        <div class="panel hosted">
          <Tile icon="globe" size={36} />
          <p><strong>{hosting.plan.name}</strong><small>Change your plan, see your bills and reach your account there. You sign in with the account you ordered with, not with the one of this cell.</small></p>
          <Button kind="outline" href={hosting.plan.url} external>Open {host}<Icon name="external" size={13} stroke={2} /></Button>
        </div>
      {:else}
        <p class="fail" role="alert">{hosting.failed}</p>
      {/if}
    </section>
  {/if}

  <OrgSupport {admin} />

  {#if agentAccounts.length}
    <section class="sec" aria-labelledby="h-agents">
      <div class="sec-head">
        <h2 id="h-agents">Agent accounts</h2>
        <span>{agentAccounts.length === 1 ? "one account that works here too" : `${agentAccounts.length} accounts that work here too`}</span>
        <span class="end"><GuideHelp slug="crew" here="/organization" {admin} /></span>
      </div>
      <ul class="list">
        {#each agentAccounts as a (a.username)}
          {@const short = a.username.replace(/^agent-/, "")}
          <li class="agent">
            <Tile icon={agentIcon(short)} tone="agent" size={28} />
            <span class="who"><strong>{a.name || short}</strong><small class="mono">{a.username}</small></span>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  {#if admin}
  <section class="sec" aria-labelledby="h-mail">
    <div class="sec-head">
      <h2 id="h-mail">System mail</h2>
      <span>invites and warnings to the admins</span>
      <span class="end"><GuideHelp slug="mail" here="/organization" {admin} />
        {#if mail?.ownServer && !mail.own}<Button kind="outline" size="sm" disabled={usingOwn} onclick={useOwnMail}>{usingOwn ? "Checking delivery" : "Use the cell's own server"}</Button>{/if}
        <Button kind="outline" size="sm" onclick={editMail}>{mail?.configured && !mail.own ? "Change" : mail?.ownServer ? "Use another server" : "Set up"}</Button>
      </span>
    </div>
    {#if mailNote && !editingMail}<p class="note" class:fail={mailNote.bad} role="status">{mailNote.text}</p>{/if}
    {#if mailFailed}<Failure error={mailFailed} />{/if}
    {#if waiting.length}<p class="fail" role="alert">The mail passwords of {waiting.join(", ")} are not revoked yet. The platform tries again every 30 seconds.</p>{/if}
    {#if waitingFailed}<p class="fail" role="alert">{waitingFailed}</p>{/if}
    <div class="panel">
      {#if mail?.own}
        <p class="line"><Tile icon="mail" tone="ok" size={28} /><span><Tag mono>{mail.from}</Tag> from the cell's own mail server, straight to each receiver. Admins with a mail address hear when an app needs attention.</span></p>
      {:else if mail?.configured}
        <p class="line"><Tile icon="mail" tone="ok" size={28} /><span><Tag mono>{mail.from}</Tag> through {mail.host}:{mail.port}{mail.username ? ` as ${mail.username}` : ""}, {mail.tls ? "TLS" : "STARTTLS"}. Admins with a mail address hear when an app needs attention.</span></p>
      {:else}
        <p class="line"><Tile icon="mail" size={28} /><span>No mail server yet. Invites come back as links to hand over, and warnings stay in the console.</span></p>
      {/if}
      {#if mail?.ownServer}
        <MailStates server={mail.ownServer} />
        {#if mail.own}
          <details class="raw">
            <summary>DNS records</summary>
            <MailRecords records={mail.ownServer.records} />
          </details>
        {:else}
          <ol class="mail-steps">
            <li>Ask your hosting provider to allow outgoing mail on port 25. Many block it for new servers until asked.</li>
            <li>Set the PTR record below at the hosting provider, in the server's network settings.</li>
            <li>Add the other records below in your DNS. Each shows Set once DNS answers with it.</li>
            <li>Press <em>Use the cell's own server</em>. The cell first checks that it reaches the mail server of a person's address outside the cell's domain, so one person needs such an address, and changes nothing if it does not.</li>
          </ol>
          <MailRecords records={mail.ownServer.records} />
        {/if}
      {/if}
    </div>
  </section>

  <OrgChannels {admin} />

  {#if mail?.ownServer}
  <section class="sec" aria-labelledby="h-mailboxes">
    <div class="sec-head">
      <h2 id="h-mailboxes">Mailboxes</h2>
      <span>{boxes ? `${boxes.mailboxes.length} on ${boxes.domain}` : "on the cell's domain"}</span>
      <span class="end"><GuideHelp slug="mailboxes" here="/organization" {admin} />
        <Button kind="outline" size="sm" disabled={!boxes} onclick={openDomain}>Mail domain</Button>
        <Button kind="outline" size="sm" disabled={!boxes || !withoutBox.length} onclick={() => { addingBox = true; boxPerson = withoutBox[0]?.username ?? ""; boxError = ""; boxNote = null; }}>Add a mailbox</Button>
      </span>
    </div>
    {#if boxNote}<p class="note" class:fail={boxNote.bad} role="status">{boxNote.text}</p>{/if}
    {#if boxesFailed}<p class="fail" role="alert">{boxesFailed}</p>{/if}
    {#if boxes}
      <div class="panel">
        {#if mail?.ownServer}
          {@const own = mail.ownServer.domain !== mail.ownServer.cellDomain}
          <p class="line"><Tile icon="globe" tone={own ? "ok" : "neutral"} size={28} /><span>Addresses end in <Tag mono>@{boxes.domain}</Tag>{own ? ", the company's own domain." : ", the cell's domain. The company's own domain can take its place: Mail domain."}</span></p>
        {/if}
        <p class="line"><Tile icon="mail" tone={boxes.mailboxes.length ? "ok" : "neutral"} size={28} /><span>Mail apps sign in at <Tag mono>{boxes.host}</Tag> with the address and a mail password made here: IMAP on port {boxes.imapPort}, SMTP on port {boxes.smtpPort}, both with TLS.</span></p>
        {#if mailboxApps.length}
          <p class="line"><Tile icon="mail" tone="ok" size={28} /><span>{mailboxApps.map(title).join(", ")} {mailboxApps.length === 1 ? "opens" : "open"} the mailbox of whoever signs in, with no mail password: each person's own, nobody else's.</span></p>
        {/if}
        {#each [{ at: "postmaster", to: boxes.adminMail.postmaster, why: "where other mail servers report problems; it stays on the cell, since certificate authorities send domain checks there", fix: "Give an admin a mailbox here." }, { at: "abuse", to: boxes.adminMail.abuse, why: "where others report spam and attacks", fix: `Give an admin a mailbox here, or a mail address outside ${boxes.domain}.` }] as l (l.at)}
          {#if l.to.length}
            <p class="line"><Tile icon="users" tone="ok" size={28} /><span>Mail to {l.at}@{boxes.domain}, {l.why}, goes to the admins: {#each l.to as a (a)}<Tag mono>{a}</Tag> {/each}</span></p>
          {:else}
            <p class="line"><Tile icon="users" tone="warn" size={28} /><span>Mail to {l.at}@{boxes.domain}, {l.why}, reaches nobody and is refused. {l.fix}</span></p>
          {/if}
        {/each}
      </div>
      <ul class="list">
        {#each boxes.mailboxes as m (m.name)}
          <li>
            <div class="person row">
              <Avatar name={m.description || m.name} size={30} />
              <span class="who"><strong>{m.description || m.name}</strong><small class="mono">{m.address}</small></span>
              <span class="in">
                {#if m.person === "locked"}<Tag tone="warn">Locked</Tag>{:else if m.person === "removed"}<Tag tone="warn">Person removed</Tag>{/if}
                {#if m.apps.length}<span class="reach" title="{m.apps.map((a) => a.title).join(', ')} reach this mailbox">{#each m.apps as a (a.name)}<Logo app={appOf(a)} title={a.title} size={20} />{/each}</span>{/if}
                <Tag>{m.passwords.length ? plural(m.passwords.length, "mail password") : m.apps.length ? "No mail password" : "No mail app yet"}</Tag>
                <Tag>{bytes(m.used)}</Tag>
              </span>
              <span class="acts"><Button kind="plain" size="sm" onclick={() => openBox(m.name)}>Open</Button></span>
            </div>
          </li>
        {:else}
          <li class="empty">No mailbox yet. Add one for a person, and mail to their address lands there.</li>
        {/each}
      </ul>
    {/if}
  </section>
  {/if}

  <OrgModels {admin} {apps} {groups} />

  {/if}

  {#if adding}
    <Drawer title="Add a person" subtitle="Without a first password the person gets an invite." onclose={() => (adding = false)}>
      <form class="form" onsubmit={addPerson}>
        {#if personNote?.bad}<p class="fail" role="alert">{personNote.text}</p>{/if}
        <label class="field">Username<input bind:value={person.username} required pattern="[a-z0-9][a-z0-9._\-]{'{1,62}'}" autocomplete="off" /></label>
        <label class="field">Name<input bind:value={person.name} required autocomplete="off" /></label>
        <label class="pick"><input type="checkbox" bind:checked={person.machine} />A script's machine account: signs in to the API with an app password, no second factor</label>
        {#if !person.machine}
          <label class="field">Email<input type="email" bind:value={person.email} autocomplete="off" /></label>
          <label class="field">First password<input type="password" bind:value={person.password} minlength={policy?.passwordMinLength} autocomplete="new-password" placeholder="empty: send an invite" /></label>
        {/if}
        <fieldset>
          <legend>Groups</legend>
          {#each teams as g (g.name)}
            <label class="pick"><input type="checkbox" bind:group={person.groups} value={g.name} />{g.name}</label>
          {/each}
        </fieldset>
        <div class="buttons"><Button type="submit" disabled={minting}>Add</Button><Button kind="plain" onclick={() => (adding = false)}>Cancel</Button></div>
      </form>
    </Drawer>
  {/if}

  {#if editing}
    <Drawer title={`Edit ${editing.name || editing.username}`} subtitle={`The username ${editing.username} stays. Invites go to the address on file.`} onclose={closeEdit}>
      <form class="form" onsubmit={savePerson}>
        {#if editError}<p class="fail" role="alert">{editError}</p>{/if}
        <label class="field">Name<input bind:value={edit.name} required autocomplete="off" /></label>
        <label class="field">Email<input type="email" bind:value={edit.email} autocomplete="off" placeholder="empty: apps get their address on the cell" /></label>
        <div class="buttons"><Button type="submit" disabled={minting}>Save</Button><Button kind="plain" onclick={closeEdit}>Cancel</Button></div>
      </form>
      {@const u = editing}
      {@const who = u.name || u.username}
      <section class="help" aria-labelledby="h-help">
        <h3 id="h-help">Account help</h3>
        {#if confirming === "lock"}
          <p class="ask">Lock {who}? They cannot sign in, and their sessions, app passwords{hasBox(u.username) ? ", mail passwords" : ""} and open invite end. Unlocking later does not bring the passwords back.</p>
          <div class="buttons"><Button kind="warn" size="sm" disabled={minting} onclick={() => help(u, "lock")}>Lock</Button><Button kind="plain" size="sm" onclick={() => (confirming = null)}>Keep</Button></div>
        {:else if confirming === "factor"}
          <p class="ask">Remove every second factor of {who}? Their password, app passwords and sessions end too, and the invite the cell makes next is the only way back in. With a second factor required, their next sign-in sets up a new one.</p>
          <div class="buttons"><Button kind="warn" size="sm" disabled={minting} onclick={() => help(u, "factor")}>Remove</Button><Button kind="plain" size="sm" onclick={() => (confirming = null)}>Keep</Button></div>
        {:else}
          <ul>
            <li><span><strong>Forgot the password</strong><small>An invite to set a new one: a link mailed, or a one-time password to hand over. It replaces an open invite.</small></span><Button kind="outline" size="sm" disabled={minting || !u.active} onclick={() => resetLink(u)}>Reset password</Button></li>
            <li><span><strong>Lost the second factor</strong><small>Removes their devices and ends the password, app passwords and sessions; an invite sets a new password.</small></span><Button kind="outline" size="sm" disabled={minting} onclick={() => (confirming = "factor")}>Reset second factor</Button></li>
            <li><span><strong>Signed in somewhere else</strong><small>Ends every session and app token the cell gave out. App passwords stay.</small></span><Button kind="outline" size="sm" disabled={minting} onclick={() => help(u, "sessions")}>Sign out everywhere</Button></li>
            {#if u.active}
              <li><span><strong>Left or not to be trusted</strong><small>Stops every sign-in until an admin unlocks the account.</small></span><Button kind="warn" size="sm" disabled={minting} onclick={() => (confirming = "lock")}>Lock</Button></li>
            {:else if u.deleteAt}
              <li><span><strong>Removed</strong><small>Locked, and deleted on {day(u.deleteAt)}. Restore lets them sign in again, in their groups; their old passwords stay revoked.</small></span><Button kind="outline" size="sm" disabled={minting} onclick={() => help(u, "unlock")}>Restore</Button></li>
            {:else}
              <li><span><strong>Locked</strong><small>Cannot sign in. Unlock to let them back in; send an invite after.</small></span><Button kind="outline" size="sm" disabled={minting} onclick={() => help(u, "unlock")}>Unlock</Button></li>
            {/if}
          </ul>
        {/if}
      </section>
    </Drawer>
  {/if}

  {#if creatingGroup}
    <Drawer title="New group" subtitle="Open it afterwards to add people." onclose={() => (creatingGroup = false)}>
      <form class="form" onsubmit={addGroup}>
        {#if groupNote?.bad}<p class="fail" role="alert">{groupNote.text}</p>{/if}
        <label class="field">Name<input bind:value={newGroup.name} placeholder="e.g. studio" pattern="[a-z0-9][a-z0-9._\-]{'{1,62}'}" required autocomplete="off" /><small>lowercase, digits, . _ -</small></label>
        <div class="field">Kind<span><Segmented label="Kind" options={KINDS} bind:value={newGroup.kind} /></span><small>{kindHint[newGroup.kind]}</small></div>
        {#if newGroup.kind === "team"}
          <label class="field">Department
            <select bind:value={newGroup.parent} required>
              <option value="" disabled>{departments.length ? "Pick one" : "No department yet"}</option>
              {#each departments as d (d.name)}<option value={d.name}>{d.name}</option>{/each}
            </select>
          </label>
        {/if}
        <div class="buttons"><Button type="submit">Add group</Button><Button kind="plain" onclick={() => (creatingGroup = false)}>Cancel</Button></div>
      </form>
    </Drawer>
  {/if}



  {#if editingPolicy}
    <Drawer title="Sign-in rules" subtitle="For people. Agents and apps sign in with tokens of their own." onclose={() => { editingPolicy = false; policyNote = null; }}>
      <form class="form" onsubmit={savePolicy}>
        {#if policyNote?.bad}<p class="fail" role="alert">{policyNote.text}</p>{/if}
        <label class="pick"><input type="checkbox" bind:checked={policyForm.secondFactorRequired} />Everyone needs a second factor</label>
        <label class="field">Password length<input type="number" min="8" max="128" step="1" required bind:value={policyForm.passwordMinLength} /><small>characters at least, for every new password; passwords already set stay until they change</small></label>
        <div class="buttons">
          <Button type="submit" disabled={savingPolicy}>Save</Button>
          <Button kind="plain" onclick={() => { editingPolicy = false; policyNote = null; }}>Cancel</Button>
        </div>
      </form>
    </Drawer>
  {/if}

  {#if editingMail}
    <Drawer title="System mail" onclose={() => { editingMail = false; mailNote = null; }}>
      <form class="form" onsubmit={saveMail}>
        {#if mailNote?.bad}<p class="fail" role="alert">{mailNote.text}</p>{/if}
        <label class="field">Server<input bind:value={mailForm.host} required placeholder="smtp.example.com" autocomplete="off" /></label>
        <label class="field">Port<input type="number" min="1" max="65535" bind:value={mailForm.port} placeholder={mailForm.tls ? "465" : "587"} /></label>
        <label class="field">Sender<input type="email" bind:value={mailForm.from} required placeholder="cell@example.com" autocomplete="off" /></label>
        <label class="field">Login<input bind:value={mailForm.username} autocomplete="off" /></label>
        <label class="field">Password<input type="password" bind:value={mailForm.password} autocomplete="new-password" placeholder={mail?.configured && mailForm.username.trim() && mailForm.username.trim() === mail.username && mailForm.host.trim() === mail.host ? "empty keeps the password" : ""} /></label>
        <label class="pick"><input type="checkbox" bind:checked={mailForm.tls} />TLS from the start (port 465)</label>
        <div class="buttons">
          <Button type="submit" disabled={savingMail}>{savingMail ? "Checking the server" : "Check and save"}</Button>
          <Button kind="plain" onclick={() => { editingMail = false; mailNote = null; }}>Cancel</Button>
        </div>
      </form>
    </Drawer>
  {/if}



  {#if domainOpen && mail?.ownServer}
    {@const cur = mail.ownServer}
    <Drawer title="Mail domain" subtitle={`Mailboxes and the cell's sender are on @${cur.domain}. The server keeps its name ${cur.host}.`} onclose={() => (domainOpen = false)}>
      <form class="form" onsubmit={checkDomain}>
        {#if domainError}<p class="fail" role="alert">{domainError}</p>{/if}
        <label class="field">The company's domain
          <input bind:value={domainName} placeholder="example.com" autocomplete="off" spellcheck="false" required />
        </label>
        <div class="buttons">
          <Button type="submit" kind="outline" disabled={domainBusy}>{domainBusy && !domainPreview ? "Looking up" : "Check DNS"}</Button>
          {#if cur.domain !== cur.cellDomain}<Button kind="plain" disabled={domainBusy} onclick={() => switchDomain("")}>Back to {cur.cellDomain}</Button>{/if}
        </div>
      </form>
      {#if domainPreview}
        {@const p = domainPreview}
        <section class="help" aria-labelledby="h-domain-check">
          <h3 id="h-domain-check">{p.domain}</h3>
          <MailStates server={p} preview />
          <MailRecords records={p.records} narrow />
          {#if p.domain !== cur.domain}
            <p class="ask">Switch to {p.domain}? Every mailbox and the cell's sender move to @{p.domain}. Mail apps then sign in with the new address, and mail to @{cur.domain} is no longer taken.</p>
            <div class="buttons"><Button disabled={domainBusy || !p.proven || !!p.taken?.length} onclick={() => switchDomain(p.domain)}>Switch to {p.domain}</Button></div>
          {/if}
        </section>
      {/if}
    </Drawer>
  {/if}

  {#if addingBox && boxes}
    <Drawer title="Add a mailbox" subtitle={`The address is the person's username at ${boxes.domain}.`} onclose={() => (addingBox = false)}>
      <form class="form" onsubmit={addBox}>
        {#if boxError}<p class="fail" role="alert">{boxError}</p>{/if}
        <label class="field">Person
          <select bind:value={boxPerson} required>
            {#each withoutBox as u (u.username)}<option value={u.username}>{u.name || u.username}, {u.username}@{boxes.domain}</option>{/each}
          </select>
        </label>
        <div class="buttons"><Button type="submit" disabled={boxBusy}>Add</Button><Button kind="plain" onclick={() => (addingBox = false)}>Cancel</Button></div>
      </form>
    </Drawer>
  {/if}

  {#if box}
    {@const m = box}
    <Drawer title={m.address} subtitle={`${m.description || m.name}, ${bytes(m.used)} of mail`} onclose={closeBox}>
      {#if boxError}<p class="fail" role="alert">{boxError}</p>{/if}
      {#if secret}
        <div class="token" role="status">
          <p><strong>Mail password for {secret.description}</strong>, shown only now. In the mail app: login {m.address} with this password, server {boxes?.host}, IMAP port {boxes?.imapPort} and SMTP port {boxes?.smtpPort}, both with TLS.</p>
          <div class="copy">
            <code class="mono">{secret.value}</code>
            <Button kind="outline" size="sm" onclick={() => copy(secret!.value)}>{copied || "Copy"}</Button>
            <Button kind="plain" size="sm" onclick={() => (secret = null)}>Done</Button>
          </div>
        </div>
      {/if}
      <section class="help" aria-labelledby="h-mailbox-apps">
        <h3 id="h-mailbox-apps">Apps of the cell</h3>
        <ul>
          {#each m.apps as a (a.name)}
            <li><span class="app"><Logo app={appOf(a)} title={a.title} size={28} /><span><strong>{a.title}</strong><small>reads and sends mail here as {m.description || m.name}, with their own sign-in: no mail password</small></span></span><Button kind="plain" size="sm" href={itemPath("/apps", a.name)}>Open</Button></li>
          {:else}
            <li><span><small>None: no app of the cell reaches this mailbox. An app does once it declares people's mailboxes, an admin installs it, and {m.description || m.name} may open it.</small></span></li>
          {/each}
        </ul>
      </section>
      <section class="help" aria-labelledby="h-mail-passwords">
        <h3 id="h-mail-passwords">Mail passwords</h3>
        <ul>
          {#each m.passwords as p (p.id)}
            <li><span><strong>{p.description}</strong><small>password made {new Date(p.created).toLocaleDateString()}</small></span><Button kind="outline" size="sm" disabled={boxBusy} onclick={() => removeMailPassword(p.id)}>Remove</Button></li>
          {:else}
            <li><span><small>{m.apps.length ? "None: other mail apps, such as on a phone, need one each." : "None yet: mail arrives, but no mail app can read it."}</small></span></li>
          {/each}
        </ul>
      </section>
      {#if m.person === "active"}
        <form class="form" onsubmit={addMailPassword}>
          <label class="field">New mail password<input bind:value={passwordFor} required maxlength="100" placeholder="where it is used, e.g. Phone" autocomplete="off" /><small>one for each device, so one can go without the others</small></label>
          <div class="buttons"><Button type="submit" disabled={boxBusy}>Make a password</Button></div>
        </form>
      {:else}
        <p class="hint">{m.person === "locked" ? `${m.description || m.name} is locked: no mail password until an admin unlocks them.` : "The person is removed. Their mail stays here until the mailbox is removed."}</p>
      {/if}
      <section class="help" aria-labelledby="h-mailbox-remove">
        <h3 id="h-mailbox-remove">Remove the mailbox</h3>
        {#if removingBox}
          <p class="ask">Remove {m.address} and every mail in it? This cannot be undone, and mail to it bounces.</p>
          <div class="buttons"><Button kind="warn" size="sm" disabled={boxBusy} onclick={removeBox}>Remove</Button><Button kind="plain" size="sm" onclick={() => (removingBox = false)}>Keep</Button></div>
        {:else}
          <ul><li><span><strong>{bytes(m.used)} of mail</strong><small>Gone for good with the mailbox.</small></span><Button kind="warn" size="sm" disabled={boxBusy} onclick={() => (removingBox = true)}>Remove</Button></li></ul>
        {/if}
      </section>
    </Drawer>
  {/if}

  {#if current && admin}
    {#key current.name}
    <GroupDrawer
      group={current}
      {people}
      apps={(byGroup.get(current.name) ?? []).map(title)}
      inherited={inherited(current).map(title)}
      departments={departments.map((d) => d.name).filter((d) => d !== current.name)}
      teams={teamsOf(current)}
      onclose={() => onnavigate("/organization")}
      onchange={(g) => {
        // The save's answer counts at once, even if the reload fails.
        if (g) groups = replaced(groups, g);
        load();
      }}
    />
    {/key}
  {/if}
{:else if !failed}
  <p class="empty plain">Reading the organization</p>
{/if}

<style>
  .empty.plain {
    padding: 0;
  }
  .note {
    margin: 0 0 12px;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-ok-tile);
    color: var(--color-ink);
  }
  .note.fail {
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .who {
    flex: 1;
    min-width: 0;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .person,
  .group,
  .agent,
  .finding {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .in,
  .apps,
  .faces {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .in {
    flex: 0 1 auto;
    justify-content: flex-end;
  }
  /* A long list of names moves below the text instead of squeezing it. */
  .finding {
    flex-wrap: wrap;
  }
  .finding .who {
    flex-basis: 16rem;
  }
  .acts {
    flex: none;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .acts small {
    margin-right: 8px;
    color: var(--color-warn-text);
  }
  .result {
    padding: 0 20px 14px 64px;
  }
  .goes {
    margin: 0 20px 14px 64px;
    padding: 12px 16px;
    border: 1px solid var(--color-line);
    border-left: 3px solid var(--color-warn-text);
    border-radius: var(--radius-box);
    background: var(--color-surface);
  }
  .goes p {
    margin: 0 0 10px;
    color: var(--color-text);
  }
  .goes p strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .goes ul {
    margin: 0 0 10px;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 8px;
  }
  .goes li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .goes > small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  @media (max-width: 640px) {
    .goes {
      margin-left: 20px;
    }
    .goes li {
      flex-wrap: wrap;
    }
  }
  .token {
    margin: 0 0 12px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .result .token {
    margin: 0;
  }
  .token p {
    margin: 0;
    color: var(--color-text);
  }
  .token strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .copy {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: 10px;
  }
  .copy code {
    flex: 1 1 260px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-hairline);
    font-size: 12.5px;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .group .faces {
    flex: 0 0 140px;
    gap: 0;
  }
  .group .faces > :global(*) + :global(*) {
    margin-left: -6px;
  }
  .group .faces small,
  .apps small {
    margin-left: 8px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .group .apps {
    flex: 0 1 280px;
    justify-content: flex-end;
  }
  /* A team sits under its department. */
  .sub .group {
    padding-left: 56px;
  }
  /* An app a team gets from its department. */
  .from {
    display: inline-flex;
    opacity: 0.5;
  }
  .panel {
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .hosted {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px;
  }
  .hosted p {
    flex: 1 1 260px;
    display: grid;
    gap: 2px;
    margin: 0;
  }
  .hosted small {
    max-width: 62ch;
    font-size: 13px;
    color: var(--color-muted);
  }
  .line {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin: 0;
    color: var(--color-text);
  }
  .line > span {
    padding-top: 3px;
  }
  .hint {
    margin: 14px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .raw {
    margin-top: 12px;
  }
  .raw summary {
    cursor: pointer;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .mail-steps {
    margin: 16px 0 0;
    padding-left: 20px;
    color: var(--color-text);
  }
  .mail-steps li + li {
    margin-top: 4px;
  }
  .form {
    display: grid;
    gap: 16px;
  }
  .field small {
    color: var(--color-muted);
  }
  fieldset {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 16px;
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
  }
  legend {
    padding: 0 4px;
    font-size: 13px;
    color: var(--color-text);
  }
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13.5px;
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 4px;
  }
  .help {
    margin-top: 28px;
    padding-top: 20px;
    border-top: 1px solid var(--color-line);
  }
  .help h3 {
    margin: 0 0 12px;
    font-size: 14px;
    font-weight: 600;
  }
  .help ul {
    display: grid;
    gap: 14px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .help li {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .help li > span {
    flex: 1;
    min-width: 0;
  }
  .help li > span.app {
    display: flex;
    align-items: center;
    gap: 10px;
  }
  .reach {
    display: inline-flex;
    gap: 4px;
  }
  .help strong,
  .help small {
    display: block;
  }
  .help strong {
    font-weight: 500;
    font-size: 13.5px;
  }
  .help small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .help .ask {
    margin: 0 0 8px;
    color: var(--color-warn-text);
  }
  @media (max-width: 860px) {
    .person {
      flex-wrap: wrap;
    }
    .in {
      justify-content: flex-start;
    }
    .acts {
      flex-basis: 100%;
      flex-wrap: wrap;
      margin-left: 30px;
    }
    .result {
      padding-left: 20px;
    }
    .group {
      flex-wrap: wrap;
    }
    .group .faces {
      flex-basis: auto;
    }
  }
  /* Phones: the name takes its own line, chips and actions go below it. */
  @media (max-width: 720px) {
    .person,
    .group,
    .finding {
      display: grid;
      grid-template-columns: auto minmax(0, 1fr);
      align-items: start;
      gap: 8px 12px;
    }
    .person > :global(:first-child),
    .group > :global(:first-child),
    .finding > :global(:first-child) {
      grid-column: 1;
      grid-row: 1;
    }
    .who {
      grid-column: 2;
      grid-row: 1;
      align-self: center;
    }
    .in,
    .acts,
    .group .faces,
    .group .apps {
      grid-column: 2;
      justify-content: flex-start;
      margin-left: 0;
    }
    .faces:empty {
      display: none;
    }
    .acts {
      grid-column: 1 / -1;
      flex-wrap: wrap;
      gap: 4px 2px;
      margin-left: -10px;
    }
    .acts small {
      flex-basis: 100%;
      margin: 0 0 4px 10px;
    }
    .acts :global(button),
    .acts :global(a) {
      min-height: 32px;
    }
    .sub .group {
      padding-left: 32px;
    }
    .help li {
      flex-wrap: wrap;
    }
    .help li > span {
      flex-basis: 100%;
    }
    .buttons {
      flex-wrap: wrap;
    }
  }
</style>
