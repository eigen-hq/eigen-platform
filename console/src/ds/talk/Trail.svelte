<script lang="ts">
  // The agent at work, as one watches a colleague (E-790): what is behind
  // it, what it is at right now, and since when. Only the last steps stay in
  // sight; the rest is a count, and all of it is under "How I got there".
  import Icon from "@cell/ui/Icon.svelte";
  import type { Trail } from "../../lib/looking";
  import { dayIn } from "../../lib/time";

  let { trail, since, until, stopping = false, onstop }: { trail: Trail; /** When this turn began. */ since: string; /** Until when it goes on without the person (E-1211). */ until?: string; stopping?: boolean; onstop?: () => void } = $props();

  const SHOWN = 3;
  const last = $derived(trail.done.slice(-SHOWN));
  const more = $derived(trail.done.length - last.length);
  let now = $state(Date.now());
  $effect(() => {
    const t = setInterval(() => (now = Date.now()), 1000);
    return () => clearInterval(t);
  });
  // A short wait needs no clock; a long one says that time passes, and that it is still on it.
  const s = $derived(Math.max(0, Math.round((now - new Date(since).getTime()) / 1000)));
  const took = $derived(s < 8 ? "" : s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${s % 60} s`);
</script>

<div class="tr">
  <ol>
    {#if more > 0}<li class="more"><i></i><span>{more} more {more === 1 ? "step" : "steps"} before</span></li>{/if}
    {#each last as d (d)}<li class="did"><i><Icon name="check" size={11} /></i><span>{d}</span></li>{/each}
    <li class="now"><i></i>{#key trail.now}<span class="agentv" role="status">{trail.now}</span>{/key}{#if took}<time>{took}</time>{/if}</li>
    {#if until && took}<li class="alone"><i></i><span>You need not wait here. I go on until {dayIn(until)}, also when you sign out.</span></li>{/if}
  </ol>
  {#if onstop}<button type="button" class="b sm" disabled={stopping} onclick={onstop}>{stopping ? "Stopping" : "Stop"}</button>{/if}
</div>

<style>
  .tr {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
    width: 100%;
  }
  ol {
    display: grid;
    min-width: 0;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto;
    gap: 10px;
    align-items: baseline;
    padding: 4px 0;
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
  }
  li.did {
    animation: tkin 0.3s var(--ease) both;
  }
  /* The steps hang on one line, as the story of a task does on its page. */
  li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 7.25px;
    top: 23px;
    bottom: -5px;
    border-left: 1.5px solid var(--line);
  }
  i {
    align-self: start;
    display: grid;
    place-items: center;
    width: 16px;
    height: 16px;
    margin-top: 2px;
    color: var(--t2);
  }
  .now:not(:last-child)::before {
    display: none;
  }
  .more i::after {
    content: "";
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--line);
  }
  .now i::after {
    content: "";
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--grad);
  }
  .now {
    color: var(--ink);
  }
  .now span {
    animation: tkin 0.3s var(--ease) both, shim var(--gspd, 7s) linear infinite;
  }
  time {
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .b {
    flex: none;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .now i::after {
      animation: beat 1.6s var(--ease) infinite;
    }
  }
  @keyframes beat {
    50% {
      transform: scale(0.6);
      opacity: 0.6;
    }
  }
</style>
