<script lang="ts">
  // One person, or a program with an account: who they are, what they may do and
  // open, where they are signed in. What an admin can set is set right where it stands.
  import ByeIcon from "phosphor-svelte/lib/HandWavingIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { firstName, groupTicks, GUESTS, known, letsIn, nextReader, roleOf, ROLES } from "$lib/people";
  import { admin } from "$lib/rights";
  import { appAt, appTitle, personName, type User } from "$lib/say";
  import { stamp } from "$lib/words";
  import Day from "../../parts/Day.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Line from "../../parts/Line.svelte";
  import Logo from "../../parts/Logo.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Once from "../../parts/Once.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Stand, { type Standing } from "../../parts/Stand.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import Face from "../../parts/Face.svelte";
  import More from "../../parts/More.svelte";
  import Panel from "../../parts/Panel.svelte";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import Word from "../../parts/Word.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { about, deeds, invite } from "./deeds";
  import SignedIn from "./SignedIn.svelte";

  let { u, stands }: { u: User; stands: Standing } = $props();
  const me = read("/v0/whoami"), users = read("/v0/users"), groups = read("/v0/groups"), apps = read("/v0/apps"), boxes = read("/v0/mailboxes");
  const at = $derived({ name: u.username });
  const first = $derived(firstName(u));
  const own = $derived(u.username === me.value?.username);
  const mine = $derived(admin(me.value));
  /** Someone on their way out is not set up any more. */
  const sets = $derived(mine && u.active);
  const inGroups = $derived(known(groups.value).filter((g) => u.groups.includes(g.name)));
  const groupsSay = $derived(inGroups.map((g) => g.title).join(", ") || "None");

  const role = $derived(roleOf(u));
  const roles = $derived([
    { value: "", label: "Uses the apps", hint: "Has nothing to do with running them." },
    ...ROLES.filter((r) => groups.value?.some((g) => g.name === r.group)).map((r) => ({ value: r.group as string, label: r.label as string, hint: r.hint as string })),
  ]);
  const into = (group: string, change: { add?: string[]; remove?: string[] }) => send("patch", "/v0/groups/{name}/members", { at: { name: group }, body: change });
  // First what is new, then what was: nobody is without a role in between.
  const setRole = (to: string) =>
    make(async () => {
      if (to) await into(to, { add: [u.username] });
      for (const r of ROLES) if (r.group !== to && u.groups.includes(r.group)) await into(r.group, { remove: [u.username] });
    });
  const setGroups = (to: string[]) =>
    make(async () => {
      const was = inGroups.map((g) => g.name);
      for (const g of to) if (!was.includes(g)) await into(g, { add: [u.username] });
      for (const g of was) if (!to.includes(g)) await into(g, { remove: [u.username] });
    });
  const setSide = (to: string, el: HTMLElement) =>
    to === "outside"
      ? ask(el, { title: `Is ${first} from outside the company?`, text: "They then open only the apps you let them in to, and no longer what is open to everyone who works here.", yes: "From outside", does: () => carry(() => into(GUESTS, { add: [u.username] })) })
      : ask(el, { title: `Does ${first} work here now?`, text: "They then open everything that is open to everyone who works here.", yes: "Works here", does: () => carry(() => into(GUESTS, { remove: [u.username] })) });
  const change = (body: { name?: string; email?: string }) => make(() => send("patch", "/v0/users/{name}", { at, body }));
  const setApps = (to: string[]) => make(() => send("put", "/v0/users/{name}/apps", { at, body: { apps: to } }));
  const setEnd = (to?: string) => make(() => (to ? send("put", "/v0/users/{name}/leave", { at, body: { at: to } }) : send("delete", "/v0/users/{name}/leave", { at })));

  // --- Leaving the company
  const box = $derived(boxes.value?.mailboxes.find((m) => m.name === u.username));
  const readers = $derived(
    (users.value ?? []).filter((x) => x.username !== u.username && x.active && !x.guest && !x.machine && boxes.value?.mailboxes.some((m) => m.name === x.username && m.person === "active")).sort((a, b) => a.name.localeCompare(b.name)),
  );
  const NOW = "now";
  let when = $state<string | undefined>(NOW), mail = $state<"shared" | "stays" | "goes">("stays"), reader = $state("");
  /** What only they open there stays shut for good. */
  const sealed = $derived((apps.value ?? []).filter((a) => a.sealed && !a.owner && (!a.groups.length || a.groups.some((g) => u.groups.includes(g)))).map((a) => a.title ?? a.name));
  const readsOn = $derived(mail === "shared" ? { mailbox: mail, reader } : { mailbox: mail });
  function leaves(el: HTMLElement) {
    const next = nextReader(u, readers, groups.value ?? []);
    when = u.leave?.at ?? NOW;
    reader = u.leave?.reader ?? next?.username ?? readers[0]?.username ?? "";
    mail = u.leave?.mailbox ?? (next ? "shared" : "stays");
    ask(el, { title: `${u.name} leaves`, yes: "Set it", bad: true, fields: leaving, ready: () => !!when && (mail !== "shared" || !!reader), does: () => carry(say) });
  }
  async function say() {
    if (when !== NOW) return send("put", "/v0/users/{name}/leave", { at, body: { at: when!, ...(box ? readsOn : {}) } });
    // First their mail to who reads on, so that none of it is out of reach if the rest fails.
    if (box && mail === "shared") {
      if (!boxes.value?.shared.some((s) => s.name === u.username)) await send("post", "/v0/users/{name}/mailbox/share", { at, body: { description: u.name } });
      await send("put", "/v0/shared-mailboxes/{name}/people/{username}", { at: { name: u.username, username: reader }, body: { sends: false } });
    }
    await send("delete", "/v0/users/{name}", { at, query: box && mail === "goes" ? { mailbox: true } : {} });
  }
  const mailThen = $derived(u.leave?.mailbox === "shared" ? `${personName(users.value, u.leave.reader ?? "")} reads it` : u.leave?.mailbox === "goes" ? "Deleted" : "Kept");
  const all = $derived.by(() => {
    const d = deeds(u, !!box), last = d.findIndex((x) => x.bad);
    if (!u.active || u.machine || !u.lastLogin || u.leave?.at && !u.guest) return d;
    return [...d.slice(0, last), { label: u.guest ? "It is over for them" : "They leave the company", icon: ByeIcon, bad: true, does: leaves }, ...d.slice(last)];
  });
  const guestApps = $derived((u.apps ?? []).map((a) => appTitle(apps.value, a)));
