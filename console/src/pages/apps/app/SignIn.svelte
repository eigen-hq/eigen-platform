<script lang="ts">
  // How an admin gets into a new app (E-420), whatever way the app hands
  // over its first login: the cell account, a password the platform made,
  // a token it printed, a file, its chart's Secret, a setup wizard or a
  // well-known default. While the app waits for its setup, only admins
  // reach it: three steps walk them in, then open it to the team. A
  // password nobody knows any more is made anew here (E-635).
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { open } from "../../../lib/change";
  import { itemPath } from "../../../lib/route";
  import Failure from "../../../lib/ui/Failure.svelte";
  import { groupNames } from "../../../lib/groupname";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import type { AppPage } from "./page.svelte";
  import Sure from "./Sure.svelte";
  import { toClipboard } from "../../../lib/clipboard";

  type SignIn = components["schemas"]["SignInValue"];

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const title = $derived(s.title);

  let values = $state<SignIn[]>([]);
  let problem = $state("");
  let loaded = $state(false);
  let failed = $state<unknown>(null);
  let shown = $state<Record<string, boolean>>({});
  let said = $state<Record<string, boolean>>({});
  let copied = $state("");
  let finishing = $state(false);
  // The new password asked for here, and why it could not be asked for.
  let made = $state("");
  let refused = $state<unknown>(null);
  let asked = $state<{ text: string; task?: string; bad?: boolean } | null>(null);

  const way = $derived(app.firstSignIn.way);
  const pending = $derived(app.firstSignIn.pending);
  // Ways that bring a value the platform reads once the app runs.
  const brings = $derived(["", "password", "command", "file", "log", "secret"].includes(way));

  // The newest change that makes a new password; its end brings the value.
  const anew = $derived(s.changes.find((c) => c.action === "password"));
  const step = $derived(anew?.phase);
  const making = $derived(!!anew && open(anew));
  const broke = $derived(refused ?? (anew?.name === made && step === "Failed" ? anew?.message || `${title} did not take a new password.` : null));

  // A new app hands over its value once it runs: read again every 10 s
  // until there is one, or a reason why not.
  const name = $derived(app.name);
  let tries = $state(0);
  $effect(() => {
    const at = name;
    const waits = brings;
    void tries;
    void step;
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
          failed = null;
          if (waits && !values.length && !problem) t = setTimeout(read, 10000);
        })
        .catch((e: unknown) => !gone && (failed = e));
    read();
    return () => {
      gone = true;
      clearTimeout(t);
    };
  });

  const first = $derived(values[0]);
  const login = $derived(values.find((v) => v.login)?.login);
  // "adminPassword", "bootstrap-password": a name as the person reads it.
  const named = (l: string) => {
    const s = l.replace(/([a-z])([A-Z])/g, "$1 $2").replace(/[_-]+/g, " ");
    return s.charAt(0).toUpperCase() + s.slice(1).toLowerCase();
  };
  const an = (w: string) => (/^[aeiou]/i.test(w) ? "an" : "a");
  // Who reaches it once its setup is done, in words.
  const after = $derived(app.open ? "anyone with its address" : app.groups.length ? `members of ${groupNames(app.groups).join(", ")}` : "everyone who works here");

  // What the person does to become its admin, in the app's terms.
  const how = $derived.by(() => {
    if (first?.source === "reset") return `Sign in as ${login ?? "its admin"} with the new password below.`;
    switch (way || first?.source || "") {
      case "cell":
        return `Sign in with your cell account. The cell's admins are ${title}'s admins; everyone else signs in as a regular user.`;
      case "password":
        return `Sign in as ${login ?? "its admin"} with the password below. The platform made it when it installed ${title}.`;
      case "command":
        return `The platform created ${login ?? "an admin"} in ${title} for you. Sign in with the password below.`;
      case "log":
        return first ? `${title} printed ${an(first.label)} ${named(first.label).toLowerCase()} as it started. Enter it where ${title} asks for it.` : `${title} prints its first login as it starts. It shows here a minute after.`;
      case "file":
        return first ? `${title} wrote its first password to a file. Sign in${login ? ` as ${login}` : ""} with it.` : `${title} writes its first password to a file. It shows here once ${title} wrote it.`;
      case "secret":
        return `${title} made a password for its admin. Sign in${login ? ` as ${login}` : ""} with it.`;
      case "wizard":
        return pending ? `The first person who opens ${title} becomes its admin: that is you. Follow its setup to the end.` : `Whoever set ${title} up is its admin and chose the password.`;
      case "default":
        return `${title} comes with a well-known login. Sign in as ${login ?? "its admin"} with the password below, then change it in ${title} at once: anyone can look it up.`;
      default:
        return `${title} did not say how its first admin gets in. Open it; if it asks for a token or a password you do not have, ask the agent.`;
    }
  });

  async function copy(v: string) {
    try {
      await toClipboard(v);
      copied = v;
      setTimeout(() => copied === v && (copied = ""), 1600);
    } catch {
      shown[v] = true; // the value stays selectable
    }
  }
  async function finish() {
    finishing = true;
    failed = null;
    try {
      await s.finishSetup();
    } catch (e) {
      failed = e;
    } finally {
      finishing = false;
    }
  }
  async function makeNew() {
    refused = null;
    try {
      made = await s.newPassword();
    } catch (e) {
      refused = e;
    }
  }
  const stuck = () => `Signing in to ${title} the first time did not work. The platform says: ${problem} What should I do?`;
  const lost = () => `I need a new password for the admin of ${title}. Find ${title}'s own way to set one without the old password, in its docs and the help of its commands, and propose it as firstSignIn.reset, so that its page makes one from then on.`;
  async function askAgent(input: string) {
    asked = { text: "Asking" };
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", app: app.name, input } }));
      asked = { text: "Ops is looking into it.", task: t.name };
    } catch (e) {
      asked = { text: e instanceof Error ? e.message : String(e), bad: true };
    }
  }
