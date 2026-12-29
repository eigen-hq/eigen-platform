<script lang="ts">
  // Who does what (E-1730): each job of the AI with the models that do it,
  // each a tile with its maker's logo (E-1690). One nobody can do says what helps, right there.
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { bare } from "./askers";
  import JobIcon, { JOB, OWN, type Job } from "./JobIcon.svelte";
  import { ofCell, pretty } from "./words";

  type S = components["schemas"];
  let { jobs, longTalks = "", cell = [], onjob, onlong, oncell }: { jobs: Job[]; /** The model for long conversations, if one is set. */ longTalks?: string; /** The models the cell runs, the search's own left out. */ cell?: S["CellModel"][]; onjob: (j: Job) => void; onlong?: () => void; oncell?: () => void } = $props();

  const others = (j: Job) => {
    if (j.share) {
      const sum = j.models.reduce((n, m) => n + (m.weight ?? 0), 0) || 1;
      return j.models.map((m) => Math.round(((m.weight ?? 0) / sum) * 100)).join(" : ");
    }
    const next = j.models[1];
    return next && bare(next.model) !== bare(j.models[0]!.model) ? `then ${pretty(next.model)}` : "";
  };
  // One of the cell's own: the one that answers.
  const own = $derived(cell.find((c) => c.ready > 0) ?? cell[0]);
</script>

{#snippet logo(model: string)}
  {#if model.startsWith("cell-") || ofCell(model)}<span class="home"><Icon name="home" size={16} /></span>{:else}<AppIcon title={pretty(model)} mark={mark(modelLogo(bare(model)))} size={30} />{/if}
{/snippet}

<div class="jobs">
  {#each jobs as j (j.job)}
    {@const first = j.models[0]}
    <button type="button" onclick={() => onjob(j)} class:none={!first}>
      <span class="t"><JobIcon job={j.job} />{JOB[j.job]}</span>
      {#if first}
        <span class="who"><b>{j.share ? j.models.map((m) => pretty(m.model)).join(", ") : pretty(first.model)}</b>{#if others(j)}<small>{others(j)}</small>{/if}</span>
        <span class="lg">{#each j.models.slice(0, j.share ? 3 : 1) as m (m.model)}{@render logo(m.model)}{/each}</span>
      {:else}
        <span class="lg"><span class="home"><Icon name="plus" size={16} /></span></span>
        <span class="who"><span class="get">{OWN[j.job] ? "Off. Set it up ›" : "Connect a provider ›"}</span></span>
      {/if}
    </button>
  {/each}
  {#if longTalks && onlong}
    <button type="button" onclick={onlong}>
      <span class="t"><Icon name="book" size={15} />Long talks</span>
      <span class="who"><b>{pretty(longTalks)}</b></span><span class="lg">{@render logo(longTalks)}</span>
    </button>
  {/if}
  {#if own && oncell}
    <button type="button" onclick={oncell}>
      <span class="t"><Icon name="lock" size={15} />On your servers</span>
      <span class="who"><b>{pretty(own.model)}</b>{#if !own.ready}<small>{own.replicas === 0 ? "Stopped" : own.room || own.waiting ? "Waits for room" : "Starting"}</small>{/if}</span><span class="lg">{@render logo(own.model)}</span>
    </button>
  {/if}
</div>

<style>
  .jobs {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 210px), 1fr));
    gap: var(--s2);
    margin-top: var(--s3);
  }
  button {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    grid-template-rows: auto 1fr;
    gap: 2px 12px;
    align-items: center;
    min-height: 72px;
    padding: 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition: box-shadow var(--d1) var(--ease);
  }
  button:hover,
  button:focus-visible {
    outline: 0;
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .home {
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 7px;
    background: var(--tint-ink);
  }
  .lg {
    grid-column: 1;
    grid-row: 1 / -1;
    display: flex;
  }
  /* Several share the work: their logos lie over each other. */
  .lg > :global(* + *) {
    margin-left: -14px;
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .t {
    grid-column: 2;
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .t :global(svg) {
    width: 14px;
    height: 14px;
  }
  .who {
    grid-column: 2;
    align-self: start;
    display: grid;
    min-width: 0;
    line-height: 1.3;
  }
  .who b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .who small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .get {
    font-size: var(--t-sm);
    color: var(--link);
  }
</style>
