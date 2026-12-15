<script lang="ts">
  // Why a deploy failed and what to do now (E-410, E-519): what failed, the
  // cause in plain words (the packer's own reading when it has one, else
  // the platform's sentence), the ways on as rows with their button (each
  // option of the packer runs it again with that option as a note, or the
  // person's own words), and the evidence one click deeper.
  import { api } from "../../lib/api/client";
  import type { GitAccess } from "../../lib/adapted";
  import { again, failure, ownUpdate, type Deploy, type Phase } from "../../lib/deploy";
  import { itemPath } from "../../lib/route";
  import type { Task } from "../../lib/task";
  import { ago } from "../../lib/time";
  import Prose from "../../lib/ui/Prose.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Access from "./Access.svelte";
  import Todo from "./Todo.svelte";

  let {
    d,
    phase,
    task,
    busy,
    onagain,
    onask,
    onwork,
    oncompany,
  }: { d: Deploy; phase: Phase; task: Task | null; busy: boolean; onagain: (note: string) => void; onask: () => void; onwork?: () => void; oncompany?: () => void } = $props();

  const ans = $derived(task?.answer ?? null);
  const record = $derived(d.history.findLast((h) => h.stage === "Failed"));
  const when = $derived(record?.at ?? d.history.at(-1)?.at ?? d.createdAt);
  const misfit = $derived(!!d.fit && d.fit.result !== "Fits");
  // A note goes with a run again of a started deploy that reads anew (an
  // upload takes new files instead).
  const notes = $derived(!!d.start && !d.adapts && (again(d) === "read" || again(d) === "text"));
  const rerun = $derived(again(d) === "read" || again(d) === "text");
  let note = $state("");
  let evidence = $state(false);
  const WHAT: Record<string, string> = {
    read: "I could not fetch what was given.",
    understand: "I could not read its files.",
    prepare: "I could not prepare it to run.",
    install: "The install did not go through.",
    check: "It did not answer as it should.",
    run: "It stopped running.",
  };
  // A private repository (E-499): the first of its sources the cell cannot
  // read is the one to give access to.
  let closed = $state("");
  let closedWhy = $state<string>();
  const asksAccess = $derived(phase.key === "read" && d.input.kind === "git" && /may not read/.test(d.summary));
  async function look() {
    closed = "";
    for (const url of [d.input.url, d.adapts?.project]) {
      if (!url) continue;
      const r = await api.GET("/v0/git-access", { params: { query: { url } } });
      if (r.data?.read === "private") return void ((closed = url), (closedWhy = r.data.why));
    }
  }
  $effect(() => {
    if (asksAccess) look().catch((e: unknown) => console.error("the repository's access could not be read", e));
  });
  // Access given for another way in than the deploy's link takes a new one.
  const given = (a: GitAccess) => (a.url.startsWith("ssh:") === closed.startsWith("ssh:") ? onagain("") : (other = a.url));
  let other = $state("");
  const findings = $derived(ans?.findings ?? []);
  const said = $derived(ans?.summary ?? (d.summary || record?.note || "Nothing recorded the cause."));
</script>

