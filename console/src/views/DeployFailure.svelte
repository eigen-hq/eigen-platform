<script lang="ts">
  // Why a deploy failed and what to do now (E-410): the phase that failed,
  // the cause in plain words (the packer's own reading when it has one,
  // else the platform's sentence), the ways on (each option of the packer
  // runs it again with that option as a note for the packer, or the
  // person's own words), and the evidence one click deeper.
  import { api } from "../lib/api/client";
  import type { GitAccess } from "../lib/adapted";
  import { itemPath } from "../lib/route";
  import { again, failure, ownUpdate, type Deploy, type Phase } from "../lib/deploy";
  import type { Task } from "../lib/task";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Prose from "../lib/ui/Prose.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Access from "./GitAccess.svelte";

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

  // The packer's answer, when it ended with one.
  const ans = $derived(task?.answer ?? null);
  const record = $derived(d.history.findLast((h) => h.stage === "Failed"));
  const when = $derived(record?.at ?? d.history.at(-1)?.at ?? d.createdAt);
  // A note goes with a run again of a started deploy that reads anew (an
  // upload takes new files instead).
  const misfit = $derived(!!d.fit && d.fit.result !== "Fits");
  const notes = $derived(!!d.start && !d.adapts && (again(d) === "read" || again(d) === "text"));
  const rerun = $derived(again(d) === "read" || again(d) === "text");
  let note = $state("");
  const WHAT: Record<string, string> = {
    read: "The platform could not fetch what was given.",
    understand: "The rules could not read the files.",
    prepare: "The app could not be prepared to run.",
    install: "The install did not go through.",
    check: "The app did not answer as it should.",
    run: "The app stopped running.",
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
    if (asksAccess) look().catch(() => {});
  });
  // Access given for another way in than the deploy's link takes a new one.
  const given = (a: GitAccess) => (a.url.startsWith("ssh:") === closed.startsWith("ssh:") ? onagain("") : (other = a.url));
  let other = $state("");
  const findings = $derived(ans?.findings ?? []);
</script>

