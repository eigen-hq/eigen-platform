<script lang="ts">
  // The outside names a source looked up (E-512): what people recognize
  // first, how often and on which of the 7 days, and whether it is new,
  // refused or expected. For an app, a new name offers Expected and Ask.
  import { hostLogo, lookupWords, type BHost } from "../lib/boundary";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  let {
    hosts,
    from,
    busy = false,
    onexpect,
    onask,
  }: {
    hosts: BHost[];
    from: string;
    busy?: boolean;
    onexpect?: (h: BHost, expected: boolean) => void;
    onask?: (h: BHost) => void;
  } = $props();

  const day = (i: number) => new Date(new Date(from).getTime() + i * 864e5).toLocaleDateString("en", { weekday: "short" });
  const most = $derived(Math.max(1, ...hosts.flatMap((h) => h.days)));
</script>

<ul class="hosts">
  {#each hosts as h (h.host)}
    <li class:new={h.new}>
      <Logo keys={hostLogo(h.host)} icon="globe" title={h.host} size={28} />
      <div class="what">
        <p class="host">
          <strong>{h.host}</strong>
          {#if h.new}<Tag tone="warn">New</Tag>{/if}
          {#if h.refused}<Tag>Refused</Tag>{/if}
          {#if h.expected}<Tag tone="ok">Expected</Tag>{/if}
        </p>
        <small>{lookupWords(h)}, last <span title={new Date(h.last).toLocaleString("en", { dateStyle: "medium", timeStyle: "short" })}>{ago(h.last)}</span>{h.new ? `, first on ${new Date(h.first).toLocaleDateString("en", { dateStyle: "medium" })}` : ""}</small>
      </div>
      <span class="days" role="img" aria-label="Looked up on {h.days.filter((d) => d > 0).length} of 7 days">
        {#each h.days as d, i (i)}
          <span class="bar" class:none={!d} style:--h="{d ? Math.max(30, (d / most) * 100) : 10}%" title="{day(i)}: {d}"></span>
        {/each}
      </span>
      {#if onexpect || onask}
        <span class="acts">
          {#if onexpect && (h.new || h.expected)}
            <Button kind="plain" size="sm" disabled={busy} onclick={() => onexpect(h, !h.expected)}>{h.expected ? "Not expected" : "Expected"}</Button>
          {/if}
          {#if onask}<Button kind="outline" size="sm" disabled={busy} onclick={() => onask(h)}>Ask why</Button>{/if}
        </span>
      {/if}
    </li>
  {/each}
</ul>

<style>
  .hosts {
    display: grid;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto auto;
    align-items: center;
    gap: 12px;
    padding: 10px 10px;
    border-radius: var(--radius-box);
  }
  li.new {
    background: var(--color-warn-bg);
  }
  .what {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .host {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 8px;
    margin: 0;
  }
  .host strong {
    overflow-wrap: anywhere;
    font-size: 14px;
    font-weight: 500;
  }
  small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .days {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 22px;
  }
  .bar {
    width: 5px;
    height: var(--h);
    border-radius: 2px;
    background: var(--color-ink);
  }
  .bar.none {
    background: var(--color-track);
  }
  .acts {
    display: flex;
    gap: 4px;
  }
  @media (max-width: 640px) {
    li {
      grid-template-columns: auto minmax(0, 1fr) auto;
    }
    .acts {
      grid-column: 2 / -1;
    }
  }
</style>
