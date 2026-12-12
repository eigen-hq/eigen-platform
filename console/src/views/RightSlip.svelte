<script lang="ts">
  // A right an agent was refused and asks for, as a row (E-462): what it
  // wants to do and why in its words, the right it lacks in the platform's,
  // and the answer in one click. The task goes on after any answer.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import { onlyReads, rightDoes, type Right } from "../lib/rights";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import { agentIcon } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import Tile from "../lib/ui/Tile.svelte";

  let {
    right: r,
    title,
    app,
    ondecided,
    closed = false,
    embedded = false,
  }: { right: Right; title: (app: string) => string; app?: { name: string; spec?: unknown }; ondecided: () => void; closed?: boolean; embedded?: boolean } = $props();
  let busy = $state(false);
  let failed = $state<unknown>("");

  async function say(answer: "task" | "always" | "no") {
    busy = true;
    failed = "";
    try {
      must(await api.POST("/v0/tasks/{name}/rights/{id}", { params: { path: { name: r.task, id: r.id } }, body: { answer } }));
      ondecided();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  const agent = $derived(r.agent ? `${r.agent[0]!.toUpperCase()}${r.agent.slice(1)}` : "The");
  const where = $derived(r.app ? `every task about ${title(r.app)}` : "every task about the whole cell");
</script>

<article class="right" class:embedded aria-label={`${agent} agent asks for a right: ${r.what}`}>
  <div class="in">
    {#if !embedded}
      <div class="who">
        <Tile icon={agentIcon(r.agent)} tone="agent" size={30} />
        <span><strong>{agent} agent</strong><small>asks for a right</small></span>
      </div>
    {/if}
    <div class="what">
      {#if r.app}<Logo app={app ?? { name: r.app }} title={title(r.app)} />{:else}<Tile icon="cell" size={36} />{/if}
      <span class="txt">
        <span class="head">{r.what}</span>
        <span class="why">{r.why}</span>
        <span class="lacks"><Icon name="key" size={13} stroke={2} /><span>May not yet: <strong>{rightDoes(r, title)}</strong>{#if r.taskApp !== r.app}. Its task is about {r.taskApp ? title(r.taskApp) : "the whole cell"}.{/if}</span></span>
      </span>
    </div>
    <div class="act">
      {#if closed}
        <span class="note">Only who asked answers this</span>
      {:else}
        <Button disabled={busy} onclick={() => say("task")}>{busy ? "Telling the agent" : "For this task"}</Button>
        <Button kind="outline" disabled={busy} onclick={() => say("always")}>Always</Button>
        <Button kind="plain" disabled={busy} onclick={() => say("no")}>No</Button>
      {/if}
    </div>
    {#if failed}<div class="failbox"><Failure error={failed} /></div>{/if}
    <p class="ref">
      <span>Always means {r.taskApp === r.app ? where : "every task of this agent"}.{onlyReads(r) ? "" : " What needs your approval still asks for it."}</span>
      {#if !embedded}<a class="go" href={itemPath("/agents", r.task)}>How the agent got there<Icon name="right" size={13} stroke={2} /></a>{/if}
    </p>
  </div>
</article>

<style>
  /* Sized by the room it gets, as the approval slip. */
  .right {
    container-type: inline-size;
    background: var(--color-surface);
  }
  .right.embedded {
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
    overflow-wrap: anywhere;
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
  .lacks {
    display: flex;
    align-items: baseline;
    gap: 7px;
    margin-top: 6px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .lacks :global(svg) {
    flex: none;
    align-self: flex-start;
    margin-top: 3px;
  }
  .lacks strong {
    font-weight: 500;
    color: var(--color-ink);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .note {
    font-size: 13px;
    color: var(--color-text);
  }
  .failbox,
  .ref {
    grid-column: 2 / -1;
    margin: 0;
  }
  .embedded :is(.failbox, .ref) {
    grid-column: 1 / -1;
  }
  .ref {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 18px;
    margin-top: -6px;
    padding-left: 50px;
    font-size: 13px;
    color: var(--color-muted);
  }
  @container (max-width: 760px) {
    .in,
    .embedded .in {
      grid-template-columns: minmax(0, 1fr);
    }
    .failbox,
    .ref,
    .embedded :is(.failbox, .ref) {
      grid-column: 1;
      padding-left: 0;
      margin-top: 0;
    }
  }
  .failbox :global(.failure) {
    margin: 0;
  }
</style>
