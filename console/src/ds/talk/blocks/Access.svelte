<script lang="ts">
  // Who opens an app (E-560, the design's Zugang and Recht): whether a
  // person or a group gets in, and the way in right here. A person gets in
  // through a group the app is open to, as on the Team page; a group by
  // opening the app to it, as under Access.
  import { api, must } from "../../../lib/api/client";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { appsOf, firstName, initials, isRoleGroup, nameOf, reach, teamsOf, type App, type Group, type User } from "../../../lib/team";
  import AppIcon from "../../AppIcon.svelte";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, decided, isAdmin, Reading, waits, type Props } from "./read.svelte";

  let { b, onhide }: Props = $props();
  const admin = isAdmin();
  type Got = { app: App; groups: Group[]; user?: User };

  const r = new Reading<Got>(async () => {
    const name = b.subject ?? "";
    const [app, groups, users] = await Promise.all([
      api.GET("/v0/apps/{name}", { params: { path: { name } } }).then(must),
      api.GET("/v0/groups").then(must),
      b.person ? api.GET("/v0/users").then(must) : Promise.resolve([]),
    ]);
    return { app, groups, user: users.find((u) => u.username === b.person) };
  }, () => onhide());
  const act = new Act(r.run);

  const title = (a: App) => a.title || a.name;
  // The groups a person may join to get in: the app's own, never a role.
  const ways = (g: Got) => g.app.groups.filter((x) => !isRoleGroup(x) && g.groups.some((y) => y.name === x));
  // The ways in for a person: join a group the app is open to, or open the
  // app to a group of their own. Each says what else it does.
  type Way = { kind: "join" | "open"; group: string; label: string; says: string };
  function waysFor(g: Got, u: User): Way[] {
    const join = ways(g).map((x) => ({ kind: "join" as const, group: x, label: `join ${x}`, says: `${firstName(u)} gets ${x}'s other apps too.` }));
    const own = teamsOf(g.groups.filter((x) => u.groups.includes(x.name) && !g.app.groups.includes(x.name)));
    const open = own.map((x) => ({ kind: "open" as const, group: x.name, label: `all of ${x.name}`, says: `Everyone in ${x.name} opens ${title(g.app)} then.` }));
    return [...join, ...open];
  }
  let pick = $state("");

  function giveTo(u: User, group: string, app: string) {
    return act.run("give", async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: group } }, body: { add: [u.username] } }));
      return `${firstName(u)} is in ${group} now and opens ${app} from the next sign-in.`;
    });
  }
  function takeFrom(u: User, group: string, app: string) {
    return act.run("take", async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: group } }, body: { remove: [u.username] } }));
      return `${firstName(u)} left ${group}. ${app} and the group's other apps close for them at the next sign-in.`;
    });
  }
  function openFor(a: App, group: string, on: boolean) {
    return act.run(on ? "give" : "take", async () => {
      const groups = on ? [...a.groups, group] : a.groups.filter((x) => x !== group);
      const c = await decided(must(await api.PUT("/v0/apps/{name}/access", { params: { path: { name: a.name } }, body: { groups, reason: `${on ? "opened to" : "closed for"} ${group}, from an agent's answer in the console` } })));
      if (waits(c)) return "Asked for. It waits for a yes under Changes.";
      return on ? `${group} opens ${title(a)} now, from their next sign-in.` : `${title(a)} is closed for ${group} from their next sign-in.`;
    });
  }
</script>

<Frame {r} {act} doing="who opens {b.subject}" gone="{b.subject} is no longer in the cell.">
  {#snippet children(g)}
    {@const a = g.app}
    {#if b.person}
      {@const u = g.user}
      {#if !u}
        <p class="none">{b.person} is no longer in the cell.</p>
      {:else}
        {@const opens = appsOf(u, [a], g.groups).length > 0}
        {@const mine = ways(g).filter((x) => u.groups.includes(x))}
        {@const everyone = reach(a, undefined) === "everyone"}
        <Row title={nameOf(u)} note={opens ? `opens ${title(a)}${everyone ? ", as everyone does" : mine.length ? ` through ${mine.join(", ")}` : ""}` : `does not open ${title(a)} yet`}>
          {#snippet lead()}<span class="fa">{initials(nameOf(u))}</span>{/snippet}
          {#snippet trail()}
            {#if admin && opens && mine.length === 1}
              <button type="button" class="b sm" disabled={!!act.busy} onclick={() => takeFrom(u, mine[0]!, title(a))}>Take back</button>
            {/if}
          {/snippet}
        </Row>
        {#if !opens}
          {@const w = waysFor(g, u)}
          <div class="pline">
            <AppIcon title={title(a)} mark={mark(logoKeys(a))} size={26} />
            {#if !admin}
              <span class="note">An admin gives access.</span>
            {:else if !w.length}
              <span class="note">Only the cell's admins open it now. <a class="lk" href={itemPath("/apps", a.name)}>Who may open it</a></span>
            {:else}
              {@const chosen = w.find((x) => `${x.kind}/${x.group}` === pick) ?? w[0]!}
              {#if w.length > 1}
                <span class="seg2" role="group" aria-label="How {firstName(u)} gets in">
                  {#each w as x (`${x.kind}/${x.group}`)}<button type="button" class:on={chosen === x} aria-pressed={chosen === x} onclick={() => (pick = `${x.kind}/${x.group}`)}>{x.label}</button>{/each}
                </span>
              {:else}
                <span class="note">{chosen.label}</span>
              {/if}
              <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => (chosen.kind === "join" ? giveTo(u, chosen.group, title(a)) : openFor(a, chosen.group, true))}>Give access</button>
            {/if}
          </div>
          {#if admin && w.length}<p class="note says">{(w.find((x) => `${x.kind}/${x.group}` === pick) ?? w[0]!).says}</p>{/if}
        {/if}
      {/if}
    {:else if b.group}
      {@const grp = g.groups.find((x) => x.name === b.group)}
      {#if !grp}
        <p class="none">The group {b.group} is gone.</p>
      {:else}
        {@const how = reach(a, grp)}
        <Row title={title(a)} note={how === "everyone" ? `${grp.name} opens it, as everyone does` : how === "parent" ? `${grp.name} opens it through ${grp.parent}` : how ? `${grp.name} opens it` : `${grp.name} has no access`}>
          {#snippet lead()}<AppIcon title={title(a)} mark={mark(logoKeys(a))} size={32} />{/snippet}
          {#snippet trail()}
            {#if admin && how === "direct"}
              <button type="button" class="b sm" disabled={!!act.busy} onclick={() => openFor(a, grp.name, false)}>Take back</button>
            {:else if admin && !how}
              <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => openFor(a, grp.name, true)}>Give access</button>
            {/if}
          {/snippet}
        </Row>
      {/if}
    {/if}
  {/snippet}
</Frame>

<style>
  .none,
  .note {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pline .b {
    margin-left: auto;
  }
  .says {
    padding: 0 0 4px 44px;
  }
  .seg2 button {
    border: 0;
    background: none;
    font: inherit;
    color: var(--mute);
    padding: 4px 12px;
    border-radius: var(--r-pill);
    cursor: pointer;
    white-space: nowrap;
  }
  .seg2 button.on {
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow-sm);
  }
</style>
