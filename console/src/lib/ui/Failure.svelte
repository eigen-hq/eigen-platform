<script lang="ts">
  // Every failure the console shows (E-519, E-710): the agent says what
  // happened and why, and a line leads from it to the way out. The line is
  // broken where the trouble is; it closes when you point at the way out,
  // and light runs along it while that is tried. It takes what a view
  // caught: an API failure in its parts, or the sentence of a failed change,
  // a condition or any other error. An admin gets help on the spot: the
  // agent answers right here, with the failure as its context.
  import { getContext, type Component } from "svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import { api, ApiError, must, signedIn } from "../api/client";
  import { parse, said, type Problem } from "../failure";
  import { itemPath } from "../route";
  import { failureAsk } from "../task";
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
  const canAsk = signedIn()?.role === "admin" && !talking;
  const s = $derived(said(p, doing, { retry: !!onretry, ask: canAsk }));
  const retry = $derived(!!onretry && s.again);
  const first = $derived(s.ways[0]);
  const go = $derived(s.ways[0]?.href ? s.ways[0] : undefined);
  // The same trouble again after a try: now the agent is the better way.
  const key = $derived(`${doing}/${p.code}/${p.error}`);
  const stuck = $derived(lately.stuck(key));
  const main = $derived(go ? "go" : retry && !(stuck && canAsk) ? "retry" : canAsk ? "ask" : retry ? "retry" : "");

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

<div class="msg" class:broke={s.broke} class:busy class:helped={!!help} role="alert">
  <span class="face"><Mascot {mood} size={28} /></span>
  <div class="txt">
    <strong>{s.title}</strong>
    {#if s.why}<p>{s.why}</p>{/if}
    {#if stuck && !busy}<p>{canAsk ? "I tried it again and it is still the same. Let me find out why." : "It is still the same after another try."}</p>{/if}
  </div>
  <i class="line" aria-hidden="true"></i>
  <div class="way">
    {#if help}
      {@const Talk = help.Talk}
      <div class="talk"><Talk task={help.task} at="band" admin face placeholder="Your answer …" /></div>
    {:else}
      {#if first && !(first.label && first.text.length < 34)}<p class="do">{first.text}</p>{/if}
      {#if main || retry}
        <div class="acts">
          {#each s.ways.filter((w) => w.href) as w (w.text)}<a class="b" class:p={w === go} href={w.href}>{w.label}</a>{/each}
          {#if retry}<button type="button" class="b" class:p={main === "retry"} disabled={busy} onclick={again}>{trying ? "Trying again …" : "Try again"}</button>{/if}
          {#if canAsk}<button type="button" class="b" class:p={main === "ask"} disabled={busy} onclick={ask}>{asking ? "On my way …" : "Fix it with me"}</button>{/if}
        </div>
      {:else if !s.ways.length}
        <p>{signedIn()?.role === "admin" ? "Tell me below how you would like to go on." : "If it stays like this, tell whoever looks after your IT. They see here what happened."}</p>
      {/if}
      {#each s.ways.slice(1).filter((w) => !(w.label && w.text.length < 34)) as w (w.text)}<p class="or">{w.text}</p>{/each}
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
  </div>
</div>

<style>
  @property --gap {
    syntax: "<length>";
    inherits: false;
    initial-value: 0px;
  }
  .msg {
    --tone: var(--g2, var(--accent));
    container: msg / inline-size;
    position: relative;
    isolation: isolate;
    overflow: hidden;
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    gap: var(--s3) var(--s3);
    margin: var(--s3) 0;
    padding: var(--s4) var(--s5) var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: color-mix(in oklab, var(--ink) 5%, var(--surface));
    color: var(--ink);
    text-align: left;
    min-width: 0;
    animation: in var(--d3) var(--ease);
  }
  .broke {
    --tone: var(--g4, var(--bad));
  }
  /* The mood as light behind the face, never as a box. */
  .msg::before {
    content: "";
    position: absolute;
    z-index: -1;
    left: -70px;
    top: -90px;
    width: 280px;
    height: 240px;
    background: radial-gradient(closest-side, color-mix(in oklch, var(--tone) 26%, transparent), transparent);
    transition: opacity var(--d3) var(--ease);
  }
  .face {
    grid-area: 1 / 1;
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 50%;
    background: color-mix(in oklab, var(--tone) 16%, var(--bg-page));
  }
  .txt {
    grid-area: 1 / 2;
    align-self: center;
    display: grid;
    gap: var(--s1);
    min-width: 0;
  }
  strong {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.35;
    letter-spacing: var(--tr-s);
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  p {
    margin: 0;
    max-width: 62ch;
    font-size: var(--t-body);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
    overflow-wrap: anywhere;
  }
  /* From the face to the way out: broken where the trouble is, whole once you act. */
  .line {
    --gap: 7px;
    grid-column: 1;
    grid-row: 1;
    align-self: stretch;
    margin: 46px 0 -27px 19px;
    width: 27px;
    min-height: 0;
    transition: --gap var(--d3) var(--ease);
    position: relative;
    overflow: hidden;
    -webkit-mask: linear-gradient(#000 0 4px, transparent 4px calc(4px + var(--gap)), #000 calc(4px + var(--gap)));
    mask: linear-gradient(#000 0 4px, transparent 4px calc(4px + var(--gap)), #000 calc(4px + var(--gap)));
  }
  .line::before {
    content: "";
    position: absolute;
    inset: -20px -20px 0 0;
    border: 2px solid color-mix(in oklab, var(--ink) 32%, transparent);
    border-radius: 14px;
    transition: border-color var(--d3) var(--ease);
  }
  .msg:has(.acts .p:hover, .acts .p:focus-visible) .line,
  .busy .line,
  .helped .line {
    --gap: 0px;
  }
  .msg:has(.acts .p:hover, .acts .p:focus-visible) .line::before,
  .helped .line::before {
    border-color: var(--g2, var(--accent));
  }
  .busy .line::after {
    content: "";
    position: absolute;
    left: 0;
    width: 100%;
    height: 14px;
    background: linear-gradient(transparent, var(--g1, var(--accent)), var(--g2, var(--accent)));
    animation: run 1.1s linear infinite;
    clip-path: inset(0 calc(100% - 2px) 0 0);
  }
  .way {
    grid-column: 2;
    display: grid;
    justify-items: start;
    gap: var(--s2);
    min-width: 0;
  }
  .do {
    color: var(--ink);
    font-weight: 500;
    padding-top: 4px;
  }
  .or {
    font-size: var(--t-sm);
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--s2);
    margin-top: 2px;
  }
  .acts .b {
    height: var(--h-b);
    font-size: var(--t-sm);
    white-space: normal;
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
  @keyframes in {
    from {
      opacity: 0;
      transform: translateY(6px);
    }
  }
  @keyframes run {
    from {
      top: -14px;
    }
    to {
      top: 100%;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .msg,
    .busy .line::after {
      animation: none;
    }
  }
</style>
