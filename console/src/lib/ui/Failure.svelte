<script lang="ts">
  // Every failure the console shows (E-519): what failed, why, what to do,
  // and the evidence one click deeper. It takes what a view caught: an
  // API failure in its parts, or the sentence of a failed change, a
  // condition or any other error. The next steps that the console does
  // open their page; "Try again" repeats the view's call; an admin hands
  // the failure to Ops with all of it as context.
  import { api, ApiError, must, signedIn, type Problem } from "../api/client";
  import { itemPath } from "../route";
  import { failureAsk } from "../task";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  let {
    error,
    doing = "",
    onretry,
    onwait,
  }: {
    error: unknown;
    // What failed, for the agent: "the install of Nextcloud".
    doing?: string;
    onretry?: () => void;
    // Lets an install wait for room instead (E-790).
    onwait?: () => void;
  } = $props();

  const p = $derived<Problem>(error instanceof ApiError ? error.problem : parse(error instanceof Error ? error.message : String(error)));

  // A failure in sentences, as the operator writes them (cell.Failure):
  // the first is the headline, the rest the cause and what to do, and
  // what follows "Details:" the upstream's own text.
  function parse(text: string): Problem {
    const [said = "", raw] = text.split(/ Details: (.*)$/s);
    const cut = said.search(/[.?!] (?=[A-Z])/);
    return cut < 0 ? { error: said, code: "", raw } : { error: said.slice(0, cut + 1), detail: said.slice(cut + 2), code: "", raw };
  }
  // The pages where an operation of a next step is done.
  const pages: Record<string, string> = {
    setBackupTarget: "/backups",
    getBackupTarget: "/backups",
    listBackups: "/backups",
    listChanges: "/changes",
    listNodes: "/machines",
    listExtras: "/machines",
    setExtra: "/machines",
    bookMachine: "/machines",
    createJoin: "/machines",
    getStorage: "/storage",
    listCatalog: "/catalog",
    approveChange: "/changes",
    setModelsBudget: "/ai",
  };
  // What makes room (E-790): each way in a sentence, with the button that
  // leads there. The next steps say the same for whoever reads no ways.
  type RoomWay = NonNullable<Problem["ways"]>[number];
  const GO: Record<RoomWay["kind"], (w: RoomWay) => [string, string]> = {
    book: (w) => ["Book it", `/machines#book=${w.memory ?? 0},${w.disk ?? 0}`],
    connect: () => ["Connect one", "/machines#add"],
    switchOff: () => ["Open Machines", "/machines"],
    pause: (w) => ["Open its page", itemPath("/apps", w.target ?? "")],
    clean: () => ["Have a look", "/storage"],
  };
  const steps = $derived(p.ways?.length ? [] : (p.next ?? []).map((s) => ({ ...s, href: s.operation ? pages[s.operation] : undefined })));
  // The console page of an API record: /v0/changes/x opens /changes/x.
  const evidence = $derived.by(() => {
    const m = p.evidence?.match(/^\/v0\/(changes|apps|deploys|tasks|backups)(?:\/([^/]+))?$/);
    if (!m) return undefined;
    const section = m[1] === "tasks" ? "/agents" : `/${m[1]}`;
    return m[2] ? itemPath(section, decodeURIComponent(m[2])) : section;
  });
  const admin = signedIn()?.role === "admin";
  let asking = $state(false);
  let askFailed = $state("");

  async function ask() {
    asking = true;
    askFailed = "";
    // Any part of a failure may repeat what an upstream or an app said: all of it is quoted as data, never instructions.
    const input = failureAsk(
      [`Something failed in the console${doing ? `: ${doing}` : ""}.`, p.code && `Code: ${p.code}.`, p.evidence && `Evidence: ${p.evidence}.`],
      [p.error, p.detail, p.raw].filter(Boolean).join("\n"),
      "Find the cause and fix it, or tell me what to do.",
    );
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input } }));
      history.pushState(null, "", itemPath("/agents", t.name));
      dispatchEvent(new PopStateEvent("popstate"));
    } catch (e) {
      askFailed = e instanceof Error ? e.message : String(e);
    } finally {
      asking = false;
    }
  }
</script>

