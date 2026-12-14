<script lang="ts" module>
  /** A kind of work in its lane: 1 alone, 0 asks you, -1 always asks. move, where one may move it to the other lane. */
  export type LaneCard = { key: string; title: string; note: string; lane: 1 | 0 | -1; fixed?: string; move?: () => void; busy?: boolean };
</script>

<script lang="ts">
  // What agents do alone and where they ask (E-552, E-95): three lanes from
  // more freedom to more control. A card moves with one tap to the other
  // lane; what the platform fixes carries a lock and says why.
  import Icon from "../Icon.svelte";

  let { cards }: { cards: LaneCard[] } = $props();
  const LANES = [
    { lane: 1, title: "On their own", note: "no question asked, listed in Changes" },
    { lane: 0, title: "Ask you first", note: "you get a to-do" },
    { lane: -1, title: "Always ask", note: "set by the platform" },
  ] as const;
</script>

<div class="ln-ax" aria-hidden="true"><span>more freedom</span><i></i><span>more control</span></div>
<div class="lanes">
  {#each LANES as l (l.lane)}
    {@const here = cards.filter((c) => c.lane === l.lane)}
    <div class="lane" class:fixd={l.lane < 0} role="group" aria-label={l.title}>
      <div class="ln-h"><b>{l.title}</b><small>{l.note}</small></div>
      {#each here as c (c.key)}
        <div class="ln-c">
          <span class="nm"><b>{c.title}</b><small>{c.note}</small></span>
          {#if c.move}
            <button type="button" class="ln-b" class:bk={c.lane === 0} disabled={c.busy} onclick={c.move} aria-label="{c.title}: {c.lane === 1 ? 'ask me first from now on' : 'let them do it alone'}" title={c.lane === 1 ? "Ask me first" : "Let them do it alone"}><i></i></button>
          {:else if c.fixed}
            <span class="ln-l" title={c.fixed}><Icon name="lock" size={14} /><span class="vh">{c.fixed}</span></span>
          {/if}
        </div>
      {:else}
        <div class="ln-0">nothing</div>
      {/each}
    </div>
  {/each}
</div>

<style>
  .ln-ax {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: var(--t-micro);
    color: var(--mute);
    margin: var(--s4) 0 8px;
  }
  .ln-ax i {
    flex: 1;
    height: 4px;
    border-radius: var(--r-2);
    background: linear-gradient(90deg, var(--tint2), color-mix(in oklch, var(--ink) 46%, transparent));
  }
  .lanes {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s2);
  }
  .lane {
    display: grid;
    align-content: start;
    gap: 6px;
    padding: 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  .lane.fixd {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .ln-h {
    padding: 6px 12px 4px;
    display: grid;
    gap: 1px;
  }
  .ln-h b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .ln-h small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ln-c {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 8px 8px 8px 12px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
    min-width: 0;
  }
  .lane.fixd .ln-c {
    background: var(--bg-page);
  }
  .nm {
    flex: 1;
    min-width: 0;
    line-height: 1.35;
  }
  .nm b {
    font-weight: 600;
  }
  .nm small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .ln-b {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    border: 0;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    flex: none;
    color: var(--ink);
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .ln-b i {
    width: 7px;
    height: 7px;
    border-top: 1.5px solid currentColor;
    border-right: 1.5px solid currentColor;
    transform: translateX(-1.5px) rotate(45deg);
  }
  .ln-b.bk i {
    transform: translateX(1.5px) rotate(-135deg);
  }
  .ln-b:hover,
  .ln-b:focus-visible {
    background: var(--ink);
    color: var(--bg-page);
    outline: 0;
  }
  .ln-b:disabled {
    opacity: 0.4;
    cursor: default;
  }
  .ln-l {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    color: var(--mute);
    flex: none;
  }
  .ln-0 {
    padding: 8px 12px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @container sec (max-width: 720px) {
    .lanes {
      grid-template-columns: minmax(0, 1fr);
    }
    .ln-ax {
      display: none;
    }
    .ln-b i {
      transform: translateY(-1.5px) rotate(135deg);
    }
    .ln-b.bk i {
      transform: translateY(1.5px) rotate(-45deg);
    }
  }
</style>