<Todo bad label="It did not work" when={ago(when)} mood="sorry" question="{failure(d, phase)}." sub={ownUpdate(d) ? "Nothing changed: the app runs as before." : phase.key === "prepare" && ans ? "I could not write a way to run it that works." : WHAT[phase.key]}>
  <div class="why"><Prose text={said} /></div>
  {#if ans?.summary && onwork}<p class="by">My reading{task?.stepCount ? `, after ${task.stepCount} steps` : ""}. <button class="lk" onclick={onwork}>See my work</button></p>{/if}
  {#if other}
    <p class="by">The cell can read it now as {other}. Deploy that link: this one keeps asking for a token.</p>
  {:else if closed}
    <div class="acc"><Access url={closed} why={closedWhy} onread={given} /></div>
  {/if}

  <div class="ways">
    {#if oncompany}
      <Row icon="apps" title="Run it as a company app" note="Company apps run outside the sandbox. An admin looks at what it gets, then installs it; it starts empty.">
        {#snippet trail()}<button class="b p" disabled={busy} onclick={oncompany}>Make it a company app</button>{/snippet}
      </Row>
    {/if}
    {#if misfit && d.start?.appUID}
      <Row icon="tools" title={d.fit?.result === "Unrelated" ? "Say which version the copy started from" : "Solve it in your copy"} note={d.fit?.result === "Unrelated" ? "With that version the cell knows what you changed, and puts it on each new version from then on." : "The app's page has what does not fit and the task for your coding tool. Once it is pushed, the cell goes on by itself."}>
        {#snippet trail()}<a class="b p" href="{itemPath('/apps', d.start!.name)}#changes">{d.fit?.result === "Unrelated" ? "Name the version" : "See the task"}</a>{/snippet}
      </Row>
    {/if}
    {#if rerun}
      {#each ans?.options ?? [] as o, i (i)}
        <Row icon={o.recommended ? "spark" : "reset"} title="{o.title}{o.recommended ? ' (my pick)' : ''}" note={[o.why, o.risk ? `Risk ${o.risk}` : "", o.effort ?? ""].filter(Boolean).join(" · ")}>
          {#snippet trail()}{#if notes}<button class="b" class:p={o.recommended} disabled={busy} onclick={() => onagain(`${o.title}. ${o.why ?? ""}`.trim())}>Try this way</button>{/if}{/snippet}
        </Row>
      {/each}
      <Row icon="reset" title="Try again as it is" note="For a cause outside the app, such as a registry or a network that was away.">
        {#snippet trail()}<button class="b" disabled={busy} onclick={() => onagain("")}>Try again</button>{/snippet}
      </Row>
    {/if}
  </div>
  {#if notes}
    <form class="own" onsubmit={(e) => (e.preventDefault(), note.trim() && onagain(note.trim()))}>
      <textarea bind:value={note} rows="2" maxlength="2000" aria-label="What to change" placeholder="Tell me what to change, for example: build it with Node 22, or leave its own mail server out."></textarea>
      <button class="b p" type="submit" disabled={busy || !note.trim()}>Try again with this</button>
    </form>
  {/if}

  {#snippet buttons()}
    <button class="b" disabled={busy} onclick={onask}>Ask Ops about it</button>
    <button class="b q" onclick={() => (evidence = true)}>Show the evidence</button>
  {/snippet}
</Todo>

{#if evidence}
  <Sheet title="The evidence" icon="log" onclose={() => (evidence = false)}>
    {#each findings as f, i (i)}
      <Row icon={f.status === "confirmed" ? "check" : f.status === "ruledOut" ? "x" : "search"} title={f.status === "confirmed" ? "Confirmed" : f.status === "ruledOut" ? "Ruled out" : "Suspected"} note={f.claim + (f.quote ? `: "${f.quote}"` : "")} />
    {/each}
    {#if record?.note}
      <h3>What the platform recorded, {new Date(record.at).toLocaleString()}</h3>
      <pre class="tt">{record.note}</pre>
    {/if}
    {#if d.change}<Row icon="log" title="The change it last ran" note={d.change} href="/changes/{encodeURIComponent(d.change)}" />{/if}
    {#if !findings.length && !record?.note && !d.change}<p class="by">Nothing more was recorded.</p>{/if}
  </Sheet>
{/if}

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .why {
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.45;
  }
  .by {
    margin: 6px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .acc {
    margin-top: var(--s3);
  }
  .ways {
    margin-top: var(--s3);
  }
  .ways :global(.b) {
    height: 30px;
    padding: 0 12px;
    text-decoration: none;
  }
  .own {
    display: flex;
    gap: 8px;
    align-items: flex-end;
    margin-top: var(--s3);
  }
  .own textarea {
    flex: 1;
    min-width: 0;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font: inherit;
    font-size: var(--t-sm);
    resize: vertical;
    outline: 0;
  }
  .own textarea:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .own .b {
    height: 36px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  h3 {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
  pre {
    margin: 0;
    padding: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-cap);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  @media (max-width: 560px) {
    .own {
      flex-direction: column;
      align-items: stretch;
    }
  }
</style>
