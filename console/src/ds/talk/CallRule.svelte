<script lang="ts">
  // "From now on, let calls like this run by themselves" on a call or tool
  // step of a plan (E-608), as a command's on its change (E-531): the call
  // part by part, each part that may differ a press away, and in words what
  // the rule then lets run. Pinned by default: only what the admin opens
  // may differ.
  import { callParts, type PlanStep } from "./proposal";

  let { st, title, on = $bindable(false), open = $bindable([]), busy = false }: { st: PlanStep; title: string; on?: boolean; open?: string[]; busy?: boolean } = $props();

  const parts = $derived(callParts(st));
  const openable = $derived(st.offer?.openable ?? []);
  const toggle = (place: string) => (open = open.includes(place) ? open.filter((p) => p !== place) : [...open, place]);
  const list = (ws: string[]) => new Intl.ListFormat("en", { type: "conjunction" }).format(ws);
  const said = $derived(
    open.length
      ? `Runs by itself with any value in place of ${list(parts.filter((p) => open.includes(p.place)).map((p) => p.value))}; everything else stays exactly as it is.`
      : "Only exactly this call runs by itself again. Press a part to let it differ.",
  );
</script>

<div class="cr">
  <label class="tick"><input type="checkbox" bind:checked={on} disabled={busy} />From now on, let calls like this run in {title} without asking</label>
  {#if on}
    <div class="parts" role="group" aria-label="Parts that may differ">
      {#each parts as p (p.place)}
        {#if p.pre}<span class="k">{p.pre}</span>{/if}
        {#if openable.includes(p.place)}
          <button type="button" class="part" class:open={open.includes(p.place)} aria-pressed={open.includes(p.place)} aria-label={open.includes(p.place) ? `any value in place of ${p.value}` : `${p.value}, stays`} disabled={busy} onclick={() => toggle(p.place)}>{open.includes(p.place) ? "any" : p.value}</button>
        {:else}
          <code>{p.value}</code>
        {/if}
      {/each}
    </div>
    <small aria-live="polite">{said} You vouch it only changes what can be changed back in {title}. Each run lands in the change log.</small>
  {/if}
</div>

<style>
  .cr {
    display: grid;
    gap: 6px;
    margin: 4px 0 2px;
  }
  .tick {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .parts {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 6px;
    align-items: center;
    font-family: var(--font-mono, ui-monospace, monospace);
    font-size: var(--t-cap);
  }
  .parts code {
    overflow-wrap: anywhere;
  }
  .k {
    color: var(--mute);
  }
  .part {
    font: inherit;
    border: 1px solid var(--line);
    border-radius: var(--r-sm);
    background: var(--bg-page);
    padding: 2px 8px;
    overflow-wrap: anywhere;
  }
  .part:hover {
    border-color: var(--ink);
  }
  .part.open {
    color: var(--warn-ink);
    border-color: color-mix(in oklch, var(--warn) 55%, transparent);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
</style>
