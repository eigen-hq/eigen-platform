<script lang="ts">
  // Packages known as malicious (E-463), each with the logo of the registry
  // it is from: what it does in plain words, and the files that bring it in.
  // onfile opens one of those files, where the source is at hand.
  import { findName, registryKeys, reportUrl, type Find } from "../malware";
  import { fileMark } from "../logos";
  import Icon from "./Icon.svelte";
  import Logo from "./Logo.svelte";
  import Mark from "./Mark.svelte";
  import Tag from "./Tag.svelte";
  let { finds, onfile }: { finds: Find[]; onfile?: (path: string) => void } = $props();
  const SHOWN = 3;
  let all = $state<Record<string, boolean>>({});
</script>

{#snippet file(path: string)}
  {@const m = fileMark(path)}
  {#if m}<Mark mark={m} size={13} />{:else}<Icon name="file" size={13} stroke={1.8} />{/if}<span>{path}</span>
{/snippet}

<ul class="finds">
  {#each finds as f (f.key)}
    {@const files = all[f.key] ? f.files : f.files.slice(0, SHOWN)}
    <li>
      <Logo keys={registryKeys(f.ecosystem)} title={f.ecosystem} size={40} />
      <div>
        <p class="name">
          <strong class="mono">{findName(f)}</strong>
          <span>from {f.ecosystem}</span>
          {#if f.accepted}<Tag>Let through</Tag>{/if}
        </p>
        <p class="does">{f.does}</p>
        <div class="by">
          <span>{f.image ? "Inside the image, in" : "Brought in by"}</span>
          {#each files as p (p)}
            {#if onfile && !f.image}<button type="button" class="file mono" onclick={() => onfile(p)}>{@render file(p)}</button>{:else}<span class="file mono">{@render file(p)}</span>{/if}
          {/each}
          {#if f.files.length > files.length}<button type="button" class="more" onclick={() => (all[f.key] = true)}>{f.files.length - files.length} more</button>{/if}
        </div>
        {#if reportUrl(f)}<a class="report" href={reportUrl(f)} target="_blank" rel="noopener noreferrer">Read the report {f.id}<Icon name="external" size={12} stroke={2} /></a>{:else}<span class="report">Report {f.id}, the cell's own test</span>{/if}
      </div>
    </li>
  {/each}
</ul>

<style>
  .finds {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
  }
  li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 16px;
    padding: 16px 18px;
  }
  li + li {
    border-top: 1px solid var(--color-hairline);
  }
  li > div {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  p {
    margin: 0;
  }
  .name {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 10px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .name strong {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .does {
    font-size: 14.5px;
    color: var(--color-ink);
  }
  .by {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .file {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    min-height: 24px;
    padding: 2px 8px;
    border: 0;
    border-radius: var(--radius-chip);
    background: var(--color-track);
    color: var(--color-ink);
    font-size: 12px;
  }
  .file span {
    overflow-wrap: anywhere;
    text-align: left;
  }
  button.file:hover {
    background: var(--color-hover);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .more {
    border: 0;
    padding: 2px 4px;
    background: none;
    color: var(--color-text);
    font-size: 12.5px;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .report {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    justify-self: start;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  a.report:hover {
    color: var(--color-ink);
  }
  @media (max-width: 640px) {
    li {
      gap: 12px;
      padding: 14px;
    }
  }
</style>
