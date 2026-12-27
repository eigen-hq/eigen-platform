<script lang="ts">
  // A new password for a person (E-560, the design's Passwort): a link to
  // set one, mailed where the cell sends mail, else a one-time password to
  // hand over, as on their sheet under Team. An account with a role asks
  // once more: the one-time password signs in as them.
  import { api, must } from "../../../lib/api/client";
  import { firstName, initials, nameOf, type User } from "../../../lib/team";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, me, Reading, weighty, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => ({ u: must(await api.GET("/v0/users")).find((u) => u.username === b.subject) }), () => onhide());
  const act = new Act(r.run);
  let secret = $state<{ value: string; link: string } | null>(null);
  let sure = $state(false);
  const day = (iso: string) => new Date(iso).toLocaleDateString("en", { month: "long", day: "numeric" });
  // The last invite (E-563): still open, run out, or used.
  const invited = (u: User) =>
    !u.invite ? "" : u.invite.state === "pending" ? `invited on ${day(u.invite.sentAt)}, not used yet` : u.invite.state === "expired" ? `the link of ${day(u.invite.sentAt)} ran out unused` : `set their password after the invite of ${day(u.invite.sentAt)}`;

  const send = (u: User) =>
    act.run("link", async () => {
      secret = null;
      sure = false;
      const inv = must(await api.POST("/v0/users/{name}/invite", { params: { path: { name: u.username } } }));
      if (inv.mailed) return `A link to set a new password is on its way to ${u.email}.${inv.expires ? ` It works until ${day(inv.expires)}.` : ""}`;
      if (!inv.password) throw new Error("The invite came back without a one-time password.");
      secret = { value: inv.password, link: inv.link ?? "" };
      return `No mail went out${u.email ? "" : `: ${firstName(u)} has no mail address`}. Hand over the one-time password below yourself.`;
    });
</script>

<Frame {r} {act} reading="loading a new password for {b.subject}" doing="a new password for {b.subject}" gone="{b.subject} is no longer in the cell.">
  {#snippet children({ u })}
    {#if !u}
      <p class="none">{b.subject} is no longer in the cell.</p>
    {:else}
      <Row title={nameOf(u)} note={secret ? "one-time password created" : invited(u) || (u.email ? `a link to a new password, to ${u.email}` : "a one-time password to hand over")}>
        {#snippet lead()}<span class="fa" data-i={initials(nameOf(u))}></span>{/snippet}
        {#snippet trail()}
          {#if admin && u.active && !u.machine && u.username !== me()}<button type="button" class="b sm p" disabled={!!act.busy || sure} onclick={() => (weighty(u) ? (sure = true) : send(u))}>{u.invite && u.invite.state !== "accepted" ? "Send again" : "Send link"}</button>{/if}
        {/snippet}
      </Row>
      {#if sure}
        <div class="pline0" role="alert">
          <span class="cap2">Reset the password of {nameOf(u)}, {weighty(u)}?</span>
          <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => send(u)}>Yes, reset</button>
          <button type="button" class="b sm" onclick={() => (sure = false)}>Cancel</button>
        </div>
      {/if}
      {#if secret}
        <p class="secret">
          <code>{secret.value}</code>
          <span>It works once{secret.link ? `, at ${secret.link}` : ""}: {firstName(u)} sets their own password with it. Until then it signs in as {firstName(u)}, so give it only to them.</span>
        </p>
      {/if}
    {/if}
  {/snippet}
</Frame>

<style>
  .none {
    margin: 0;
    padding: 8px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .secret {
    display: grid;
    gap: 4px;
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .secret code {
    justify-self: start;
    padding: 4px 8px;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    color: var(--ink);
    font-family: var(--font-mono, ui-monospace, monospace);
    user-select: all;
  }
</style>
