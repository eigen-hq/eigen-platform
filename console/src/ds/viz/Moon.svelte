<script lang="ts">
  // A night as a moon (E-587): full where the backup was made, full in a
  // thin ring where it took a second try, half where an app is not in it, an
  // empty red ring where none ran, a faint ring where there is nothing yet. Every place that shows nights shows them so.
  let { state: is, p = 1, size = 14, title }: { state: "ok" | "late" | "part" | "miss" | "none"; /** Where it stands in its row, 0 the oldest to 1 the newest: newer ones are brighter. */ p?: number; size?: number; title?: string } = $props();
</script>

<i class={is} style:--p={p.toFixed(3)} style:--s="{size}px" {title}></i>

<style>
  i {
    --m: color-mix(in oklab, var(--g3) calc((1 - var(--p)) * 45% + 8%), var(--ink));
    display: block;
    flex: none;
    width: var(--s);
    aspect-ratio: 1;
    border-radius: 50%;
    animation: pop 0.5s calc(0.15s + var(--p) * 0.6s) var(--ease) both;
    transition: scale var(--d2) var(--ease);
  }
  :global(:root[data-tone="paper"]) i {
    --m: color-mix(in oklab, var(--g3) 45%, oklch(0.93 0.11 88));
  }
  i:hover {
    scale: 1.25;
  }
  .ok {
    background: radial-gradient(circle at 34% 32%, color-mix(in oklch, black 12%, transparent) 0 14%, transparent 15%), radial-gradient(circle at 64% 62%, color-mix(in oklch, black 10%, transparent) 0 18%, transparent 19%), var(--m);
    box-shadow: 0 0 calc(var(--s) * (0.45 + var(--p) * 0.55)) color-mix(in oklch, var(--g3) 55%, transparent);
  }
  .late {
    background: radial-gradient(circle closest-side, var(--m) 0 54%, transparent 60%);
    box-shadow: inset 0 0 0 1.5px var(--m);
  }
  .part {
    background: linear-gradient(90deg, var(--m) 50%, transparent 50%);
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .miss {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .none {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  :global(:root:not([data-lv])) i {
    --m: var(--ink);
  }
  :global(:root:not([data-lv])) .ok {
    box-shadow: none;
  }
</style>
