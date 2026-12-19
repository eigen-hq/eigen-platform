<script lang="ts">
  // Which brain works for what: each model by its maker's logo, with the
  // jobs it has beside it. One that only waits for its turn is dashed.
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import { bare } from "./askers";
  import { pretty } from "./words";

  type S = components["schemas"];
  let { models, cell, onbrains, oncell }: { models: S["Models"]; /** The models the cell runs, the search's own left out. */ cell: S["CellModel"][]; onbrains: () => void; oncell: () => void } = $props();

  type Job = { icon: IconName; title: string; waits?: boolean };
  type Brain = { model: string; home: boolean; jobs: Job[]; open: () => void };
  const brains = $derived.by((): Brain[] => {
    const all: Brain[] = [];
    const put = (model: string, job: Job, home = false, open = onbrains) => {
      const name = bare(model);
      const b = all.find((x) => x.model === name && x.home === home);
      if (b) b.jobs.push(job);
      else all.push({ model: name, home, jobs: [job], open });
    };
    const [first, next] = models.providers;
    if (first) {
      put(first.model, { icon: "ai", title: "Thinking" }, first.provider === "cell");
      put(first.fast || first.model, { icon: "chat", title: "Quick work" }, first.provider === "cell");
    }
    if (next) put(next.model, { icon: "reset", title: "Steps in", waits: true }, next.provider === "cell");
    if (models.longContext?.model) put(models.longContext.model, { icon: "book", title: "Long talks", waits: true }, models.longContext.model.startsWith("cell-"));
    // One of the cell's own: the one that answers.
    const own = cell.find((c) => c.ready > 0) ?? cell[0];
    if (own) put(own.model, own.ready ? { icon: "lock", title: "Stays in the house" } : { icon: "lock", title: own.replicas === 0 ? "Stopped" : own.room || own.waiting ? "Waits for room" : "Starting", waits: true }, true, oncell);
    return all;
  });
</script>

<div class="jobs">
  {#each brains as b (`${b.home}/${b.model}`)}
    <button type="button" onclick={b.open}>
      {#if b.home}<span class="home"><Icon name="home" size={20} /></span>{:else}<AppIcon title={pretty(b.model)} mark={mark(modelLogo(b.model))} size={40} />{/if}
      <b>{pretty(b.model)}</b>
      <span class="js">{#each b.jobs as j (j.title)}<span class:waits={j.waits}><Icon name={j.icon} size={14} />{j.title}</span>{/each}</span>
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
    grid-template-columns: 40px auto minmax(0, 1fr);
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
  b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .js {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 6px;
  }
  .js span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 12px 0 9px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
    white-space: nowrap;
  }
  .js .waits {
    background: none;
    border: 1.5px dashed var(--hl3);
    color: var(--mute);
  }
  .home {
    width: 40px;
    height: 40px;
    display: grid;
    place-items: center;
    border-radius: 9px;
    background: var(--bg-page);
  }
  @container sec (max-width: 380px) {
    button {
      grid-template-columns: 40px minmax(0, 1fr);
      gap: 6px 14px;
    }
    button > :first-child {
      grid-row: 1 / 3;
    }
    .js {
      grid-column: 2;
      justify-content: flex-start;
    }
  }
</style>
