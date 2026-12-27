<script lang="ts">
  // Who opens an app (E-560, the design's Zugang and Recht): whether a
  // person or a group gets in, and the way in right here. A person gets in
  // alone (E-1137) or through a group the app is open to; a group by
  // opening the app to it, as under Access. Take back undoes what this card
  // did; it never takes a person out of a group they were in before, nor
  // closes an app to its last group, which would open it to everyone.
  // Someone from outside gets in by name (E-939), whatever the groups say.
  // Never for a script's account or the viewer's own.
  import { api, ApiError, must } from "../../../lib/api/client";
  import { changed } from "../../../lib/api/memory";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { setAccess } from "../../../lib/setaccess";
  import { appsOf, firstName, initials, letsIn, nameOf, reach, teamsOf, type App, type Group, type User } from "../../../lib/team";
  import { groupName, groupNames } from "../../../lib/groupname";
  import AppIcon from "../../AppIcon.svelte";
  import Row from "../../page/Row.svelte";
  import Frame from "./Frame.svelte";
  import { Act, isAdmin, me, Reading, waits, type Props } from "./read.svelte";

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
  // The groups a person may join to get in: the company's, never a role.
  const ways = (g: Got) => teamsOf(g.groups).filter((x) => g.app.groups.includes(x.name)).map((x) => x.name);
  // The ways in for a person: they alone, join a group the app is open to, or
  // open the app to a group of their own. Each says what else it does.
  type Way = { kind: "alone" | "join" | "open" | "name"; group: string; label: string; says: string };
  function waysFor(g: Got, u: User): Way[] {
    if (u.guest) return letsIn([g.app]).length ? [{ kind: "name", group: "", label: "by name", says: `${firstName(u)} is from outside: this opens ${title(g.app)} alone.` }] : [];
    const alone = { kind: "alone" as const, group: "", label: `only ${firstName(u)}`, says: `${firstName(u)} opens ${title(g.app)}, and nothing else changes.` };
    const join = ways(g).map((x) => ({ kind: "join" as const, group: x, label: `join ${groupName(x)}`, says: `${firstName(u)} gets ${groupName(x)}'s other apps too.` }));
    const own = teamsOf(g.groups.filter((x) => u.groups.includes(x.name) && !g.app.groups.includes(x.name)));
    const open = own.map((x) => ({ kind: "open" as const, group: x.name, label: `all of ${x.title}`, says: `Everyone in ${x.title} opens ${title(g.app)} then.` }));
    return [alone, ...join, ...open];
  }
  let pick = $state("");
  // What this card gave, to take back.
  let gave = $state<Way | null>(null);

  const byName = (u: User, a: App, on: boolean, w?: Way) =>
    act.run(on ? "give" : "take", async () => {
      // The list replaces theirs, and this card may be older than it: read anew, nothing kept from a moment ago.
      changed();
      const now = must(await api.GET("/v0/users/{name}", { params: { path: { name: u.username } } }));
      const rest = (now.apps ?? []).filter((x) => x !== a.name);
      must(await api.PUT("/v0/users/{name}/apps", { params: { path: { name: u.username } }, body: { apps: on ? [...rest, a.name] : rest } }));
      gave = w ?? null;
      return on ? `${firstName(u)} opens ${title(a)} now.` : `${title(a)} is closed for ${firstName(u)}.`;
    });
  const alone = (u: User, a: App, on: boolean, w?: Way) =>
    act.run(on ? "give" : "take", async () => {
      const c = await setAccess(a.name, { people: on ? { add: [u.username], remove: [] } : { add: [], remove: [u.username] } }, `${on ? "opened to" : "closed for"} ${nameOf(u)}, from an agent's answer in the console`);
      gave = w ?? null;
      if (c && waits(c)) return "Asked for. It waits for a yes under Changes.";
      return on ? `${firstName(u)} opens ${title(a)} now.` : `${title(a)} is closed for ${firstName(u)}.`;
    });
  function give(u: User, a: App, w: Way) {
    if (w.kind === "name") return byName(u, a, true, w);
    if (w.kind === "alone") return alone(u, a, true, w);
    if (w.kind === "open") return openFor(a, w.group, true, w);
    return act.run("give", async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: w.group } }, body: { add: [u.username] } }));
      gave = w;
      return `${firstName(u)} is in ${groupName(w.group)} now and opens ${title(a)} from the next sign-in.`;
    });
  }
  function takeBack(u: User, a: App, w: Way) {
    if (w.kind === "name") return byName(u, a, false);
    if (w.kind === "alone") return alone(u, a, false);
    if (w.kind === "open") return openFor(a, w.group, false);
    return act.run("take", async () => {
      must(await api.PATCH("/v0/groups/{name}/members", { params: { path: { name: w.group } }, body: { remove: [u.username] } }));
      gave = null;
      return `Taken back: ${firstName(u)} left ${groupName(w.group)} again.`;
    });
  }
  function openFor(a: App, group: string, on: boolean, w?: Way) {
    return act.run(on ? "give" : "take", async () => {
      // The same here.
      changed();
      const now = must(await api.GET("/v0/apps/{name}", { params: { path: { name: a.name } } }));
      if (a.groups.length && !now.groups.length) return `Everyone may open ${title(a)} by now, so I changed nothing.`;
      const groups = now.groups.filter((x) => x !== group);
      if (on) groups.push(group);
      else if (!groups.length) {
        await r.run();
        throw new ApiError({ error: `${groupName(group)} is the only group left that opens ${title(a)}`, code: "last-group", detail: "An app without a group is open to everyone, so I left it as it is.", next: [{ text: "Choose who opens it instead.", operation: "setAccess" }] });
      }
      const c = await setAccess(a.name, { groups }, `${on ? "opened to" : "closed for"} ${groupName(group)}, from an agent's answer in the console`);
      gave = on ? (w ?? null) : null;
      if (c && waits(c)) return "Asked for. It waits for a yes under Changes.";
      return on ? `${groupName(group)} opens ${title(a)} now, from their next sign-in.` : `${title(a)} is closed for ${groupName(group)} from their next sign-in.`;
    });
  }