<section class="failure" aria-labelledby="fail-h">
  <div class="fh">
    <span class="badge" aria-hidden="true"><Icon name="alert" size={18} stroke={2} /></span>
    <div>
      <h2 id="fail-h">{failure(d, phase)}</h2>
      <p>{ownUpdate(d) ? "Nothing changed: the app runs as before." : phase.key === "prepare" && ans ? "The packer could not write a manifest that runs." : WHAT[phase.key]} <time datetime={when}>{ago(when)}</time></p>
    </div>
  </div>

  <div class="cause">
    <h3>Why</h3>
    {#if ans?.summary}
      <div class="said"><Prose text={ans.summary} /></div>
      <p class="by">
        The packer's reading{task?.stepCount ? `, after ${task.stepCount} steps` : ""}.
        {#if onwork}<button type="button" class="link" onclick={onwork}>See its work</button>{/if}
      </p>
    {:else}
      <p class="said plain">{d.summary || record?.note || "The platform recorded no cause."}</p>
    {/if}
  </div>

  <div class="ways">
    <h3>What you can do</h3>
    {#if other}
      <p class="said plain">The cell can read it now as <span class="mono">{other}</span>. Deploy that link: this one keeps asking for a token.</p>
    {:else if closed}
      <div class="access"><Access url={closed} why={closedWhy} onread={given} /></div>
    {/if}
    <ol>
      {#if oncompany}
        <li class="rec">
          <div class="wt"><strong>Run it as a company app</strong><Tag tone="agent">Recommended</Tag></div>
          <p class="hint">Company apps run outside the sandbox. An admin looks at what it gets, then installs it; it starts empty.</p>
          <div class="go"><Button size="sm" disabled={busy} onclick={oncompany}>Make it a company app</Button></div>
        </li>
      {/if}
      {#if misfit && d.start?.appUID}
        <li class="rec">
          {#if d.fit?.result === "Unrelated"}
            <div class="wt"><strong>Say which version the copy started from</strong></div>
            <p class="hint">With that version the cell knows what you changed, and puts it on each new version from then on.</p>
            <div class="go"><Button size="sm" href="{itemPath("/apps", d.start.name)}#changes">Name the version</Button></div>
          {:else}
            <div class="wt"><strong>Solve it in your copy</strong></div>
            <p class="hint">The app's page has what does not fit and the task for your coding tool. Once the solution is pushed, the cell goes on by itself.</p>
            <div class="go"><Button size="sm" href="{itemPath("/apps", d.start.name)}#changes">See the task</Button></div>
          {/if}
        </li>
      {/if}
      {#if rerun}
        {#each ans?.options ?? [] as o, i (i)}
          <li class:rec={o.recommended}>
            <div class="wt">
              <strong>{o.title}</strong>
              {#if o.recommended}<Tag tone="agent">Recommended</Tag>{/if}
            </div>
            {#if o.why}<div class="why"><Prose text={o.why} /></div>{/if}
            {#if o.risk || o.effort}
              <p class="weigh">{#if o.risk}<span>Risk {o.risk}</span>{/if}{#if o.effort}<span>{o.effort}</span>{/if}</p>
            {/if}
            {#if notes}
              <div class="go"><Button kind={o.recommended ? "primary" : "outline"} size="sm" disabled={busy} onclick={() => onagain(`${o.title}. ${o.why ?? ""}`.trim())}>Try again this way</Button></div>
            {/if}
          </li>
        {/each}
        {#if notes}
          <li class="own">
            <label class="wt" for="fail-note"><strong>Tell the packer what to change</strong></label>
            <textarea id="fail-note" bind:value={note} rows="2" placeholder="For example: build it with Node 22, or leave its own mail server out." maxlength="2000"></textarea>
            <div class="go">
              <Button size="sm" disabled={busy || !note.trim()} onclick={() => onagain(note.trim())}>Try again with this</Button>
              <span class="hint">It runs again from the start; the packer reads your words first.</span>
            </div>
          </li>
        {/if}
        <li class="plain-row">
          <div class="wt"><strong>Try again as it is</strong></div>
          <p class="hint">For a cause outside the app, such as a registry or a network that was away.</p>
          <div class="go"><Button kind="outline" size="sm" disabled={busy} onclick={() => onagain("")}>Try again</Button></div>
        </li>
      {/if}
      <li class="plain-row">
        <div class="wt"><strong>Ask Ops about it</strong></div>
        <p class="hint">Ops reads the deploy, its files and the cell, and answers with what it found.</p>
        <div class="go"><Button kind="plain" size="sm" disabled={busy} onclick={onask}><Icon name="agents" size={13} stroke={2} />Ask Ops</Button></div>
      </li>
    </ol>
  </div>

  <details class="evidence">
    <summary>Evidence<span>{findings.length ? `${findings.length} findings of the packer, ` : ""}the platform's record{d.change ? ", the change" : ""}</span></summary>
    <div class="ev">
      {#if findings.length}
        <ul class="finds">
          {#each findings as f, i (i)}
            <li>
              <Tag tone={f.status === "confirmed" ? "agent" : "neutral"}>{f.status === "confirmed" ? "Confirmed" : f.status === "ruledOut" ? "Ruled out" : "Suspected"}</Tag>
              <span><Prose text={f.claim} inline />{#if f.quote}<q class="mono">{f.quote}</q>{/if}</span>
            </li>
          {/each}
        </ul>
      {/if}
      {#if record?.note}
        <figure>
          <figcaption>What the platform recorded, <time datetime={record.at}>{new Date(record.at).toLocaleString()}</time></figcaption>
          <pre class="mono">{record.note}</pre>
        </figure>
      {/if}
      {#if d.change}<p class="hint">The change it last ran: <a class="go-link mono" href="/changes/{d.change}">{d.change}</a></p>{/if}
    </div>
  </details>
</section>

<style>
  .failure {
    display: grid;
    gap: 20px;
    padding: 24px 26px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-warn-edge);
    background: var(--color-surface);
    box-shadow: var(--shadow-raised);
  }
  .fh {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 38px;
    height: 38px;
    border-radius: 12px;
    background: var(--color-warn-bg);
    color: var(--color-warn-ink);
  }
  h2 {
    margin: 0;
    font-size: 22px;
    font-weight: 600;
    letter-spacing: -0.02em;
    color: var(--color-ink);
  }
  .fh p {
    margin: 4px 0 0;
    font-size: 14px;
    color: var(--color-text);
  }
  h3 {
    margin: 0 0 8px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-muted);
  }
  .said {
    font-size: 15.5px;
    line-height: 1.55;
    color: var(--color-ink);
  }
  .said.plain {
    margin: 0;
    overflow-wrap: anywhere;
  }
  .by {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 8px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .link {
    border: 0;
    padding: 0;
    background: none;
    color: var(--color-ink);
    font-size: inherit;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .ways ol {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    overflow: hidden;
  }
  .ways li {
    display: grid;
    gap: 6px;
    padding: 14px 16px;
  }
  .ways li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .ways li.rec {
    background: var(--color-surface-2);
  }
  .access {
    margin-bottom: 12px;
  }
  .wt {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    font-size: 14px;
    color: var(--color-ink);
  }
  .why {
    font-size: 13.5px;
    color: var(--color-text);
  }
  .weigh {
    display: flex;
    flex-wrap: wrap;
    gap: 14px;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .go {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-top: 4px;
  }
  .hint {
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  textarea {
    width: 100%;
    padding: 9px 12px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-control);
    background: var(--color-surface);
    color: var(--color-ink);
    font: inherit;
    font-size: 13.5px;
    resize: vertical;
  }
  textarea:focus {
    outline: 2px solid var(--color-agent);
    outline-offset: -1px;
  }
  .evidence summary {
    display: flex;
    align-items: baseline;
    gap: 10px;
    cursor: pointer;
    font-size: 13.5px;
    font-weight: 600;
    color: var(--color-ink);
    list-style: none;
  }
  .evidence summary::-webkit-details-marker {
    display: none;
  }
  .evidence summary::before {
    content: "";
    align-self: center;
    width: 6px;
    height: 6px;
    border-right: 1.5px solid var(--color-muted);
    border-bottom: 1.5px solid var(--color-muted);
    transform: rotate(-45deg);
    transition: transform 0.16s ease;
  }
  .evidence[open] summary::before {
    transform: rotate(45deg);
  }
  .evidence summary span {
    font-weight: 400;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .ev {
    display: grid;
    gap: 14px;
    margin-top: 14px;
  }
  .finds {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .finds li {
    display: grid;
    grid-template-columns: 92px minmax(0, 1fr);
    align-items: start;
    gap: 10px;
    font-size: 13.5px;
    color: var(--color-ink);
  }
  q {
    display: block;
    margin-top: 6px;
    padding: 6px 10px;
    border-radius: var(--radius-chip);
    background: var(--color-track);
    font-size: 12px;
    color: var(--color-text);
    quotes: none;
    overflow-wrap: anywhere;
  }
  figure {
    margin: 0;
  }
  figcaption {
    margin-bottom: 6px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  pre {
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--radius-control);
    background: var(--color-track);
    font-size: 12px;
    line-height: 1.6;
    color: var(--color-ink);
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .go-link {
    color: var(--color-ink);
  }
  @media (max-width: 640px) {
    .failure {
      padding: 18px;
    }
    .finds li {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .evidence summary::before {
      transition: none;
    }
  }
</style>
