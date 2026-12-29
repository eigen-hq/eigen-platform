<script lang="ts">
  // Who does what (E-1730): each job of the AI with the models that do it,
  // by their makers' logos. One nobody can do says what helps, right there.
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
      <span class="sign"><JobIcon job={j.job} /></span>
      <span class="t">{JOB[j.job]}</span>
      {#if first}
        <span class="who"><b>{j.share ? j.models.map((m) => pretty(m.model)).join(", ") : pretty(first.model)}</b>{#if others(j)}<small>{others(j)}</small>{/if}</span>
        <span class="lg">{#each j.models.slice(0, j.share ? 3 : 1) as m (m.model)}{@render logo(m.model)}{/each}</span>
      {:else}
        <span class="who"><span class="get">{OWN[j.job] ? "Off. Set it up ›" : "Connect a provider ›"}</span></span>
      {/if}
    </button>
  {/each}
  {#if longTalks && onlong}
    <button type="button" onclick={onlong}>
      <span class="sign"><Icon name="book" size={18} /></span><span class="t">Long talks</span>
      <span class="who"><b>{pretty(longTalks)}</b></span><span class="lg">{@render logo(longTalks)}</span>
    </button>
  {/if}
  {#if own && oncell}
    <button type="button" onclick={oncell}>
      <span class="sign"><Icon name="lock" size={18} /></span><span class="t">On your servers</span>
      <span class="who"><b>{pretty(own.model)}</b>{#if !own.ready}<small>{own.replicas === 0 ? "Stopped" : own.room || own.waiting ? "Waits for room" : "Starting"}</small>{/if}</span><span class="lg">{@render logo(own.model)}</span>
    </button>
  {/if}
</div>

<style>
  .jobs {
    display: grid;
    margin-top: var(--s3);
  }
  button {
    display: grid;
    grid-template-columns: 36px auto minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    min-height: 54px;
    padding: 8px 12px;
    margin: 0 -12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  button:hover,
  button:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  .sign,
  .home {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 10px;
    background: var(--bg-page);
  }
  .home {
    width: 30px;
    height: 30px;
    border-radius: 7px;
  }
  .none .sign {
    color: var(--mute);
  }
  .t {
    font-size: var(--t-body);
    white-space: nowrap;
  }
  .who {
    display: grid;
    min-width: 0;
    text-align: right;
    line-height: 1.3;
  }
  .who b {
    overflow: hidden;
    font-size: var(--t-sm);
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .who small {
    overflow: hidden;
    font-size: var(--t-cap);
    color: var(--mute);
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .get {
    grid-column: 1 / -1;
    font-size: var(--t-sm);
    color: var(--link);
  }
  .none .who {
    grid-column: 3 / -1;
  }
  .lg {
    display: flex;
  }
  /* Several share the work: their logos lie over each other. */
  .lg > :global(* + *) {
    margin-left: -10px;
    box-shadow: 0 0 0 2px var(--surface);
  }
</style>
