<script lang="ts">
  // The outside names a source looked up (E-512), as rows: the place with
  // its logo where one is known, how often over the 7 days as small bars,
  // and whether it is new, refused or expected. For an app, a new name
  // offers Expected and Ask why.
  import { hostLogo, lookupWords, type BHost } from "../../lib/boundary";
  import { mark } from "../../lib/logos";
  import { ago } from "../../lib/time";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Ok from "../../ds/page/Ok.svelte";

  let {
    hosts,
    from,
    busy = false,
    onexpect,
    onask,
  }: { hosts: BHost[]; from: string; busy?: boolean; onexpect?: (h: BHost, expected: boolean) => void; onask?: (h: BHost) => void } = $props();

  const day = (i: number) => new Date(new Date(from).getTime() + i * 864e5).toLocaleDateString("en", { weekday: "short" });
  const most = $derived(Math.max(1, ...hosts.flatMap((h) => h.days)));
</script>

{#each hosts as h (h.host)}
  {@const m = mark(hostLogo(h.host))}
  <div class="prow" class:fresh={h.new}>
    {#if m}<AppIcon title={h.host} mark={m} size={32} />{:else}<span class="mt neu"><Icon name="globe" /></span>{/if}
    <span class="nm">{h.host}<small>{lookupWords(h)}, last {ago(h.last)}{h.new ? `, first ${ago(h.first)}` : ""}</small></span>
    <span class="tr">
      <span class="days" role="img" aria-label="Looked up on {h.days.filter((d) => d > 0).length} of 7 days">
        {#each h.days as d, i (i)}<i class:none={!d} style:--h="{d ? Math.max(30, (d / most) * 100) : 12}%" title="{day(i)}: {d}"></i>{/each}
      </span>
      {#if h.new}<span class="nw">New</span>{:else if h.refused}<span class="qt">Refused</span>{:else if h.expected}<Ok text="expected" />{/if}
      {#if onexpect && (h.new || h.expected)}<button class="b sm" disabled={busy} onclick={() => onexpect(h, !h.expected)}>{h.expected ? "Not expected" : "Expected"}</button>{/if}
      {#if onask}<button class="b sm" disabled={busy} onclick={() => onask(h)}>Ask why</button>{/if}
    </span>
  </div>
{/each}

<style>
  .days {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 20px;
  }
  .days i {
    width: 4px;
    height: var(--h);
    border-radius: 2px;
    background: var(--ink);
  }
  .days i.none {
    background: var(--line);
  }
  .nw {
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--warn);
  }
  .qt {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .tr {
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  @media (max-width: 520px) {
    .prow {
      grid-template-columns: 32px minmax(0, 1fr);
    }
    .prow .tr {
      grid-column: 2;
      justify-self: start;
    }
  }
</style>
