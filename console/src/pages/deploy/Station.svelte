<script lang="ts">
  // One station of the journey, opened (E-410): what happens in it, how long
  // it took, and what was recorded, entry by entry.
  import { UPDATES, type Phase } from "../../lib/deploy";
  import { itemPath } from "../../lib/route";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import type { Install } from "./install.svelte";
  import Limits from "./Limits.svelte";
  import { bare, WORDS } from "./words";

  let { s, phase, onwork, onclose }: { s: Install; phase: Phase; onwork: () => void; onclose: () => void } = $props();
  const d = $derived(s.d!);
  const word = (stage: string) => (s.update && UPDATES[stage]) || WORDS[stage] || stage;
  const STATE: Record<Phase["state"], string> = { done: "Done", live: "Now", you: "Waits for you", failed: "Failed", stopped: "Cancelled", todo: "To come", skipped: "Not needed" };
</script>

<Sheet title={phase.title} icon="log" {onclose}>
  <p class="ph"><i class={phase.state}></i><b>{STATE[phase.state]}</b>{#if s.lasted(phase.key)}<span>{s.lasted(phase.key)}{phase.runs > 1 ? `, ${phase.runs} runs` : ""}</span>{/if}</p>
  <p class="does">{phase.does}</p>
  {#if phase.entries.length}
    <ol>
      {#each phase.entries as h, i (i)}
        <li><time datetime={h.at}>{new Date(h.at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}</time><i></i><span><b>{word(h.stage)}</b>{#if h.note}<small>{h.note}</small>{/if}</span></li>
      {/each}
    </ol>
  {/if}
  {#if phase.key === "prepare" && d.task}<Row icon="robot" title="My conversation">{#snippet trail()}<button class="lk" onclick={() => (onclose(), onwork())}>Open ›</button>{/snippet}</Row>{/if}
  {#if phase.key === "install" && d.change}<Row icon="log" title="The change that installs it" note={d.change} href={itemPath("/changes", d.change)} />{/if}
  {#if phase.key === "run" && d.url}<Row icon="globe" title={bare(d.url)}>{#snippet trail()}<a class="b" href={d.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" /></a>{/snippet}</Row>{/if}
  {#if phase.key === "understand" && d.malware}<Limits check={d.malware} />{/if}
</Sheet>

<style>
  .ph {
    display: flex;
    gap: 8px;
    align-items: center;
    margin: 0 0 var(--s2);
    font-size: var(--t-sm);
  }
  .ph i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--mute);
  }
  .ph .done {
    background: var(--ink);
  }
  .ph .failed,
  .ph .you {
    background: var(--bad);
  }
  .ph .live {
    background: var(--grad);
  }
  .ph span {
    color: var(--mute);
  }
  .does {
    margin: 0 0 var(--s4);
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.45;
  }
  ol {
    list-style: none;
    margin: 0 0 var(--s3);
    padding: 0;
  }
  li {
    display: grid;
    grid-template-columns: 44px 9px minmax(0, 1fr);
    gap: 12px;
    padding-bottom: 14px;
    font-size: var(--t-sm);
  }
  li i {
    position: relative;
    width: 9px;
    height: 9px;
    margin-top: 5px;
    border-radius: 50%;
    background: var(--ink);
  }
  li:not(:last-child) i::after {
    content: "";
    position: absolute;
    left: 4px;
    top: 9px;
    width: 1.5px;
    height: 26px;
    background: var(--line);
  }
  time {
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  li b {
    font-weight: 600;
  }
  li small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  a.b {
    text-decoration: none;
  }
</style>
