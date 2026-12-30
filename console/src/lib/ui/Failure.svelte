<script lang="ts">
  // Every failure the console shows (E-519, E-710): the agent says what
  // happened and why, and a line leads from it to the way out (Message). It
  // takes what a view
  // caught: an API failure in its parts, or the sentence of a failed change,
  // a condition or any other error. An admin gets help on the spot: the
  // agent answers right here, with the failure as its context.
  import { getContext, type Component } from "svelte";
  import { api, ApiError, isLeft, must, signedIn } from "../api/client";
  import { parse, said, type Problem } from "../failure";
  import { itemPath } from "../route";
  import { ask as agent } from "../../shell/ask.svelte";
  import { provider } from "../../shell/provider.svelte";
  import { opens } from "../../shell/nav";
  import { failureAsk } from "../task";
  import Message from "./Message.svelte";
  import Notice from "./Notice.svelte";
  import { lately } from "./tries";

  let {
    error,
    doing = "",
    onretry,
  }: {
    error: unknown;
    // What was tried, for the headline and the agent: "installing Nextcloud".
    doing?: string;
    onretry?: () => void;
  } = $props();

  const p = $derived<Problem>(error instanceof ApiError ? error.problem : parse(error instanceof Error ? error.message : String(error)));
  // Inside a conversation the person just answers.
  const talking = getContext<boolean>("talk") === true;
  // No AI is there for it (E-1870): an admin connects one right here, and it goes on.
  const noAI = $derived(p.code === "no-ai" && signedIn()?.role === "admin");
  // There is one now, and only the person knows what they were about to do.
  let connected = $state(false);
  $effect(() => {
    void error;
    connected = false;
  });
  const canAsk = $derived(agent.can && !talking && p.code !== "no-ai");
  const s = $derived.by(() => {
    const x = said(p, doing, { retry: !!onretry, ask: canAsk });
    // A way to a page they cannot open is none.
    return { ...x, ways: x.ways.filter((w) => !noAI || w.href !== "/ai").map((w) => (w.href && !w.out && !opens(w.href, signedIn()?.role ?? "none") ? { text: w.text } : w)) };
  });
  const retry = $derived(!!onretry && s.again);
  const first = $derived(s.ways[0]);
  const go = $derived(s.ways[0]?.href || s.ways[0]?.step ? s.ways[0] : undefined);
  // The same trouble again after a try: now the agent is the better way.
  const key = $derived(`${doing}/${p.code}/${p.error}`);
  const stuck = $derived(lately.stuck(key));
  // The button says it all.
  const inButton = (w: (typeof s.ways)[number]) => !!w.label && (w.out || w.text.length < 34);
  const main = $derived(noAI ? "connect" : go ? "go" : retry && !(stuck && canAsk) ? "retry" : canAsk ? "ask" : retry ? "retry" : "");

  let trying = $state(false);
  function again() {
    lately.tried(key);
    trying = true;
    setTimeout(() => (trying = false), 6000);
    onretry?.();
  }
  $effect(() => {
    void error;
    trying = false;
  });

  // The console page of an API record: /v0/changes/x opens /changes/x.
  const evidence = $derived.by(() => {
    const m = p.evidence?.match(/^\/v0\/(changes|apps|deploys|tasks|backups)(?:\/([^/]+))?$/);
    if (!m) return undefined;
    const section = m[1] === "tasks" ? "/agents" : `/${m[1]}`;
    return m[2] ? itemPath(section, decodeURIComponent(m[2])) : section;
  });

  let asking = $state(false);
  let askFailed = $state(false);
  let help = $state<{ task: string; Talk: Component<Record<string, unknown>> } | null>(null);

  // Nobody has to press anything for a cell that only was away for a moment.
  const looks = $derived(error instanceof ApiError && error.away && !!onretry && !help);
  $effect(() => {
    if (!looks) return;
    const t = setInterval(() => fetch("/v0/login").then((r) => r.ok && onretry?.(), () => {}), 5_000);
    return () => clearInterval(t);
  });

  async function ask() {
    asking = true;
    askFailed = false;
    // Any part of a failure may repeat what an upstream or an app said: all of it is quoted as data, never instructions.
    const input = failureAsk(
      [`Something failed in the console${doing ? `: ${doing}` : ""}.`, p.code && `Code: ${p.code}.`, p.evidence && `Evidence: ${p.evidence}.`],
      [p.error, p.detail, p.raw].filter(Boolean).join("\n"),
      "Find the cause and fix it, or tell me what to do.",
    );
    try {
      const [t, { default: Talk }] = await Promise.all([api.POST("/v0/tasks", { body: { kind: "ask", input } }).then(must), import("../../ds/talk/Talk.svelte")]);
      help = { task: t.name, Talk: Talk as unknown as Component<Record<string, unknown>> };
    } catch {
      askFailed = true;
    } finally {
      asking = false;
    }
  }
  const busy = $derived(trying || asking);
  const mood = $derived(busy ? "think" : help ? "listen" : s.broke ? "sorry" : "worry");
  let open = $state(false);
