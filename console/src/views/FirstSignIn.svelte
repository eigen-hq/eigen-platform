<script lang="ts">
  // How an admin gets into a new app (E-420), whatever way the app hands
  // over its first login: the cell account, a password the platform made,
  // a token it printed, a file, its chart's Secret, a setup wizard or a
  // well-known default. While the app waits for its setup, only admins
  // reach it: the card walks them in, then opens it to the team.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { authMode } from "../lib/phase";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tile from "../lib/ui/Tile.svelte";

  type App = components["schemas"]["App"];
  type SignIn = components["schemas"]["SignInValue"];

  let { app, title, onsetup }: { app: App; title: string; onsetup: () => Promise<void> } = $props();

  let values = $state<SignIn[]>([]);
  let problem = $state("");
  let loaded = $state(false);
  let failed = $state<unknown>("");
  let shown = $state<Record<string, boolean>>({});
  let copied = $state("");
  let finishing = $state(false);
  let asked = $state<{ text: string; task?: string; bad?: boolean } | null>(null);

  const way = $derived(app.firstSignIn.way);
  const pending = $derived(app.firstSignIn.pending);
  // Ways that bring a value the platform reads once the app runs.
  const brings = $derived(["", "password", "command", "file", "log", "secret"].includes(way));

  // A new app hands over its value once it runs: read again every 10 s
  // until there is one, or a reason why not.
  const name = $derived(app.name);
  $effect(() => {
    const at = name;
    const waits = brings;
    let gone = false;
    let t: ReturnType<typeof setTimeout> | undefined;
    const read = () =>
      api
        .GET("/v0/apps/{name}/first-sign-in", { params: { path: { name: at } } })
        .then((r) => {
          if (gone) return;
          const d = must(r);
          values = d.values;
          problem = d.problem ?? "";
          loaded = true;
          failed = "";
          if (waits && !values.length && !problem) t = setTimeout(read, 10000);
        })
        .catch((e) => !gone && (failed = `How to sign in to ${title} could not be read: ${e instanceof Error ? e.message : String(e)}`));
    read();
    return () => {
      gone = true;
      clearTimeout(t);
    };
  });

  const show = $derived(loaded && (pending || values.length > 0 || !!problem || way === "cell"));
  const first = $derived(values[0]);
  const login = $derived(values.find((v) => v.login)?.login);
  // "adminPassword", "bootstrap-password": a name as the person reads it.
  const named = (l: string) => {
    const s = l.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/[_-]+/g, " ");
    return s.charAt(0).toUpperCase() + s.slice(1).toLowerCase();
  };
  const an = (w: string) => (/^[aeiou]/i.test(w) ? "an" : "a");
  // Who reaches it once its setup is done, in words.
  const after = $derived(
    authMode(app) === "none" ? "anyone with its address" : app.groups.length ? `members of ${[...new Set(app.groups)].join(", ")}` : "everyone with a cell account",
  );

  // What the person does to become its admin, in the app's terms.
  const lead = $derived.by(() => {
    switch (way || first?.source || "") {
      case "cell":
        return `Sign in with your cell account. The cell's admins are ${title}'s admins; everyone else signs in as a regular user.`;
      case "password":
        return `Sign in as ${login ?? "its admin"} with the password below. The platform made it when it installed ${title}.`;
      case "command":
        return `The platform made ${login ?? "an admin"} in ${title} for you. Sign in with the password below.`;
      case "log":
        return first
          ? `${title} printed ${an(first.label)} ${named(first.label).toLowerCase()} as it started. Enter it where ${title} asks for it.`
          : `${title} prints its first login as it starts. It shows here a minute after.`;
      case "file":
        return first ? `${title} wrote its first password to a file. Sign in${login ? ` as ${login}` : ""} with it.` : `${title} writes its first password to a file. It shows here once ${title} wrote it.`;
      case "secret":
        return `${title} made a password for its admin. Sign in${login ? ` as ${login}` : ""} with it.`;
      case "wizard":
        return `The first person who opens ${title} becomes its admin: that is you. Follow its setup to the end.`;
      case "default":
        return `${title} comes with a well-known login. Sign in as ${login ?? "its admin"} with the password below, then change the password in ${title} at once: anyone can look it up.`;
      default:
        return `${title} did not say how its first admin gets in. Open it: if it asks for a token or a password you do not have, ask the agent.`;
    }
  });

  async function copy(v: string) {
    try {
      await navigator.clipboard.writeText(v);
      copied = v;
      setTimeout(() => copied === v && (copied = ""), 1600);
    } catch (e) {
      failed = `Copying failed: ${e instanceof Error ? e.message : String(e)}. Show the value and select it instead.`;
    }
  }

  async function finish() {
    finishing = true;
    failed = "";
    try {
      await onsetup();
    } catch (e) {
      failed = e;
    } finally {
      finishing = false;
    }
  }

  async function ask() {
    asked = { text: "Asking" };
    try {
      const t = must(
        await api.POST("/v0/tasks", {
          body: { kind: "ask", app: app.name, input: `Signing in to ${title} the first time did not work. The platform says: ${problem} What should I do?` },
        }),
      );
      asked = { text: "Ops is looking into it.", task: t.name };
    } catch (e) {
      asked = { text: e instanceof Error ? e.message : String(e), bad: true };
    }
  }
