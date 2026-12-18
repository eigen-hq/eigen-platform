<script lang="ts">
  // What an app does in a person's name (E-445, E-529): its tools for
  // people's own assistants through the MCP gateway, the platform's
  // operations it calls for the person signed in to it, and the other apps
  // it uses or that use it, always with that person's rights and no more.
  // The way first, as a picture; the token and the operations one click deeper.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { obj, open, type Change } from "../../../lib/change";
  import { itemPath } from "../../../lib/route";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Stations from "../../../ds/viz/Stations.svelte";

  type App = components["schemas"]["App"];
  type Group = components["schemas"]["Group"];
  let {
    app,
    admin,
    changes,
    ask,
    onuse,
  }: {
    app: App;
    admin: boolean;
    changes: Change[];
    ask: (patch: Record<string, unknown>, reason: string) => Promise<void>;
    /** Replaces the apps whose tools it uses for people (setAppTools). */
    onuse: (appTools: { app: string; groups?: string[] }[], reason: string) => Promise<void>;
  } = $props();

  const title = $derived(app.title || app.name);
  const spec = $derived(obj(app.spec));
  const oidc = $derived(obj(obj(spec.access).auth).mode === "oidc");
  const tools = $derived(!!spec.mcp && oidc);
  const ops = $derived(app.platformApi);
  const hears = $derived(!!obj(spec.access).platformEvents);
  const pending = $derived(changes.some((c) => open(c) && c.action === "update" && "platformApi" in obj(obj(c.patch).access)));
  const uses = $derived(app.appTools);
  const usedBy = $derived(app.usedBy);
  const canGrant = $derived(admin && oidc && !spec.copyOf);
  const pendingTools = $derived(changes.some((c) => open(c) && c.action === "update" && "appTools" in obj(obj(c.patch).access)));
  const forWhom = (groups: string[]) => (groups.length ? `${groups.join(", ")} and their teams` : "everyone who may open both apps");

  let busy = $state("");
  let failed = $state<unknown>(null);
  let doing = $state("");

  // Another app's tools for people: the picker reads the apps and groups.
  let picking = $state<{ apps: App[]; groups: Group[] } | null>(null);
  let pickApp = $state("");
  let pickGroups = $state<string[]>([]);
  const choices = $derived((picking?.apps ?? []).filter((a) => a.name !== app.name && !!obj(a.spec).mcp && !obj(a.spec).copyOf && !uses.some((u) => u.app === a.name)));
  const current = () => uses.map((u) => ({ app: u.app, groups: u.groups }));

  async function startGrant() {
    failed = null;
    doing = "reading the apps and groups of the cell";
    try {
      const [apps, groups] = await Promise.all([api.GET("/v0/apps"), api.GET("/v0/groups")]);
      picking = { apps: must(apps), groups: must(groups) };
      pickApp = choices[0]?.name ?? "";
      pickGroups = [];
    } catch (e) {
      failed = e;
    }
  }
  // Every right is a change: a new one waits for an admin's yes (E-95),
  // taking one away too, which a manager may approve.
  async function propose(send: () => Promise<void>, key: string, what: string) {
    if (busy) return;
    busy = key;
    failed = null;
    doing = what;
    try {
      await send();
      picking = null;
    } catch (e) {
      failed = e;
    } finally {
      busy = "";
    }
  }
  function grant() {
    const t = choices.find((a) => a.name === pickApp);
    if (!t) return;
    const other = t.title || t.name;
    return propose(() => onuse([...current(), { app: t.name, groups: pickGroups }], `Let ${title} use ${other} for ${forWhom(pickGroups)}, from the console`), "grant", `letting ${title} use ${other}`);
  }
  const dropTools = (u: { app: string; title: string }) =>
    propose(() => onuse(current().filter((x) => x.app !== u.app), `Stop ${title} from using ${u.app} for people, from the console`), u.app, `taking ${u.title} away from ${title}`);
  // Least privilege: an admin takes one operation away.
  const drop = (op: string) =>
    propose(() => ask({ access: { platformApi: ops.map((o) => o.operation).filter((o) => o !== op) } }, `Stop ${title} from calling ${op} for people, from the console`), op, `taking that away from ${title}`);

  const ways = $derived([tools ? "assistants" : "", ops.length ? plural(ops.length, "thing") + " on the platform" : "", uses.length ? plural(uses.length, "app") + " it uses" : ""].filter(Boolean));
</script>

