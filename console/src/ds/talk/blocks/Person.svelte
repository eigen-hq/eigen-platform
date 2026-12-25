<script lang="ts">
  // A person (E-560, the design's Person): how their account stands, and
  // locking or unlocking it as on their sheet under Team. A lock keeps
  // their files and mail; only an account with a role asks once more, so a
  // click an agent's answer put there never locks out an admin unawares.
  import { api, must } from "../../../lib/api/client";
  import { firstName, initials, marks, nameOf, teamsOf, untilWords, type User } from "../../../lib/team";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, maybe, me, Reading, weighty, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();
  const admin = isAdmin();

  const r = new Reading(async () => {
    const [users, groups, security] = await Promise.all([api.GET("/v0/users").then(must), api.GET("/v0/groups").then(must), maybe(api.GET("/v0/security").then(must))]);
    return { user: users.find((u) => u.username === b.subject), groups, security };
  }, () => onhide());
  const act = new Act(r.run);
  const p = (u: User) => ({ params: { path: { name: u.username } } });
  let sure = $state(false);

  const lock = (u: User) =>
    act.run("lock", async () => {
      sure = false;
      const x = must(await api.POST("/v0/users/{name}/lock", p(u)));
      return `${firstName(u)} is locked: no sign-in, and their sessions ended. Their files and mail stay.${x.mailRevoking ? " Their mail passwords end once the mail server answers again." : ""}`;
    });
  const unlock = (u: User) =>
    act.run("unlock", async () => {
      must(await api.POST("/v0/users/{name}/unlock", p(u)));
      return `${firstName(u)} can sign in again. Old app passwords stay ended.`;
    });
</script>

<Frame {r} {act} reading="reading {b.subject}'s account" doing="{b.subject}'s account" gone="{b.subject} is no longer in the cell.">
  {#snippet children(g)}
    {@const u = g.user}
    {#if !u}
      <p class="none">{b.subject} is no longer in the cell.</p>
    {:else}
      {@const m = marks(u, g.security)}
      {@const where = teamsOf(g.groups.filter((x) => u.groups.includes(x.name))).map((x) => x.title).join(", ")}
      <Row title={nameOf(u)} note={[u.guest ? `from outside, ${untilWords(u)}` : "", where, m[0]?.text ?? (u.machine ? "a script's account" : "all set")].filter(Boolean).join(" · ")} off={!u.active}>
        {#snippet lead()}<span class="fa" data-i={initials(nameOf(u))}></span>{/snippet}
        {#snippet trail()}
          {#if admin && !u.machine && u.username !== me()}
            {#if u.active}
              <button type="button" class="b sm" disabled={!!act.busy || sure} onclick={() => (weighty(u) ? (sure = true) : lock(u))}>Lock</button>
            {:else}
              <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => unlock(u)}>Unlock</button>
            {/if}
          {/if}
        {/snippet}
      </Row>
      {#if sure}
        <div class="pline0" role="alert">
          <span class="cap2">Lock {nameOf(u)}, {weighty(u)}?</span>
          <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => lock(u)}>Yes, lock</button>
          <button type="button" class="b sm" onclick={() => (sure = false)}>Cancel</button>
        </div>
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
</style>
