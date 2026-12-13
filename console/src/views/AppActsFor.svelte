<script lang="ts">
  // What an app does in a person's name (E-445): its tools, which people's
  // own assistants call through the MCP gateway, and the platform's
  // operations it calls for the person signed in to it. Both with that
  // person's rights and no more. The chain first, as a picture; the token's
  // claims for the app's maintainers one click deeper. And the other apps
  // whose tools it uses for that person, or that use its tools (E-527).
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Failure from "../lib/ui/Failure.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type App = components["schemas"]["App"];
  type Group = components["schemas"]["Group"];
  let {
    app,
    admin,
    changes,
    ask,
  }: { app: App; admin: boolean; changes: Change[]; ask: (patch: Record<string, unknown>, reason: string) => Promise<void> } = $props();

  const title = $derived(app.title || app.name);
  const spec = $derived(obj(app.spec));
  const tools = $derived(!!spec.mcp && obj(obj(spec.access).auth).mode === "oidc");
  const ops = $derived(app.platformApi);
  const hears = $derived(!!obj(spec.access).platformEvents);
  const pending = $derived(changes.some((c) => open(c) && c.action === "update" && "platformApi" in obj(obj(c.patch).access)));
  let busy = $state("");
  let error = $state("");

  // Other apps (E-527): what it uses, who uses it, and the grant form.
  const uses = $derived(app.appTools);
  const usedBy = $derived(app.usedBy);
  const canGrant = $derived(admin && obj(obj(spec.access).auth).mode === "oidc" && !spec.copyOf);
  const pendingTools = $derived(changes.some((c) => open(c) && c.action === "update" && "appTools" in obj(obj(c.patch).access)));
  const forWhom = (groups: string[]) => (groups.length ? `${groups.join(", ")} and their teams` : "everyone who may open both apps");
  let failed = $state<unknown>("");
  let picking = $state<{ apps: App[]; groups: Group[] } | null>(null);
  let pickApp = $state("");
  let pickGroups = $state<string[]>([]);
  const choices = $derived(
    (picking?.apps ?? []).filter((a) => a.name !== app.name && !!obj(a.spec).mcp && !obj(a.spec).copyOf && !uses.some((u) => u.app === a.name)),
  );
  const current = () => uses.map((u) => ({ app: u.app, groups: u.groups }));

  async function startGrant() {
    failed = "";
    try {
      picking = { apps: must(await api.GET("/v0/apps")), groups: must(await api.GET("/v0/groups")) };
      pickApp = choices[0]?.name ?? "";
      pickGroups = [];
    } catch (e) {
      failed = e;
    }
  }
  // A new right waits for an admin's yes (E-95); taking one away too, as
  // a change of the manifest, which a manager may approve.
  async function setTools(next: { app: string; groups: string[] }[], reason: string, key: string) {
    if (busy) return;
    busy = key;
    failed = "";
    try {
      await ask({ access: { appTools: next } }, reason);
      picking = null;
    } catch (e) {
      failed = e;
    } finally {
      busy = "";
    }
  }
  const grant = () => {
    const t = choices.find((a) => a.name === pickApp);
    if (!t) return;
    return setTools([...current(), { app: t.name, groups: pickGroups }], `Let ${title} use ${t.title || t.name} for ${forWhom(pickGroups)}, from the console`, "grant");
  };
  const dropTools = (name: string) =>
    setTools(
      current().filter((u) => u.app !== name),
      `Stop ${title} from using ${name} for people, from the console`,
      name,
    );

  // Least privilege: an admin takes one operation away; the change waits
  // for approval like any other.
  async function drop(op: string) {
    if (busy) return;
    busy = op;
    error = "";
    try {
      await ask({ access: { platformApi: ops.map((o) => o.operation).filter((o) => o !== op) } }, `Stop ${title} from calling ${op} for people, from the console`);
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = "";
    }
  }
</script>

