<script lang="ts">
  // What the cluster said about an app or a pod, newest first: warnings
  // stand out, a repeated event shows how often it came.
  import type { components } from "../api/schema";
  import { ago } from "../time";

  type AppEvent = components["schemas"]["AppEvent"];
  let { events, label }: { events: AppEvent[]; label: string } = $props();
</script>

<ol class="events" aria-label={label}>
  {#each events as e, i (i)}
    <li class:warn={e.type === "Warning"}>
      <span class="mark" aria-hidden="true"></span>
      <span class="what">
        <strong>{e.reason}</strong>{#if e.count > 1}<span class="times">{e.count}x</span>{/if}
        <span class="msg">{e.message}</span>
      </span>
      <time datetime={e.last} title={new Date(e.last).toLocaleString()}>{ago(e.last)}</time>
    </li>
  {/each}
</ol>

<style>
  .events {
    margin: 0;
    padding: 4px 0;
    list-style: none;
    border-radius: var(--r-lg);
    background: var(--surface);
    border: 1px solid var(--line);
  }
  li {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: baseline;
    gap: 12px;
    padding: 9px 18px;
    font-size: 13px;
  }
  li + li {
    border-top: 1px solid var(--hl);
  }
  .mark {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--hl3);
    transform: translateY(-1px);
  }
  .warn .mark {
    background: var(--warn);
  }
  strong {
    font-weight: 500;
    color: var(--ink);
  }
  .warn strong {
    color: var(--warn);
  }
  .times {
    margin-left: 6px;
    padding: 0 6px;
    border-radius: var(--r-sm);
    background: var(--raised);
    font-size: 11.5px;
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  .msg {
    display: block;
    margin-top: 2px;
    color: var(--t2);
    overflow-wrap: anywhere;
  }
  time {
    font-size: 12px;
    color: var(--mute);
    white-space: nowrap;
  }
</style>