</script>

{#snippet num(n: number)}<span class="mt neu ax-n">{n}</span>{/snippet}

{#snippet value(v: SignIn)}
  {#if v.login}
    <Row icon="user" title="Login" note={v.login}>
      {#snippet trail()}<button class="b" onclick={() => copy(v.login!)}><Icon name={copied === v.login ? "check" : "copy"} size={13} />{copied === v.login ? "Copied" : "Copy"}</button>{/snippet}
    </Row>
  {/if}
  <Row icon="key" title={named(v.label)} note={shown[v.value] ? v.value : "••••••••••••••••"}>
    {#snippet trail()}
      <button class="b" aria-pressed={!!shown[v.value]} onclick={() => (shown[v.value] = !shown[v.value])}>{shown[v.value] ? "Hide" : "Show"}</button>
      <button class="b" onclick={() => copy(v.value)}><Icon name={copied === v.value ? "check" : "copy"} size={13} />{copied === v.value ? "Copied" : "Copy"}</button>
    {/snippet}
  </Row>
  {#if (v.context || v.where) && v.source !== "reset"}
    <div class="ax-open">
      <button class="lk" aria-expanded={!!said[v.value]} onclick={() => (said[v.value] = !said[v.value])}>{said[v.value] ? "Hide" : `What ${title} says about it`}</button>
      {#if said[v.value]}
        {#if v.context}<pre class="ctx">{#each v.context.split(v.value) as part, i (i)}{#if i > 0}<mark>{shown[v.value] ? v.value : "••••••••"}</mark>{/if}{part}{/each}</pre>{/if}
        {#if v.where}<p class="ax-note">From {v.where}{v.context ? ", as it started" : ""}.</p>{/if}
      {/if}
    </div>
  {/if}
{/snippet}

{#snippet ask(input: () => string)}
  {#if asked?.task}<a class="lk" href={itemPath("/agents", asked.task)}>Follow Ops ›</a>
  {:else}<button class="b" disabled={!!asked && !asked.task && !asked.bad} onclick={() => askAgent(input())}><Icon name="chat" size={13} />Ask the agent</button>{/if}
{/snippet}

{#snippet fresh()}
  {#if making}<Row icon="reset" title="Making a new password" note="It shows here in a moment" />
  {:else if app.firstSignIn.reset}
    <Row icon="reset" title="Password lost?" note="A new one replaces it; the old one stops working">
      {#snippet trail()}<Sure {s} key="password" label="Make a new one" run={makeNew} />{/snippet}
    </Row>
  {:else}
    <Row icon="reset" title="Password lost?" note="Ops finds out how {title} sets a new one">
      {#snippet trail()}{@render ask(lost)}{/snippet}
    </Row>
  {/if}
  {#if broke}<Failure error={broke} doing="making a new admin password for {title}" onretry={makeNew} />{/if}
{/snippet}

{#snippet trouble()}
  {#if problem}
    <Row icon="warn" title="Its login is not there yet" note={problem.split(/(?<=\.)\s+/).slice(1).join(" ") || "The platform reads again, and the agent can look into it."}>
      {#snippet trail()}{@render ask(stuck)}{/snippet}
    </Row>
    <div class="ax-open"><Tech cells={[["What the platform saw", problem.split(/(?<=\.)\s+/)[0] ?? problem]]} /></div>
  {/if}
{/snippet}

{#if pending}
  <div class="ch"><span class="ct"><Icon name="lock" /><h2>Setup</h2></span></div>
  <div class="ds-b"><b>Finish setting up {title}</b></div>
  <div class="ax-card">
    <Row title="Open {title}" >
      {#snippet lead()}{@render num(1)}{/snippet}
      {#snippet trail()}{#if app.url}<a class="b" href={app.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={11} /></a>{/if}{/snippet}
    </Row>
    <Row title="Become its admin" note={how}>
      {#snippet lead()}{@render num(2)}{/snippet}
    </Row>
    {#if values.length}<div class="vals">{#each values as v (v.value)}{@render value(v)}{/each}</div>{/if}
    {@render trouble()}
    <Row title="Open it to your team" note="Then {after} can open it; until then only admins">
      {#snippet lead()}{@render num(3)}{/snippet}
      {#snippet trail()}<button class="b p" disabled={finishing} onclick={finish}><Icon name="check" size={13} />{finishing ? "Opening it" : "Setup done"}</button>{/snippet}
    </Row>
  </div>
{:else if loaded}
  <p class="ax-says">{how}</p>
  {#if values.length || problem || way !== "cell" || app.firstSignIn.reset}
    <div class="ax-card">
      {#each values as v (v.value)}{@render value(v)}{/each}
      {@render trouble()}
      {@render fresh()}
    </div>
  {/if}
  {#if app.url}<div class="ax-acts top"><a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open {title}<Icon name="go" size={11} /></a></div>{/if}
{/if}
{#if asked?.bad}<p class="ax-note bad" role="alert">{asked.text}</p>{/if}
{#if failed}<Failure error={failed} doing="loading how to sign in to {title}" onretry={() => tries++} />{/if}

<style>
  .ax-n {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .vals {
    padding-left: 44px;
  }
  .vals :global(.prow) {
    border-top: 1px dashed var(--hl);
  }
  .ctx {
    margin: 8px 0 0;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
    font: var(--t-cap) / 1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    max-height: 180px;
    overflow: auto;
  }
  mark {
    background: var(--accent-soft);
    color: var(--accent-ink);
    border-radius: 3px;
    padding: 0 2px;
  }
  .top {
    margin-top: var(--s3);
  }
  a.b {
    text-decoration: none;
    gap: 6px;
  }
  @container sec (max-width: 400px) {
    .vals {
      padding-left: 0;
    }
  }
</style>