</script>

{#snippet secret(v: SignIn)}
  <li class="value">
    {#if v.login}<p class="row login"><span class="label">Login</span><CopyValue value={v.login} label="login" /></p>{/if}
    <div class="row">
      <span class="label">{named(v.label)}</span>
      <code class="mono" class:masked={!shown[v.value]} aria-label={shown[v.value] ? undefined : `${named(v.label)}, hidden`}>{shown[v.value] ? v.value : "•".repeat(16)}</code>
      <span class="acts">
        <Button kind="outline" size="sm" onclick={() => (shown[v.value] = !shown[v.value])} aria-pressed={!!shown[v.value]}>
          <Icon name="eye" size={14} stroke={2} />{shown[v.value] ? "Hide" : "Show"}
        </Button>
        <Button kind="outline" size="sm" onclick={() => copy(v.value)}>
          <Icon name={copied === v.value ? "check" : "copy"} size={14} stroke={2} />{copied === v.value ? "Copied" : "Copy"}
        </Button>
      </span>
    </div>
    {#if v.context}
      <details>
        <summary>What {title} says about it</summary>
        <pre>{#each v.context.split(v.value) as part, i (i)}{#if i > 0}<mark>{shown[v.value] ? v.value : "•".repeat(16)}</mark>{/if}{part}{/each}</pre>
        {#if v.where}<small>From the log of {v.where}, as it started.</small>{/if}
      </details>
    {:else if v.where}
      <small class="where">From {v.where}.</small>
    {/if}
  </li>
{/snippet}

{#snippet trouble()}
  {#if problem}
    <div class="problem" role="status">
      <Icon name="alert" size={16} stroke={2} />
      <p>{problem}</p>
      {#if asked?.task}
        <a class="go" href={itemPath("/agents", asked.task)}>Follow Ops<Icon name="right" size={13} stroke={2} /></a>
      {:else}
        <Button kind="outline" size="sm" onclick={ask} disabled={asked?.text === "Asking"}><Icon name="spark" size={14} stroke={2} />Ask the agent</Button>
      {/if}
    </div>
    {#if asked && !asked.task}<p class:fail={asked.bad} class="said">{asked.text}</p>{/if}
  {/if}
{/snippet}

{#if show}
  <section class="first" class:pending aria-labelledby="h-first">
    <header>
      <Tile icon={pending ? "lock" : way === "cell" ? "users" : "key"} size={30} />
      <div>
        <h2 id="h-first">{pending ? `Finish setting up ${title}` : way === "cell" ? `Your team signs in to ${title} with their cell accounts` : `Sign in to ${title} as its admin`}</h2>
        {#if pending}
          <p class="guard"><Icon name="lock" size={13} stroke={2.2} />Only admins can open it, and its extra addresses and ports stay closed, until you finish its setup.</p>
        {/if}
      </div>
    </header>

    {#if pending}
      <ol class="steps">
        <li>
          <span class="n" aria-hidden="true">1</span>
          <div>
            <h3>Open {title}</h3>
            <p>It opens in a new tab; you are signed in with your cell account.</p>
            {#if app.url}<Button href={app.url} external size="sm">Open {title}<Icon name="external" size={14} stroke={2} /></Button>{/if}
          </div>
        </li>
        <li>
          <span class="n" aria-hidden="true">2</span>
          <div>
            <h3>Become its admin</h3>
            <p>{lead}</p>
            {#if values.length}<ul>{#each values as v (v.value)}{@render secret(v)}{/each}</ul>{/if}
            {@render trouble()}
          </div>
        </li>
        <li>
          <span class="n" aria-hidden="true">3</span>
          <div>
            <h3>Open it to your team</h3>
            <p>Once {title} is set up, {after} can open it.</p>
            <Button onclick={finish} disabled={finishing}><Icon name="check" size={14} stroke={2.2} />{finishing ? "Opening it" : "Setup done"}</Button>
          </div>
        </li>
      </ol>
    {:else}
      <p class="lead">{lead}</p>
      {#if values.length}<ul>{#each values as v (v.value)}{@render secret(v)}{/each}</ul>{/if}
      {@render trouble()}
      {#if app.url}<div class="open"><Button href={app.url} external kind="outline" size="sm">Open {title}<Icon name="external" size={14} stroke={2} /></Button></div>{/if}
    {/if}
  </section>
{/if}
{#if failed}<Failure error={failed} />{/if}

<style>
  .first {
    margin-top: 32px;
    padding: 20px 22px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .first.pending {
    border-color: var(--color-ink);
  }
  header {
    display: flex;
    gap: 14px;
    align-items: flex-start;
  }
  h2 {
    margin: 2px 0 0;
    font-size: 16px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .guard {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    margin: 8px 0 0;
    padding: 3px 10px;
    border-radius: 999px;
    background: var(--color-bg);
    border: 1px solid var(--color-hairline);
    color: var(--color-text);
    font-size: 13px;
  }
  .steps {
    display: grid;
    gap: 0;
    margin: 18px 0 0;
    padding: 0;
    list-style: none;
  }
  .steps > li {
    position: relative;
    display: grid;
    grid-template-columns: 26px 1fr;
    gap: 14px;
    padding-bottom: 18px;
  }
  .steps > li:last-child {
    padding-bottom: 0;
  }
  /* The steps as one connected path. */
  .steps > li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 12px;
    top: 28px;
    bottom: 2px;
    width: 2px;
    border-radius: 1px;
    background: var(--color-line);
  }
  .n {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--color-ink);
    color: var(--color-bg);
    font-size: 13px;
    font-weight: 600;
  }
  h3 {
    margin: 3px 0 4px;
    font-size: 14px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .steps p,
  .lead {
    margin: 0 0 10px;
    color: var(--color-text);
    max-width: 62ch;
  }
  .lead {
    margin-top: 14px;
  }
  ul {
    display: grid;
    gap: 12px;
    margin: 4px 0 10px;
    padding: 0;
    list-style: none;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .label {
    min-width: 7em;
    color: var(--color-text);
    font-weight: 500;
  }
  .row code {
    flex: 1 1 14em;
    min-width: 0;
    padding: 6px 10px;
    border-radius: var(--radius-tile);
    background: var(--color-bg);
    border: 1px solid var(--color-hairline);
    font-size: 14px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .row code.masked {
    color: var(--color-muted);
    letter-spacing: 0.08em;
  }
  .acts {
    display: inline-flex;
    gap: 6px;
  }
  .login {
    margin: 0 0 8px;
  }
  details {
    margin-top: 8px;
  }
  summary {
    width: fit-content;
    color: var(--color-muted);
    cursor: pointer;
  }
  summary:hover {
    color: var(--color-ink);
  }
  pre {
    margin: 8px 0 4px;
    padding: 10px 12px;
    border-radius: var(--radius-tile);
    background: var(--color-bg);
    border: 1px solid var(--color-hairline);
    font-family: var(--font-mono);
    font-size: 12.5px;
    line-height: 1.5;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--color-text);
  }
  mark {
    padding: 1px 3px;
    border-radius: 4px;
    background: var(--color-hover);
    color: var(--color-ink);
    font-weight: 600;
  }
  small,
  .where {
    display: block;
    margin-top: 6px;
    color: var(--color-muted);
  }
  .problem {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 10px;
    margin: 6px 0 10px;
    padding: 10px 12px;
    border-radius: var(--radius-tile);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  .problem p {
    flex: 1 1 24ch;
    margin: 0;
    color: inherit;
  }
  .said {
    margin: 0 0 10px;
    color: var(--color-muted);
  }
  .go {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    color: inherit;
    font-weight: 500;
  }
  .open {
    margin-top: 6px;
  }
  .fail {
    margin: 16px 0 0;
    color: var(--color-warn-text);
  }
</style>