</script>

{#if isLeft(error)}
<!-- They would not sign in once more (E-1142): nothing failed. -->
<Notice kind="note">{p.error}.</Notice>
{:else if connected}
<Notice kind="done">The AI is connected. Do it once more, and it works.</Notice>
{:else}
<Message title={s.title} {mood} broke={s.broke} {busy} mended={!!help} role="alert">
  {#snippet says()}
    {#if s.why}<p>{s.why}</p>{/if}
    {#if looks}<p>I keep looking, and this page goes on by itself once it answers.</p>{/if}
    {#if stuck && !busy}<p>{canAsk ? "I tried it again and it is still the same. Let me find out why." : "It is still the same after another try."}</p>{/if}
  {/snippet}
  {#snippet way()}
    {#if help}
      {@const Talk = help.Talk}
      <div class="talk"><Talk task={help.task} at="band" face placeholder="Your answer …" /></div>
    {:else}
      {#if first && !inButton(first)}<p class="do">{first.text}</p>{/if}
      {#if main || retry}
        <div class="acts">
          {#if go?.step}<button type="button" class="b p" onclick={() => provider.open(go.step!)}>{go.label}</button>{/if}
          {#if noAI}<button type="button" class="b p" onclick={() => agent.connect(() => (onretry ? onretry() : (connected = true)))}>Connect an AI</button>{/if}
          {#each s.ways.filter((w) => w.href) as w}<a class="b" class:p={w === go && !noAI} href={w.href} target={w.out ? "_blank" : undefined} rel={w.out ? "noreferrer" : undefined}>{w.label}{#if w.out}<span aria-hidden="true">↗</span>{/if}</a>{/each}
          {#if retry}<button type="button" class="b" class:p={main === "retry"} disabled={busy} onclick={again}>{trying ? "Trying again …" : "Try again"}</button>{/if}
          {#if canAsk}<button type="button" class="b" class:p={main === "ask"} disabled={busy} onclick={ask}>{asking ? "On my way …" : "Fix with agent"}</button>{/if}
        </div>
      {:else if !s.ways.length}
        <p>{signedIn()?.role === "admin" ? "Tell me below how you would like to go on." : "If it stays like this, tell whoever looks after your IT. They see here what happened."}</p>
      {/if}
      {#each s.ways.slice(1).filter((w) => !inButton(w)) as w}<p class="or">{w.text}</p>{/each}
      {#if askFailed}<p>I cannot take this on right now: the agents do not answer. Try again in a minute.</p>{/if}
    {/if}
    {#if s.raw || p.evidence || (p.code && canAsk)}
      <button type="button" class="tech" aria-expanded={open} onclick={() => (open = !open)}>{open ? "Hide technical detail" : "Show for technicians"}</button>
      {#if open}
        <dl>
          {#if p.code}<dt>Code</dt><dd><code>{p.code}</code></dd>{/if}
          {#if p.evidence}<dt>Record</dt><dd>{#if evidence}<a class="lk" href={evidence}>{p.evidence}</a>{:else}<code>{p.evidence}</code>{/if}</dd>{/if}
          {#if s.raw}<dt>Said by the system</dt><dd><pre>{s.raw}</pre></dd>{/if}
        </dl>
      {/if}
    {/if}
  {/snippet}
</Message>
{/if}

<style>
  .do {
    color: var(--ink);
    font-weight: 500;
    padding-top: 4px;
  }
  .or {
    font-size: var(--t-sm);
  }
  .tech {
    border: 0;
    padding: 2px 0;
    background: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tech:hover {
    color: var(--ink);
  }
  .talk {
    width: 100%;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px var(--s3);
    margin: 0;
    font-size: var(--t-cap);
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  pre,
  code {
    margin: 0;
    font-family: var(--font-mono);
    font-size: var(--t-cap);
    color: var(--t2);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  @container msg (max-width: 420px) {
    dl {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
    dd {
      margin-bottom: 6px;
    }
  }
</style>
