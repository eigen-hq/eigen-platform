<script lang="ts">
  // Which brain works for what: each job with the model that does it, by
  // its maker's logo. A press opens where it is chosen.
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import { bare, host } from "./askers";
  import { pretty } from "./words";

  type S = components["schemas"];
  let { models, cell, onbrains, oncell }: { models: S["Models"]; /** The models the cell runs, the search's own left out. */ cell: S["CellModel"][]; onbrains: () => void; oncell: () => void } = $props();

  type Job = { key: string; job: string; model: string; note: string; home?: boolean; open: () => void };
  const jobs = $derived.by((): Job[] => {
    const [first, ...next] = models.providers;
    const long = models.providers.find((p) => models.longContext?.model.startsWith(`${p.name}/`));
    const at = (p: S["ModelProviderView"]) => (p.provider === "cell" ? "in your cell" : `at ${host(p)}`);
    const longAt = long ? at(long) : "";
    return [
      ...(first ? [{ key: "usual", job: "Thinks things through", model: first.model, note: at(first), home: first.provider === "cell", open: onbrains }] : []),
      ...(first ? [{ key: "fast", job: "Short, simple work", model: first.fast || first.model, note: first.fast ? at(first) : "the same one", home: first.provider === "cell", open: onbrains }] : []),
      ...(next[0] ? [{ key: "next", job: "Steps in when the first fails", model: next[0].model, note: at(next[0]), home: next[0].provider === "cell", open: onbrains }] : []),
      ...(models.longContext?.model ? [{ key: "long", job: "Very long conversations", model: models.longContext.model, note: longAt, open: onbrains }] : []),
      // One of the cell's own: the one that answers.
      ...[cell.find((c) => c.ready > 0) ?? cell[0]].filter((c) => !!c).map((c) => ({ key: c.name, job: "What must stay in the house", model: c.model, note: c.replicas === 0 ? "stopped" : c.ready ? "in your cell" : c.room || c.waiting ? "waits for room" : "starting", home: true, open: oncell })),
    ];
  });
</script>

<div class="jobs">
  {#each jobs as j (j.key)}
    <button type="button" onclick={j.open}>
      {#if j.home}<span class="home"><Icon name="home" size={20} /></span>{:else}<AppIcon title={pretty(j.model)} mark={mark(modelLogo(bare(j.model)))} size={40} />{/if}
      <span><small>{j.job}</small><b>{pretty(j.model)}</b><em>{j.note}</em></span>
    </button>
  {/each}
</div>

<style>
  .jobs {
    display: grid;
    margin-top: var(--s3);
  }
  button {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    gap: 14px;
    align-items: center;
    padding: 10px 12px;
    margin: 0 -12px;
    border-radius: var(--r-md);
    background: none;
    text-align: left;
  }
  button:hover,
  button:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  button > span:last-child {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 1px 12px;
    align-items: baseline;
  }
  small {
    grid-column: 1 / -1;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
    text-align: right;
  }
  .home {
    width: 40px;
    height: 40px;
    display: grid;
    place-items: center;
    border-radius: 9px;
    background: var(--bg-page);
  }
</style>