</script>

{#snippet leaving()}
  <Fact label="When">{#snippet control()}<Day label="When" at={when} first={{ value: NOW, label: "Right now" }} asked onset={(t) => void (when = t)} />{/snippet}</Fact>
  {#if box}
    <Fact label="Their mail">
      {#snippet control()}<Pick label="Their mail" value={mail} options={[...(readers.length ? [{ value: "shared" as const, label: "A colleague reads it", hint: "Also what still comes in." }] : []), { value: "stays", label: "It is kept", hint: "Nobody reads it for now." }, { value: "goes", label: "It is deleted with the account" }]} onpick={(v) => void (mail = v)} />{/snippet}
    </Fact>
    {#if mail === "shared"}<Fact label="Who reads it">{#snippet control()}<Pick label="Who reads it" value={reader} options={readers.map((r) => ({ value: r.username, label: r.name }))} onpick={(v) => void (reader = v)} />{/snippet}</Fact>{/if}
  {/if}
  <p class="px-1 py-1.5 text-muted-foreground">
    {when === NOW ? "They are out at once" : "Then they are out everywhere"}, and their computers lock. For 20 days you can bring them back, then the account goes.
    {#if u.ownApps?.length}Their own apps go with it: {u.ownApps.map((a) => a.title || a.name).join(", ")}.{/if}
    {#if sealed.length}What only {first} can open in {sealed.join(" and ")} stays shut for everyone, so let them share it first.{/if}
  </p>
{/snippet}

<Panel title={u.name}>
  {#snippet mark()}<Face name={u.name} {own} />{/snippet}
  {#key u.username}
  <Once about={about(u)} />
  {#if u.leave?.failed}<Notice title="Not all of it worked yet" text={u.leave.failed} />{/if}
  {#if mine && u.active && !u.lastLogin && !u.machine && !u.invite}
    <Notice title="{first} does not know of this account yet" text="Invite them, and they choose their own password."><Go does={() => invite(u)}>Invite {first}</Go></Notice>
  {:else if mine && u.active && !u.lastLogin && u.invite?.state === "expired"}
    <Notice title="The invitation ran out" text="{first} did not use it in time."><Go does={() => invite(u)}>Invite {first} again</Go></Notice>
  {/if}

  <Fact label="State"><Stand {...stands} /></Fact>
  {#if sets}
    <Fact label="Name">{#snippet control()}<Word label="Name" value={u.name} onkeep={(name) => (name ? change({ name }) : Promise.resolve(false))} />{/snippet}</Fact>
  {/if}
  {#if sets && !u.machine}
    <Fact label="Mail">{#snippet control()}<Word label="Mail" value={u.email ?? ""} most={254} placeholder="None" onkeep={(email) => change({ email })} />{/snippet}</Fact>
  {:else}
    <Fact label="Mail" text={u.email} />
  {/if}
  <Fact label="Signs in as" text={u.username} />
  {#if !u.machine}
    {#if sets && !own}
      <Fact label="Who">{#snippet control()}<Pick label="Who" value={u.guest ? "outside" : "here"} options={[{ value: "here", label: "Works here" }, { value: "outside", label: "From outside", hint: "A tax adviser, a freelancer, a customer." }]} onpick={setSide} />{/snippet}</Fact>
    {/if}
    {#if !u.guest}
      {#if sets && !own}
        <Fact label="Role">{#snippet control()}<Pick label="Role" value={role?.group ?? ""} options={roles} onpick={setRole} />{/snippet}</Fact>
      {:else}
        <Fact label="Role" text={role?.label} />
      {/if}
    {/if}
    {#if sets}
      <Fact label="Groups">{#snippet control()}<Ticks label="Groups" says={groupsSay} parts={groupTicks(groups.value)} picked={inGroups.map((g) => g.name)} onset={setGroups} />{/snippet}</Fact>
    {:else}
      <Fact label="Groups" text={groupsSay} />
    {/if}
    {#if u.guest && sets}
      <Fact label="Opens">{#snippet control()}<Ticks label="Opens" says={guestApps.join(", ") || "No app yet"} parts={[letsIn(apps.value).map((a) => ({ value: a.name, label: appTitle(apps.value, a.name) }))]} picked={u.apps ?? []} onset={setApps} />{/snippet}</Fact>
      <Fact label="Gets in until">{#snippet control()}<Day label="Gets in until" at={u.leave?.at ?? ""} first={{ value: "", label: "No end" }} onset={setEnd} />{/snippet}</Fact>
    {/if}
    <Fact label="Last here" text={stamp(u.lastLogin) || "Never"} />
    <Fact label="Invited" text={u.invite && !u.lastLogin ? `${stamp(u.invite.sentAt)}${u.invite.by ? ` by ${personName(users.value, u.invite.by)}` : ""}` : undefined} />
  {:else}
    <Fact label="Role" text={role?.label ?? "Uses the apps"} />
  {/if}
  <Fact label="Deleted on" text={stamp(u.deleteAt)} />

  {#if u.leave && !(u.guest && sets)}
    <Part title="Leaves">
      <Fact label="On" text={stamp(u.leave.at)} />
      {#if box || u.leave.mailbox !== "stays"}<Fact label="Their mail" text={mailThen} />{/if}
      {#if sets && !own}
        <div class="flex gap-2 px-1 py-1"><Go variant="secondary" does={leaves}>Change it</Go><Go variant="ghost" does={() => setEnd()}>{first} stays</Go></div>
      {/if}
    </Part>
  {/if}
  {#if mine && u.active && u.lastLogin && !u.machine}<SignedIn {u} />{/if}
  {#if u.apps?.length && !sets}
    <Part title="Was let in to" count={u.apps.length}>
      {#each u.apps as a (a)}<Line text={appTitle(apps.value, a)} href={appAt(apps.value, a)}>{#snippet mark()}<Logo names={[a]} title={appTitle(apps.value, a)} />{/snippet}</Line>{/each}
    </Part>
  {/if}
  {#if u.ownApps?.length}
    <Part title="Apps of their own" count={u.ownApps.length}>
      {#each u.ownApps as a (a.name)}<Line text={a.title || a.name} href={appAt(apps.value, a.name)}>{#snippet mark()}<Logo names={[a.name]} title={a.title || a.name} />{/snippet}</Line>{/each}
    </Part>
  {/if}
  {/key}
  {#snippet foot()}
    {#if u.email}<Tool label="Write a mail" icon={MailIcon} href="mailto:{u.email}" /><Tool label="Copy the address" copies={u.email} />{/if}
    {#if mine && !own}<span class="ml-auto"><More deeds={all} /></span>{/if}
  {/snippet}
</Panel>
