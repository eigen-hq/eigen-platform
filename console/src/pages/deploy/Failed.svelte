<script lang="ts">
  // Why an install failed and what to do now (E-410, E-519): the cause in
  // plain words (the packer's own reading when it has one, else the
  // platform's sentence), the ways on side by side (each option of the
  // packer runs it again with that option as a note, or the person's own
  // words), and the evidence one click deeper.
  import { api } from "../../lib/api/client";
  import type { GitAccess } from "../../lib/adapted";
  import { again, failure, updating, type Deploy, type Phase } from "../../lib/deploy";
  import { itemPath } from "../../lib/route";
  import type { Task } from "../../lib/task";
  import { ago, exact } from "../../lib/time";
  import Prose from "../../lib/ui/Prose.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Access from "./Access.svelte";
  import Choice from "./Choice.svelte";
  import Todo from "./Todo.svelte";
  import { SPOKEN } from "../../lib/spoken";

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
  // One filled button: the way I recommend, else to try again.
  const picks = $derived(!!oncompany || (misfit && !!d.start?.appUID) || (rerun && notes && (ans?.options ?? []).some((o) => o.recommended)));
  let note = $state("");
  let evidence = $state(false);
  // A private repository (E-499): the first of its sources the cell cannot
  // read is the one to give access to.
  let closed = $state("");
  let closedWhy = $state<string>();
  const asksAccess = $derived(phase.key === "read" && d.input.kind === "git" && SPOKEN.mayNotRead.test(d.summary));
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
  // The upstream's own words after "Details:" stand in the evidence.
  const said = $derived(ans?.summary ?? ((d.summary || record?.note || "Nothing recorded the cause.").split(" Details: ")[0] ?? ""));
</script>

<Todo label={updating(d) ? "The app runs as before" : ""} when={ago(when)} mood="sorry" question={misfit ? `${failure(d, phase)}.` : "What shall I try?"}>
  <div class="why"><Prose text={said} /></div>
  {#if other}
    <p class="by">The cell can read it now as {other}. Deploy that link: this one keeps asking for a token.</p>
  {:else if closed}
    <Access url={closed} why={closedWhy} onread={given} />
  {/if}

  <div class="ways">
    {#if oncompany}
      <Choice pick icon="apps" title="Run it for the company" note="Outside the sandbox, once an admin looked at it. It starts empty." go="Make it a company app" disabled={busy} onclick={oncompany} />
    {/if}
    {#if misfit && d.start?.appUID}
      <Choice pick icon="tools" title={d.fit?.result === "Unrelated" ? "Where did your copy start?" : "Solve it in your copy"} note={d.fit?.result === "Unrelated" ? "With that version I know what you changed." : "Push it, and I go on by myself."} go={d.fit?.result === "Unrelated" ? "Name the version" : "See the task"} href="{itemPath('/apps', d.start.name)}#changes" />
    {/if}
    {#if rerun}
      {#each notes ? (ans?.options ?? []) : [] as o, i (i)}
        <Choice pick={o.recommended} icon={o.recommended ? "spark" : "tools"} title={o.title} note={o.why} risk={o.risk} go="Try this way" disabled={busy} onclick={() => onagain(`${o.title}. ${o.why ?? ""}`.trim())} />
      {/each}
    {/if}
  </div>
  {#if notes}
    <form class="own" onsubmit={(e) => (e.preventDefault(), note.trim() && onagain(note.trim()))}>
      <input bind:value={note} maxlength="2000" aria-label="What to change" placeholder="Or tell me: build it with Node 22 …" autocomplete="off" />
      <button type="submit" aria-label="Try again with this" disabled={busy || !note.trim()}><Icon name="up" size={18} /></button>
    </form>
  {/if}

  {#snippet buttons()}
    {#if rerun}<button class="b" class:p={!picks} disabled={busy} onclick={() => onagain("")}><Icon name="reset" size={14} />Try again</button>{/if}
    <button class="b" disabled={busy} onclick={onask}>Ask Ops about it</button>
    {#if ans?.summary && onwork}<button class="b" onclick={onwork}>See my work</button>{/if}
    <button class="b q" onclick={() => (evidence = true)}>Show the evidence</button>
  {/snippet}
</Todo>

{#if evidence}
  <Sheet title="The evidence" icon="log" onclose={() => (evidence = false)}>
    {#each findings as f, i (i)}
      <Row icon={f.status === "confirmed" ? "check" : f.status === "ruledOut" ? "x" : "search"} title={f.status === "confirmed" ? "Confirmed" : f.status === "ruledOut" ? "Ruled out" : "Suspected"} note={f.claim + (f.quote ? `: "${f.quote}"` : "")} />
    {/each}
    {#if record?.note}
      <h3>What the platform recorded, {exact(record.at)}</h3>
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
    max-width: 68ch;
    font-size: var(--t-body);
    line-height: 1.45;
    overflow-wrap: anywhere;
  }
  .by {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .ways {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
    gap: var(--s3);
  }
  .ways:empty {
    display: none;
  }
  .own {
    display: flex;
    align-items: center;
    gap: 8px;
    height: 48px;
    padding: 0 6px 0 18px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--edge);
  }
  .own:focus-within {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .own input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-body);
    outline: 0;
  }
  .own button {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border: 0;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    cursor: pointer;
  }
  .own button:disabled {
    opacity: 0.35;
    cursor: default;
  }
  h3 {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-cap);
    font-weight: 600;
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
</style>