<div class="ap-h">
  <div class="ap-s">
    <span class="ap-n">What {title} does for a person, with only that person's rights.</span>
    <span class="ap-z">
      {#if pending || pendingTools}<span class="zs wait"><i></i>A change waits for a decision</span>
      {:else}<span class="zs {ways.length || usedBy.length ? 'ok' : 'none'}"><i></i>{ways.length || usedBy.length ? "Only as the person" : "Acts for nobody yet"}</span>{/if}
      {#if usedBy.length}<span>{plural(usedBy.length, "app uses", "apps use")} it</span>{/if}
    </span>
  </div>
</div>

{#if tools}
  <h3 class="ax-h">For people's own assistants</h3>
  <Stations
    label="How a person's assistant reaches {title}"
    steps={[
      { icon: "user", title: "A person", note: "signed in to their assistant" },
      { icon: "ai", title: "Their assistant", note: "Claude, ChatGPT and others" },
      { icon: "shield", title: "The gateway", note: "hands over a token of the person", key: true },
      { icon: "apps", title, note: "checks who it is itself" },
    ]}
  />
  <p class="ax-note">The cell's agents cannot use these tools: they hold no token of a person.</p>
  <Tech cells={distinct([["Token audience (aud)", `${app.name}, the app's own client, alone`], ["Gateway (azp)", `cell-mcp, the gateway's client; ${title} pins it`], ["Person (sub)", "the person's account ID, as at their sign-in"], ["Type (typ)", "Bearer, lasting five minutes"]])} />
{/if}

{#if ops.length}
  <h3 class="ax-h">On the platform</h3>
  <p class="ax-says">{title} asks the platform for the person signed in to it, for {ops.length === 1 ? "this one thing" : `these ${ops.length} things`} only. The platform refuses it everything else.</p>
  <div class="ax-card">
    {#each ops as o (o.operation)}
      <Row icon="server" title={o.says || o.operation} note={o.path ? "" : "The platform has no such operation"}>
        {#snippet trail()}
          {#if admin && !pending}<button class="lk" disabled={!!busy} aria-label="Stop {title} from calling {o.operation}" onclick={() => drop(o.operation)}>{busy === o.operation ? "Asking" : "Take away"}</button>{/if}
        {/snippet}
      </Row>
    {/each}
  </div>
  {#if pending}<p class="ax-note">A change of this list waits for a decision.</p>{/if}
  <Tech cells={distinct(ops.map((o) => [o.operation, o.path ? `${o.method} ${o.path}` : "No such operation"] as [string, string]))} />
{/if}

{#if uses.length || usedBy.length || canGrant}
  <h3 class="ax-h">Other apps, as the person</h3>
  {#if uses.length || usedBy.length}
    <div class="ax-card">
      {#each uses as u (u.app)}
        <Row icon="apps" title="Uses {u.title}" note={u.tools ? `For ${forWhom(u.groups)}` : `${u.title} offers no tools now, so this does nothing yet`}>
          {#snippet trail()}
            <a class="lk" href={itemPath("/apps", u.app)}>Open ›</a>
            {#if admin && !pendingTools}<button class="lk" disabled={!!busy} aria-label="Stop {title} from using {u.title}" onclick={() => dropTools(u)}>{busy === u.app ? "Asking" : "Take away"}</button>{/if}
          {/snippet}
        </Row>
      {/each}
      {#each usedBy as u (u.app)}
        <Row icon="apps" title="{u.title} uses it" note="For {forWhom(u.groups)}; taken away on {u.title}'s page" href={itemPath("/apps", u.app)} />
      {/each}
    </div>
    <p class="ax-note">Each app decides what the person sees in it; for anyone else the other app gets nothing.</p>
  {/if}
  {#if pendingTools}<p class="ax-note">A change of the apps {title} uses waits for a decision.</p>
  {:else if canGrant && !picking}<div class="ax-acts gap"><button class="b" onclick={startGrant}><Icon name="plus" size={13} />Let it use another app</button></div>{/if}
  {#if picking && !pendingTools}
    {#if choices.length}
      <form class="ax-form gap" onsubmit={(e) => (e.preventDefault(), grant())}>
        <label class="ax-fl">App<select bind:value={pickApp}>{#each choices as a (a.name)}<option value={a.name}>{a.title || a.name}</option>{/each}</select></label>
        <span class="ax-fl">For whom
          <span class="ax-chips">
            {#each picking.groups as g (g.name)}
              {@const on = pickGroups.includes(g.name)}
              <button type="button" class:on aria-pressed={on} title="{g.kind}{g.parent ? ` of ${g.parent}` : ''}" onclick={() => (pickGroups = on ? pickGroups.filter((x) => x !== g.name) : [...pickGroups, g.name])}>{#if on}<Icon name="check" size={12} />{/if}{g.name}</button>
            {/each}
          </span>
        </span>
        <p class="ax-note">{pickGroups.length ? `Only for ${pickGroups.join(", ")} and their teams` : "No group picked: for everyone who may open both apps"}. {title} then acts in that app as the person, with that person's rights there. An admin approves it like any change.</p>
        <div class="ax-acts">
          <button class="b p" type="submit" disabled={!pickApp || !!busy}>{busy === "grant" ? "Asking" : "Propose"}</button>
          <button class="b" type="button" onclick={() => (picking = null)}>Cancel</button>
        </div>
      </form>
    {:else}
      <p class="ax-note">No other app of the cell offers tools (MCP) yet, so there is nothing {title} could use.</p>
      <div class="ax-acts gap"><button class="b" onclick={() => (picking = null)}>Close</button></div>
    {/if}
  {/if}
{/if}

{#if hears}
  <h3 class="ax-h">News from the platform</h3>
  <div class="ax-card">
    <Row icon="bell" title="It hears when people's requests change" note="Only that it changed and whose it is; it reads the rest as that person" />
  </div>
{/if}

{#if failed}<div class="gap"><Failure error={failed} {doing} /></div>{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
</style>
