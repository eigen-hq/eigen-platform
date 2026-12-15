<script lang="ts">
  // One person, one click deeper (E-552): how they stand, what they open,
  // and the help an admin gives right here: a link to a new password, a
  // lost second factor, their groups and role, signing them out, locking
  // or removing them. An auditor reads it all and changes nothing.
  import { api, must } from "../../lib/api/client";
  import { made } from "../../lib/deploy";
  import { imageKey, logoKeys, mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { appsOf, firstName, marks, nameOf, ROLES, roleOf, teamsOf, type User } from "../../lib/team";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import type { TeamData } from "./data";
  import Secret from "./Secret.svelte";

  let { u, d, admin, me, onchanged, onnavigate }: { u: User; d: TeamData; admin: boolean; me: string; onchanged: () => Promise<void>; onnavigate: (href: string) => void } = $props();

  const first = $derived(firstName(u));
  const stands = $derived(marks(u, d.security));
  const role = $derived(roleOf(u));
  const groups = $derived(teamsOf(d.groups));
  const opens = $derived(appsOf(u, d.apps, d.groups));
  const self = $derived(u.username === me);
  const noFactor = $derived(!!d.security?.noSecondFactor.includes(u.username));
  const hasBox = $derived(!!d.boxes?.mailboxes.some((m) => m.name === u.username));
  // The roles this cell has a group for, so a pick lands somewhere.
  const roles = $derived(ROLES.filter((r) => d.groups.some((g) => g.name === r.group)));
  const day = (iso?: string) => (iso ? new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" }) : "");

  let busy = $state("");
  let failed = $state<{ error: unknown; again: () => void } | null>(null);
  let said = $state("");
  let secret = $state<{ label: string; value: string; note: string } | null>(null);
  let confirm = $state<"" | "factor" | "lock" | "remove" | "delete" | "withdraw">("");
  let withBox = $state(true);
  let edit = $state<{ name: string; email: string } | null>(null);
  // Role, sign-out, lock and removal sit one step deeper, as the artifact draws four rows.
  let more = $state(false);

  const p = () => ({ params: { path: { name: u.username } } });
  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    failed = null;
    secret = null;
    try {
      said = await run();
      confirm = "";
      await onchanged();
    } catch (e) {
      failed = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }

  // A link to set a new password: mailed where there is an address and a
  // mail server, else a one-time password to hand over, shown only now.
  async function invite(before = ""): Promise<string> {
    const inv = must(await api.POST("/v0/users/{name}/invite", p()));
    if (inv.mailed) return `${before}A link to set a new password is on its way to ${u.email}. It works until ${day(inv.expires)}.`;
    if (!inv.password) throw new Error("The invite came back without a one-time password.");
    secret = { label: `One-time password for ${first}`, value: inv.password, note: `Hand it over yourself, with the address ${inv.link}. It works once: ${first} sets their own password with it. Until then it signs in as ${first}, so give it only to them.` };
    return `${before}No mail went out${u.email ? "" : `: ${first} has no mail address`}. Hand over the one-time password below.`;
  }
  const later = (waits?: boolean) => (waits ? " Their mail passwords end once the mail server answers again." : "");

  const sendLink = () => act("invite", () => invite());
  const resetFactor = () =>
    act("factor", async () => {
      const r = must(await api.DELETE("/v0/users/{name}/authenticators", p()));
      if (!r.removed) return `${first} had no second factor, so nothing changed.${later(r.mailRevoking)}`;
      // The password ended with the devices: a new link is the way back.
      return invite(`${plural(r.removed, "device")} removed; ${first}'s password and sessions ended with them.${later(r.mailRevoking)} `);
    });
  const signOut = () =>
    act("sessions", async () => {
      const r = must(await api.DELETE("/v0/users/{name}/sessions", p()));
      return `${first} is signed out of the cell (${plural(r.ended, "session")}). Apps keep their own sessions until those run out.`;
    });
  const lock = () =>
    act("lock", async () => {
      const r = must(await api.POST("/v0/users/{name}/lock", p()));
      return `${first} is locked: no sign-in, and their sessions and open link ended. Their files and mail stay.${later(r.mailRevoking)}`;
    });
  const unlock = () =>
    act("unlock", async () => {
      must(await api.POST("/v0/users/{name}/unlock", p()));
      return u.deleteAt ? `${first} is back, in their groups. Old app passwords stay ended.` : `${first} can sign in again. Old app passwords stay ended.`;
    });
  const remove = (now: boolean) =>
    act(now ? "delete" : "remove", async () => {
      const mailbox = hasBox && (withBox || !!u.mailboxGoes);
      const gone = must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username }, query: { ...(now ? { now: true } : {}), ...(mailbox ? { mailbox: true } : {}) } } }));
      const own = gone?.ownApps?.length ? ` Their own ${plural(gone.ownApps.length, "app")} went with them.` : "";
      const box = !hasBox ? "" : mailbox ? " Their mailbox goes too." : " Their mailbox stays, under Mail.";
      if (now) return `${nameOf(u)} is deleted, for good.${own}${box}${later(gone?.mailRevoking)}`;
      const at = gone && "deleteAt" in gone ? gone.deleteAt : undefined;
      return `${first} is removed: locked now, deleted on ${day(at) || "the 20th day"}. Until then Restore brings them back.${own}${box}${later(gone?.mailRevoking)}`;
    });
  // An invitation nobody took up goes with its account: nothing of theirs is there yet (E-563).
  const withdraw = () =>
    act("withdraw", async () => {
      must(await api.DELETE("/v0/users/{name}", { params: { path: { name: u.username }, query: { now: true, ...(hasBox ? { mailbox: true } : {}) } } }));
      return `The invitation is withdrawn. ${first}'s link no longer works, and the account is gone.`;
    });
  // Their own app stays the company's only once it is set up for the company (E-193).
  async function share(app: string) {
    busy = `share/${app}`;
    failed = null;
    try {
      onnavigate(itemPath("/deploys", made(must(await api.POST("/v0/deploys", { body: { kind: "app", app } }))).name));
    } catch (e) {
      failed = { error: e, again: () => share(app) };
    } finally {
      busy = "";
    }
  }
  const member = (group: string, on: boolean) =>
    act(`g/${group}`, async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: group } }, body: on ? { add: [u.username] } : { remove: [u.username] } }));
      return on ? `${first} is in ${group} now and gets its apps at the next sign-in.` : `${first} left ${group}. Its apps close at the next sign-in.`;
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
      return r ? `${first} is ${r.label === "Admin" ? "an" : "a"} ${r.label.toLowerCase()} now: ${r.says}. It counts from their next sign-in.` : `${first} has no console role now: only their apps. It counts from their next sign-in.`;
    });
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
      secret = { label: `App password for ${nameOf(u)}`, value: t.token, note: "Shown only now. The script signs in to the API with it; the one before stopped working." };
      return "A new app password is made.";
    });
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">{[teamsOf(d.groups.filter((g) => u.groups.includes(g.name))).map((g) => g.name).join(", ") || "in no group yet", role?.label].filter(Boolean).join(" · ")}</span>
    <span class="ap-z">
      {#if stands.length}
        <span class="zs {stands[0]!.tone}"><i></i>{stands[0]!.text}</span>
      {:else}
        <span class="zs"><i></i>{u.machine ? "a script's account" : "all set"}</span>
      {/if}
    </span>
  </div>
  {#if admin}
    <span class="ap-a">
      {#if u.deleteAt}<button class="b p" disabled={!!busy} onclick={unlock}>Restore</button>
      {:else if !u.active}<button class="b p" disabled={!!busy} onclick={unlock}>Unlock</button>
      {:else if stands[0]?.kind === "new" && u.email}<button class="b p" disabled={!!busy} onclick={sendLink}>Send the link again</button>{/if}
    </span>
  {/if}
</div>

{#if said}<p class="said" role="status"><Icon name="check" size={14} />{said}</p>{/if}
{#if secret}<Secret {...secret} />{/if}
{#if failed}<Failure error={failed.error} onretry={failed.again} />{/if}

<div class="blk two">
  {#if u.invite && u.invite.state !== "accepted" && !u.machine}
    <Row icon="mail" title={u.invite.state === "expired" ? "Invitation ran out" : "Invitation waits"} note="sent {day(u.invite.sentAt)}{u.invite.by ? ` by ${u.invite.by}` : ''}{u.invite.expires ? `, the link ${u.invite.state === 'expired' ? 'worked until' : 'works until'} ${day(u.invite.expires)}` : ', a one-time password, valid until it is used'}">
      {#snippet trail()}{#if admin && u.active}<button class="b sm" disabled={!!busy} onclick={sendLink}>{busy === "invite" ? "Sending …" : "Send again"}</button>{#if !u.lastLogin && u.username !== me && confirm !== "withdraw"}<button class="b sm q" disabled={!!busy} onclick={() => (confirm = "withdraw")}>Withdraw</button>{/if}{/if}{/snippet}
    </Row>
    {#if confirm === "withdraw"}
      <div class="ask">
        <p>Withdraw the invitation? {first} never signed in, so the account goes with it and the link stops working. You can invite {first} again any time.</p>
        <span><button class="b p sm" disabled={!!busy} onclick={withdraw}>{busy === "withdraw" ? "Withdrawing …" : "Withdraw"}</button><button class="b sm" onclick={() => (confirm = "")}>Keep</button></span>
      </div>
    {/if}
  {/if}
  <Row icon="login" title="Last signed in" note={u.lastLogin ? ago(u.lastLogin) : u.machine ? "a script signs in with its app password" : "never yet"} />
  {#if u.machine}
    <Row icon="key" title="App password" note="for the script that signs in as this account">
      {#snippet trail()}{#if admin}<button class="b sm" disabled={!!busy} onclick={appPassword}>New app password</button>{/if}{/snippet}
    </Row>
  {:else}
    <Row icon="lock" title="Password" note={u.active ? `${first} cannot get in? A link sets a new password.` : "locked: unlock first, then send a link"}>
      {#snippet trail()}{#if admin && u.active}<button class="b sm" disabled={!!busy} onclick={sendLink}>{busy === "invite" ? "Sending …" : "Send a link"}</button>{/if}{/snippet}
    </Row>
    <Row icon="shield" title="Second factor" note={noFactor ? (d.policy?.secondFactorRequired ? `missing: ${first} sets one up at the next sign-in` : "missing: a password alone signs in as them") : "set up"}>
      {#snippet trail()}{#if admin && !self && !noFactor && confirm !== "factor"}<button class="b sm" disabled={!!busy} onclick={() => (confirm = "factor")}>Lost it</button>{/if}{/snippet}
    </Row>
    {#if confirm === "factor"}
      <div class="ask">
        <p>Remove {first}'s second factor? Their password and sessions end too; a link then sets a new password{d.policy?.secondFactorRequired ? ", and the next sign-in a new second factor" : ""}.</p>
        <span><button class="b p sm" disabled={!!busy} onclick={resetFactor}>Remove it</button><button class="b sm" onclick={() => (confirm = "")}>Keep</button></span>
      </div>
    {/if}
  {/if}
  <Row icon="team" title="Groups" note={`decide which apps ${first} opens`}>
    {#snippet trail()}<a class="lk" href="/access">Access ›</a>{/snippet}
  </Row>
  {#if groups.length}
    <div class="pline chips" role="group" aria-label="{first}'s groups">
      {#each groups as g (g.name)}
        {@const on = u.groups.includes(g.name)}
        {#if admin && !u.deleteAt}
          <button type="button" class:on aria-pressed={on} disabled={!!busy} onclick={() => member(g.name, !on)}>{#if on}<Icon name="check" size={12} />{/if}{g.name}</button>
        {:else if on}<span class="on">{g.name}</span>{/if}
      {/each}
    </div>
  {/if}
  {#if !more && !confirm}
    <Row icon="dots" title="More for {first}" note={u.deleteAt ? "delete for good" : [roles.length && !u.machine ? "console role" : "", admin && !self ? "sign out, lock, remove" : ""].filter(Boolean).join("; ") || "nothing else"}>
      {#snippet trail()}<button class="b sm" onclick={() => (more = true)}>Show</button>{/snippet}
    </Row>
  {/if}
  {#if more || confirm}
  {#if roles.length && !u.machine}
    <Row icon="home" title="Console" note={role ? `${role.label}: ${role.says}` : "no role: only their own apps"} />
    {#if admin && !self && !u.deleteAt}
      <div class="pline chips" role="group" aria-label="{first}'s role in the console">
        {#each [...roles.map((r) => [r.group, r.label] as const), ["", "None"] as const] as [g, l] (g)}
          {@const on = (role?.group ?? "") === g}
          <button type="button" class:on aria-pressed={on} disabled={!!busy} onclick={() => !on && setRole(g)}>{l}</button>
        {/each}
      </div>
    {/if}
  {/if}
  {#if admin && !self && !u.deleteAt}
    <Row icon="out" title="Signed in somewhere else" note="ends every session the cell gave out">
      {#snippet trail()}<button class="b sm" disabled={!!busy} onclick={signOut}>Sign out everywhere</button>{/snippet}
    </Row>
    {#if u.active}
      <Row icon="lock" title="Leaves, or is not to be trusted" note="locked: no sign-in until you unlock">
        {#snippet trail()}{#if confirm !== "lock"}<button class="b sm" disabled={!!busy} onclick={() => (confirm = "lock")}>Lock</button>{/if}{/snippet}
      </Row>
      {#if confirm === "lock"}
        <div class="ask">
          <p>Lock {first}? They sign in nowhere from now on, and their sessions{hasBox ? ", mail passwords" : ""} and open link end. Their files and mail stay.</p>
          <span><button class="b p sm" disabled={!!busy} onclick={lock}>Lock</button><button class="b sm" onclick={() => (confirm = "")}>Keep</button></span>
        </div>
      {/if}
    {/if}
    <Row icon="x" title="Remove {first}" note="locked now, deleted after 20 days; until then it can be undone">
      {#snippet trail()}{#if confirm !== "remove"}<button class="b sm" disabled={!!busy} onclick={() => ((confirm = "remove"), (withBox = true))}>Remove</button>{/if}{/snippet}
    </Row>
  {:else if admin && u.deleteAt}
    <Row icon="x" title="Deleted on {day(u.deleteAt)}" note="Restore brings {first} back, in their groups, until then">
      {#snippet trail()}{#if confirm !== "delete"}<button class="b sm" disabled={!!busy} onclick={() => ((confirm = "delete"), (withBox = true))}>Delete now</button>{/if}{/snippet}
    </Row>
  {/if}
  {#if confirm === "remove" || confirm === "delete"}
    <div class="ask">
      <p>{confirm === "delete" ? `Delete ${nameOf(u)} for good? This cannot be undone.` : `Remove ${first}? They are locked at once and deleted after 20 days; Restore brings them back until then.`}</p>
      {#if u.ownApps?.length && !u.deleteAt}
        <p>{u.ownApps.length === 1 ? "Their own app goes" : `Their ${u.ownApps.length} own apps go`} with them, with the data, and Restore does not bring {u.ownApps.length === 1 ? "it" : "them"} back:</p>
        {#each u.ownApps as a (a.name)}
          <Row title={a.title} note={a.assistant ? "their assistant" : "their own app"}>
            {#snippet lead()}<AppIcon title={a.title} mark={mark([a.image ? imageKey(a.image) : "", a.name].filter(Boolean))} size={32} />{/snippet}
            {#snippet trail()}{#if !a.assistant}<button class="b sm" disabled={!!busy} onclick={() => share(a.name)}>Keep it for the company</button>{/if}{/snippet}
          </Row>
        {/each}
      {/if}
      {#if hasBox && !u.mailboxGoes}<label class="pick"><input type="checkbox" bind:checked={withBox} />Their mailbox and its mail go too</label>{/if}
      <span><button class="b p sm" disabled={!!busy} onclick={() => remove(confirm === "delete")}>{confirm === "delete" ? "Delete now" : "Remove"}</button><button class="b sm" onclick={() => (confirm = "")}>Keep</button></span>
    </div>
  {/if}
  {/if}
</div>

{#if !u.deleteAt && u.active}
  <span class="cap2 apc">Opens {plural(opens.length, "app")}</span>
  <div class="pchips">
    {#each opens as a (a.name)}<a href={itemPath("/apps", a.name)}><AppIcon title={a.title || a.name} mark={mark(logoKeys(a))} size={24} />{a.title || a.name}</a>{:else}<span class="none">none yet: put {first} in a group, or open an app to everyone</span>{/each}
  </div>
{/if}

{#if admin && edit}
  <form class="edit" onsubmit={(e) => (e.preventDefault(), save())}>
    <label>Name<input bind:value={edit.name} required autocomplete="off" /></label>
    <label>Mail address<input type="email" bind:value={edit.email} autocomplete="off" placeholder="empty: links come to you to hand over" /></label>
    <span><button class="b p sm" disabled={!!busy}>Save</button><button type="button" class="b sm" onclick={() => (edit = null)}>Cancel</button></span>
  </form>
{:else if admin && !u.deleteAt}
  <p class="more"><button class="lk" onclick={() => (edit = { name: u.name, email: u.email ?? "" })}>Change name or mail address</button></p>
{/if}

<Tech cells={[["Username", u.username], ["Mail address", u.email || "none"], ["Known to apps as", u.address || "not yet"], ["Groups", u.groups.join(", ") || "none"]]} />

<style>
  .ap-h {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    margin: 0 0 var(--s3);
  }
  .ap-s {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .ap-n {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ap-z {
    display: flex;
    align-items: center;
    gap: 6px 12px;
    flex-wrap: wrap;
    font-size: var(--t-sm);
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }
  .zs.warn i {
    background: var(--warn);
  }
  .zs.idle i,
  .zs.sleep i {
    background: color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .zs.sleep {
    color: var(--mute);
  }
  .said {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .blk {
    border-radius: var(--r-md);
    background: var(--bg-page);
    padding: 4px 16px;
  }
  .blk :global(.prow .mt.neu) {
    background: var(--surface);
  }
  /* Narrow: what one can do goes under the row instead of squeezing it. */
  @media (max-width: 520px) {
    .two :global(.prow) {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .two :global(.prow .tr) {
      grid-column: 2;
      justify-self: start;
      flex-wrap: wrap;
    }
  }
  .chips {
    gap: 6px;
  }
  .chips button,
  .chips span {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-cap);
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
  .chips button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .ask {
    display: grid;
    gap: 8px;
    padding: 8px 0 12px 44px;
    font-size: var(--t-sm);
  }
  .ask p {
    margin: 0;
  }
  .ask span,
  .edit span {
    display: flex;
    gap: 6px;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-sm);
  }
  .apc {
    margin: var(--s4) 0 8px;
  }
  .pchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .pchips a {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--ink);
    text-decoration: none;
  }
  .pchips a:hover {
    background: var(--tint2);
  }
  .none {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .more {
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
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
  .edit input {
    height: 36px;
    padding: 0 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
  }
</style>
