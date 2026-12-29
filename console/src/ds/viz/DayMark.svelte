<script lang="ts">
  // How a day's backup went, as people know it from habit trackers: a check
  // where it was made, an exclamation mark where an app is not in it, a cross
  // where none ran, an empty circle where there is nothing yet. Every place
  // that shows days of backups shows them so. A second try that worked is a
  // backup like any other; its title says it.
  let { state: is, p = 1, size = 22, title }: { state: "ok" | "late" | "part" | "miss" | "none"; /** Where it stands in its row, 0 the oldest to 1 the newest, for its color. */ p?: number; size?: number; title?: string } = $props();
  const made = $derived(is === "ok" || is === "late");
  const d = $derived(made ? "M5.2 8.3l2 2 3.8-4.3" : is === "part" ? "M8 4.6v4M8 11.2v.1" : is === "miss" ? "M5.7 5.7l4.6 4.6M10.3 5.7l-4.6 4.6" : "");
</script>

<i class={made ? "ok" : is} style:--p={p.toFixed(3)} style:--s="{size}px" {title}>{#if d && size > 11}<svg viewBox="0 0 16 16" aria-hidden="true"><path {d} /></svg>{/if}</i>

<style>
  i {
    display: grid;
    place-items: center;
    flex: none;
    width: var(--s);
    aspect-ratio: 1;
    border-radius: 50%;
    color: var(--bg-page);
    animation: pop 0.4s calc(0.1s + var(--p) * 0.4s) var(--ease) both;
  }
  svg {
    width: 100%;
    height: 100%;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .ok {
    background: var(--ink);
  }
  :global(:root[data-lv]) .ok {
    background: color-mix(in oklch, var(--g2) calc(var(--p) * 100%), var(--g1));
  }
  .part {
    background: var(--warn);
    color: #000;
  }
  .miss {
    background: var(--bad);
    color: #fff;
  }
  .none {
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
</style>
