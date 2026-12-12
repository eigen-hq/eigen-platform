<script lang="ts">
  // Something only a person can do for an agent's task, as a row (E-461):
  // what, why, who can do it; the way there opens below with each value to
  // copy. "I did this" sends the agent to check it.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { copyable, pageName } from "../lib/guide";
  import { inline } from "../lib/prose";
  import { itemPath } from "../lib/route";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import { agentIcon } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import Tile from "../lib/ui/Tile.svelte";

  type Todo = components["schemas"]["Todo"];
  let {
    todo: d,
    title,
    app,
    ondecided,
    closed = false,
    embedded = false,
  }: { todo: Todo; title: string; app?: { name: string; spec?: unknown }; ondecided: () => void; closed?: boolean; embedded?: boolean } = $props();
  // On its task's page the way there is open: the person came for it.
  // svelte-ignore state_referenced_locally
  let how = $state(embedded);
  let busy = $state(false);
  let declining = $state(false);
  let reason = $state("");
  let failed = $state<unknown>("");

  async function say(outcome: "done" | "declined") {
    busy = true;
    failed = "";
    try {
      const why = outcome === "declined" ? reason.trim() : "";
      must(await api.POST("/v0/tasks/{name}/todos/{id}/answer", { params: { path: { name: d.task, id: d.id } }, body: { outcome, ...(why ? { reason: why } : {}) } }));
      ondecided();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
      declining = false;
    }
  }
  const agent = $derived(d.agent ? `${d.agent[0]!.toUpperCase()}${d.agent.slice(1)}` : "The");
</script>

{#snippet words(text: string)}
  {#each inline(text, []) as x, i (i)}{#if x.t === "code"}{#if copyable(x.v)}<CopyValue value={x.v} />{:else}<code class="mono">{x.v}</code>{/if}{:else if x.t === "bold"}<strong>{#each x.parts as p, j (j)}{"v" in p ? p.v : ""}{/each}</strong>{:else}{x.v}{/if}{/each}
{/snippet}

<article class="todo" class:embedded aria-label={`To do: ${d.title}`}>
  <div class="in">
    {#if !embedded}
      <div class="who">
        <Tile icon={agentIcon(d.agent)} tone="agent" size={30} />
        <span><strong>{agent} agent</strong><small>needs you for this</small></span>
      </div>
    {/if}
    <div class="what">
      {#if embedded}<Tile icon="user" size={36} />{:else if d.app}<Logo app={app ?? { name: d.app }} {title} />{:else}<Tile icon="cell" size={36} />{/if}
      <span class="txt">
        <span class="head">{d.title}</span>
        <span class="why">{@render words(d.why)}</span>
        <span class="for"><Icon name="user" size={13} stroke={2} />For {d.who}</span>
        {#if d.state === "open" && d.note}<span class="note"><Icon name="clock" size={13} stroke={2} />{agent} agent checked{#if d.at}{" "}{ago(d.at)}{/if}: {d.note}</span>{/if}
      </span>
    </div>
    <div class="act">
      {#if d.state === "done"}
        <span class="checks"><Icon name="check" size={14} stroke={2.2} />{d.by} did it, {agent} agent checks</span>
      {:else if closed}
        <span class="checks">Only who asked answers this</span>
      {:else if declining}
        <Button kind="warn" disabled={busy} onclick={() => say("declined")}>Yes, leave it out</Button>
        <Button kind="plain" disabled={busy} onclick={() => (declining = false)}>Keep it</Button>
      {:else}
        <Button disabled={busy} onclick={() => say("done")}>{busy ? "Telling the agent" : "I did this"}</Button>
      {/if}
      {#if !declining && !embedded}<Button kind="outline" aria-expanded={how} onclick={() => (how = !how)}>{how ? "Hide the steps" : "Show me how"}</Button>{/if}
    </div>
    {#if declining}
      <label class="field reason">Why not, optional: the agent goes on without it
        <textarea bind:value={reason} maxlength={400} rows="2" disabled={busy} placeholder="e.g. We move that domain next week."></textarea>
      </label>
    {/if}
    {#if failed}<div class="failbox"><Failure error={failed} /></div>{/if}
    {#if how}
      <div class="how">
        <ol>
          {#each d.steps as s, i (i)}<li><span class="n mono" aria-hidden="true">{i + 1}</span><span>{@render words(s)}</span></li>{/each}
        </ol>
        <p class="ref">
          {#if d.page}<a class="go" href={d.page}><Icon name={d.page.startsWith("/guide") ? "book" : "arrow"} size={13} stroke={2} />{d.page.startsWith("/guide") ? "In the guide" : `Open ${pageName(d.page)}`}</a>{/if}
          {#if !embedded}<a class="go" href={itemPath("/agents", d.task)}>How the agent got there<Icon name="right" size={13} stroke={2} /></a>{/if}
          {#if d.state === "open" && !closed && !declining}<button type="button" class="no" onclick={() => (declining = true)}>We will not do this</button>{/if}
          {#if d.state === "open" && d.checkAt}<span>The agent also looks by itself.</span>{/if}
        </p>
      </div>
    {/if}
  </div>
</article>

<style>
  /* Sized by the room it gets, as the approval slip. */
  .todo {
    container-type: inline-size;
    background: var(--color-surface);
  }
  .todo.embedded {
    margin-top: 18px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    overflow: hidden;
  }
  .in {
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px 24px;
    padding: 20px 22px;
  }
  .embedded .in {
    grid-template-columns: minmax(0, 1fr) auto;
    padding: 16px 18px;
  }
  .who,
  .what {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }
  .what {
    align-items: flex-start;
    gap: 14px;
  }
  .who strong,
  .who small {
    display: block;
  }
  .who strong {
    font-weight: 500;
  }
  .who small {
    font-size: 12.5px;
    color: var(--color-agent-ink);
  }
  .txt {
    min-width: 0;
  }
  .head {
    display: block;
    font-size: 15px;
    font-weight: 500;
  }
  .why {
    display: block;
    margin-top: 2px;
    color: var(--color-text);
  }
  .for,
  .note {
    display: flex;
    align-items: baseline;
    gap: 7px;
    margin-top: 6px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .for :global(svg),
  .note :global(svg) {
    flex: none;
    align-self: center;
  }
  .note {
    color: var(--color-warn-text);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .checks {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-size: 13px;
    color: var(--color-text);
  }
  .reason,
  .failbox,
  .how {
    grid-column: 2 / -1;
    margin: 0;
  }
  .embedded :is(.reason, .failbox, .how) {
    grid-column: 1 / -1;
  }
  .reason textarea {
    resize: vertical;
    font-family: inherit;
  }
  .how {
    display: grid;
    gap: 14px;
  }
  ol {
    display: grid;
    gap: 10px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  ol li {
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr);
    gap: 10px;
    line-height: 1.55;
  }
  .n {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 22px;
    height: 22px;
    border-radius: 6px;
    background: var(--color-tile);
    font-size: 11px;
    color: var(--color-text);
  }
  .ref {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 18px;
    margin: 0;
    font-size: 13px;
    color: var(--color-muted);
  }
  .no {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    color: var(--color-text);
    text-decoration: underline;
    text-underline-offset: 3px;
    cursor: pointer;
  }
  .no:hover {
    color: var(--color-ink);
  }
  @container (max-width: 760px) {
    .in,
    .embedded .in {
      grid-template-columns: minmax(0, 1fr);
    }
    .reason,
    .failbox,
    .how {
      grid-column: 1;
    }
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