</script>

<Frame {r} {act} reading="reading who opens {b.subject}" doing="who opens {b.subject}" gone="{b.subject} is no longer in the cell.">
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
        {@const may = admin && !u.machine && u.username !== me()}
        <Row title={nameOf(u)} note={opens ? `opens ${title(a)}${u.guest ? ", from outside" : everyone ? ", as everyone does" : mine.length ? ` through ${groupNames(mine).join(", ")}` : ""}` : `does not open ${title(a)} yet`}>
          {#snippet lead()}<span class="fa" data-i={initials(nameOf(u))}></span>{/snippet}
          {#snippet trail()}
            {#if may && opens && gave}
              {@const w = gave}
              <button type="button" class="b sm" disabled={!!act.busy} onclick={() => takeBack(u, a, w)}>Take back</button>
            {/if}
          {/snippet}
        </Row>
        {#if !opens}
          {@const w = waysFor(g, u)}
          <div class="pline">
            <AppIcon title={title(a)} mark={mark(logoKeys(a))} size={26} />
            {#if !may}
              <span class="note">{admin ? "This account gets in on its page under Team." : "An admin gives access."}</span>
            {:else if !w.length}
              <span class="note">{u.guest ? "Nobody from outside gets in to it now." : "Only the cell's admins open it now."} <a class="lk" href={itemPath("/apps", a.name)}>Who may open it</a></span>
            {:else}
              {@const chosen = w.find((x) => `${x.kind}/${x.group}` === pick) ?? w[0]!}
              {#if w.length > 1}
                <span class="seg2" role="group" aria-label="How {firstName(u)} gets in">
                  {#each w as x (`${x.kind}/${x.group}`)}<button type="button" class:on={chosen === x} aria-pressed={chosen === x} onclick={() => (pick = `${x.kind}/${x.group}`)}>{x.label}</button>{/each}
                </span>
              {:else}
                <span class="note">{chosen.label}</span>
              {/if}
              <button type="button" class="b sm p" disabled={!!act.busy} onclick={() => give(u, a, chosen)}>Give access</button>
            {/if}
          </div>
          {#if may && w.length}<p class="note says">{(w.find((x) => `${x.kind}/${x.group}` === pick) ?? w[0]!).says}</p>{/if}
        {/if}
      {/if}
    {:else if b.group}
      {@const grp = g.groups.find((x) => x.name === b.group)}
      {#if !grp}
        <p class="none">The group {b.group} is gone.</p>
      {:else}
        {@const how = reach(a, grp)}
        <Row title={title(a)} note={how === "everyone" ? `${grp.title} opens it, as everyone does` : how === "parent" ? `${grp.title} opens it through ${groupName(grp.parent ?? "")}` : how ? `${grp.title} opens it` : `${grp.title} has no access`}>
          {#snippet lead()}<AppIcon title={title(a)} mark={mark(logoKeys(a))} size={32} />{/snippet}
          {#snippet trail()}
            {#if admin && how === "direct" && a.groups.length > 1}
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
