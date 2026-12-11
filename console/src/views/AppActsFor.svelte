<script lang="ts">
  // What an app does in a person's name (E-445): its tools, which people's
  // own assistants call through the MCP gateway, and the platform's
  // operations it calls for the person signed in to it. Both with that
  // person's rights and no more. The chain first, as a picture; the token's
  // claims for the app's maintainers one click deeper.
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type App = components["schemas"]["App"];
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

{#if tools || ops.length || hears}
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