{#if tools || ops.length || hears || uses.length || usedBy.length || canGrant}
  <section class="sec" aria-labelledby="h-actsfor">
    <div class="sec-head">
      <h2 id="h-actsfor">In people's names</h2>
      <span>What {title} does for a person, with only that person's rights</span>
    </div>
    <ul class="list">
      {#if tools}
        <li class="row">
          <ol class="chain" aria-label="How a person's assistant reaches {title}">
            <li><Icon name="user" size={14} />Person</li>
            <li><Icon name="right" size={13} /><span><Icon name="spark" size={14} />Their assistant</span></li>
            <li><Icon name="right" size={13} /><span><Icon name="shield" size={14} />MCP gateway</span></li>
            <li class="end"><Icon name="right" size={13} /><span><Icon name="apps" size={14} />{title}</span></li>
          </ol>
          <p class="say">
            People's own assistants (Claude, ChatGPT, ...) use {title}'s tools as the person. The gateway hands {title} a signed token of that person, so {title} checks who
            it is itself. The cell's agents cannot use these tools: they hold no token of a person.
          </p>
          <details>
            <summary>The token {title} gets</summary>
            <dl class="claims">
              <dt>aud</dt>
              <dd><code>{app.name}</code>, the app's own client, alone</dd>
              <dt>azp</dt>
              <dd><CopyValue value="cell-mcp" label="the gateway's client ID" /> the gateway's client; {title} pins it</dd>
              <dt>sub</dt>
              <dd>the person's account ID, as at their sign-in</dd>
              <dt>typ</dt>
              <dd><code>Bearer</code>, lasting five minutes</dd>
            </dl>
          </details>
        </li>
      {/if}
      {#if ops.length}
        <li class="row">
          <ol class="chain" aria-label="How {title} reaches the platform">
            <li><Icon name="user" size={14} />Person signed in</li>
            <li><Icon name="right" size={13} /><span><Icon name="apps" size={14} />{title}</span></li>
            <li class="end"><Icon name="right" size={13} /><span><Icon name="cell" size={14} />The platform</span></li>
          </ol>
          <p class="say">{title} asks the platform for the person signed in to it, for these {ops.length === 1 ? "one thing" : `${ops.length} things`} only. The platform refuses it everything else.</p>
          <ul class="ops">
            {#each ops as o (o.operation)}
              <li>
                <span class="what">
                  {o.says || o.operation}
                  <small><Tag mono>{o.method || "?"}</Tag><code>{o.path || "No such operation"}</code><span class="id">{o.operation}</span></small>
                </span>
                {#if admin && !pending}
                  <Button kind="plain" size="sm" onclick={() => drop(o.operation)} disabled={!!busy} aria-label="Stop {title} from calling {o.operation}">
                    {busy === o.operation ? "Asking" : "Take away"}
                  </Button>
                {/if}
              </li>
            {/each}
          </ul>
        </li>
      {/if}
      {#each uses as u (u.app)}
        <li class="row">
          <ol class="chain" aria-label="How {title} reaches {u.title}">
            <li><Icon name="user" size={14} />Person signed in</li>
            <li><Icon name="right" size={13} /><span><Icon name="apps" size={14} />{title}</span></li>
            <li><Icon name="right" size={13} /><span><Icon name="shield" size={14} />MCP gateway</span></li>
            <li class="end"><Icon name="right" size={13} /><span><Icon name="apps" size={14} />{u.title}</span></li>
          </ol>
          <p class="say">
            {title} reads and writes in <a href={itemPath("/apps", u.app)}>{u.title}</a> as the person signed in to it, for {forWhom(u.groups)}. {u.title} decides what that
            person sees there; for anyone else {title} gets nothing.{u.tools ? "" : ` ${u.title} offers no tools now, so this does nothing yet.`}
          </p>
          {#if admin && !pendingTools}
            <span class="acts">
              <Button kind="plain" size="sm" onclick={() => dropTools(u.app)} disabled={!!busy} aria-label="Stop {title} from using {u.title}">
                {busy === u.app ? "Asking" : "Take away"}
              </Button>
            </span>
          {/if}
        </li>
      {/each}
      {#if usedBy.length}
        <li class="row">
          <p class="say">Other apps read and write in {title} as the person signed in to them, with that person's rights here:</p>
          <ul class="ops">
            {#each usedBy as u (u.app)}
              <li><span class="what"><a href={itemPath("/apps", u.app)}>{u.title}</a><small>For {forWhom(u.groups)}; it is taken away on {u.title}'s page</small></span></li>
            {/each}
          </ul>
        </li>
      {/if}
      {#if canGrant && !pendingTools}
        <li class="row">
          {#if picking}
            <fieldset class="pick">
              <legend>Let {title} use another app for people</legend>
              {#if choices.length}
                <label class="field-row">App <select class="input" bind:value={pickApp}>{#each choices as a (a.name)}<option value={a.name}>{a.title || a.name}</option>{/each}</select></label>
                <span class="hint">For whom</span>
                {#each picking.groups as g (g.name)}
                  <label
                    ><input
                      type="checkbox"
                      checked={pickGroups.includes(g.name)}
                      onchange={() => (pickGroups = pickGroups.includes(g.name) ? pickGroups.filter((x) => x !== g.name) : [...pickGroups, g.name])}
                    />{g.name}<small>{g.kind}{g.parent ? ` of ${g.parent}` : ""}</small></label
                  >
                {/each}
                <p class="hint">
                  {pickGroups.length ? `Only for ${pickGroups.join(", ")} and their teams` : "No group ticked: for everyone who may open both apps"}. {title} then acts in that app as the
                  person, with that person's rights there. An admin approves it like any change.
                </p>
                <span class="acts"
                  ><Button size="sm" disabled={!pickApp || !!busy} onclick={grant}>{busy === "grant" ? "Asking" : "Propose"}</Button><Button
                    kind="plain"
                    size="sm"
                    onclick={() => (picking = null)}>Cancel</Button
                  ></span
                >
              {:else}
                <p class="hint">No other app of the cell offers tools (MCP) yet, so there is nothing {title} could use.</p>
                <span class="acts"><Button kind="plain" size="sm" onclick={() => (picking = null)}>Close</Button></span>
              {/if}
            </fieldset>
          {:else}
            <span class="acts"><Button kind="outline" size="sm" onclick={startGrant}><Icon name="apps" size={14} />Let it use another app</Button></span>
          {/if}
        </li>
      {/if}
      {#if hears}
        <li class="row">
          <ol class="chain" aria-label="How {title} hears of changes">
            <li><Icon name="cell" size={14} />The platform</li>
            <li class="end"><Icon name="right" size={13} /><span><Icon name="apps" size={14} />{title}</span></li>
          </ol>
          <p class="say">The platform tells {title} when something its people asked for changes: only that it changed and whose it is. {title} reads the rest as that person.</p>
        </li>
      {/if}
    </ul>
    {#if pending}
      <p class="foot"><Icon name="clock" size={13} />A change of this list waits for a decision.</p>
    {/if}
    {#if error}
      <p class="foot bad" role="alert"><Icon name="alert" size={13} />{error}</p>
    {/if}
    {#if pendingTools}
      <p class="foot"><Icon name="clock" size={13} />A change of the apps {title} uses waits for a decision.</p>
    {/if}
    {#if failed}<Failure error={failed} />{/if}
  </section>
{/if}

<style>
  .row {
    display: grid;
    gap: 10px;
    padding: 14px 18px;
  }
  .chain {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .chain li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    color: var(--color-ink);
  }
  .chain li > :global(svg) {
    color: var(--color-muted);
  }
  /* Each step a chip; the arrow between them is outside. */
  .chain li:first-child,
  .chain li > span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 26px;
    padding: 0 10px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-chip);
    background: var(--color-surface);
  }
  .chain li span :global(svg),
  .chain li:first-child :global(svg) {
    color: var(--color-muted);
  }
  .chain li.end > span {
    border-color: var(--color-line-strong);
    font-weight: 500;
  }
  .say {
    margin: 0;
    font-size: 13.5px;
    line-height: 1.5;
    color: var(--color-text);
  }
  details summary {
    width: fit-content;
    font-size: 12.5px;
    color: var(--color-muted);
    cursor: pointer;
  }
  .claims {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 6px 14px;
    margin: 10px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .claims dt {
    font-family: var(--font-mono);
    color: var(--color-ink);
  }
  .claims dd {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .ops {
    display: grid;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .ops li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding: 8px 0;
    border-top: 1px solid var(--color-line);
  }
  .what {
    flex: 1 1 320px;
    font-size: 13.5px;
    color: var(--color-ink);
  }
  .what small {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: 4px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .what code {
    font-family: var(--font-mono);
    overflow-wrap: anywhere;
  }
  .id {
    font-family: var(--font-mono);
  }
  .acts {
    display: flex;
    gap: 6px;
  }
  .pick {
    display: grid;
    gap: 6px;
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-chip);
  }
  .pick legend {
    padding: 0 4px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .pick label {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 14px;
  }
  .pick small {
    color: var(--color-muted);
  }
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 10px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .foot.bad {
    color: var(--color-warn-text);
  }
</style>