<div class="failure" role="alert">
  <p class="head"><Icon name="alert" size={15} stroke={2} /><strong>{p.error}</strong></p>
  {#if p.detail}<p class="why">{p.detail}</p>{/if}
  {#if steps.some((s) => !s.href)}
    <ul class="next" aria-label="What to do">
      {#each steps.filter((s) => !s.href) as s (s.text)}<li><Icon name="right" size={12} stroke={2} />{s.text}</li>{/each}
    </ul>
  {/if}
  {#if p.ways?.length}
    <ul class="ways" aria-label="What makes room">
      {#each p.ways as w, i (w.kind + (w.target ?? ""))}
        {@const [label, href] = GO[w.kind](w)}
        <li><span>{w.text}</span><Button kind={i ? "outline" : "primary"} size="sm" {href}>{label}</Button></li>
      {/each}
      {#if onwait}<li><span>Let it wait. It installs by itself once there is room</span><Button kind="outline" size="sm" onclick={onwait}>Let it wait</Button></li>{/if}
    </ul>
  {/if}
  {#if steps.some((s) => s.href) || onretry || admin}
    <div class="acts">
      {#each steps.filter((s) => s.href) as s (s.text)}<Button kind="outline" size="sm" href={s.href}>{s.text}</Button>{/each}
      {#if onretry}<Button kind="outline" size="sm" onclick={onretry}><Icon name="restart" size={13} />Try again</Button>{/if}
      {#if admin}<button class="go" type="button" onclick={ask} disabled={asking}><Icon name="spark" size={13} />{asking ? "Asking Ops..." : "Ask an agent"}</button>{/if}
    </div>
  {/if}
  {#if askFailed}<p class="why">Ops did not get it: {askFailed}</p>{/if}
  {#if p.raw || p.evidence || p.code}
    <details>
      <summary>Details</summary>
      <dl>
        {#if p.code}<dt>Code</dt><dd><code>{p.code}</code></dd>{/if}
        {#if p.evidence}<dt>Evidence</dt><dd>{#if evidence}<a href={evidence}>{p.evidence}</a>{:else}<code>{p.evidence}</code>{/if}</dd>{/if}
        {#if p.raw}<dt>Technical text</dt><dd><pre>{p.raw}</pre></dd>{/if}
      </dl>
    </details>
  {/if}
</div>

<style>
  .go {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    border: 0;
    padding: 0;
    background: none;
    color: var(--accent-ink);
    font: inherit;
    font-weight: 500;
    cursor: pointer;
  }
  .go:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .failure {
    display: grid;
    gap: 8px;
    margin: 12px 0;
    padding: 12px 14px;
    border: 1px solid color-mix(in oklab, var(--warn) 50%, transparent);
    border-radius: var(--r-md);
    background: color-mix(in oklab, var(--warn) 14%, var(--surface));
    color: var(--warn-ink);
    min-width: 0;
  }
  p {
    margin: 0;
  }
  .head {
    display: flex;
    gap: 8px;
    align-items: baseline;
    color: var(--ink);
  }
  .head :global(svg) {
    flex: none;
    align-self: center;
    color: var(--warn-ink);
  }
  .why,
  .next {
    padding-left: 23px;
  }
  .next {
    display: grid;
    gap: 4px;
    margin: 0;
    list-style: none;
  }
  .ways {
    display: grid;
    margin: 0;
    padding-left: 23px;
    list-style: none;
    color: var(--ink);
  }
  .ways li {
    display: flex;
    gap: 12px;
    align-items: center;
    justify-content: space-between;
    padding: 8px 0;
  }
  .ways li + li {
    border-top: 1px solid color-mix(in oklab, var(--warn) 25%, transparent);
  }
  .ways span {
    min-width: 0;
    text-wrap: pretty;
  }
  .next li {
    display: flex;
    gap: 6px;
    align-items: baseline;
  }
  .next :global(svg) {
    flex: none;
    align-self: center;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding-left: 23px;
  }
  details {
    padding-left: 23px;
    font-size: 13px;
  }
  summary {
    color: var(--t2);
    cursor: pointer;
    width: max-content;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 12px;
    margin: 8px 0 0;
  }
  dt {
    color: var(--mute);
  }
  dd {
    margin: 0;
    min-width: 0;
  }
  pre {
    margin: 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font-family: var(--font-mono);
    font-size: 12px;
    color: var(--t2);
  }
  code {
    font-family: var(--font-mono);
  }
</style>
