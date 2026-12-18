<script lang="ts">
  // A day as a ring, midnight on top: the hours the window is open, and
  // where the day stands now.
  let { start, hours, now, label }: { start: number; hours: number; /** The hour now, in the same zone. */ now: number; label: string } = $props();
  const at = (h: number, r: number) => {
    const a = ((h / 24) * 360 - 90) * (Math.PI / 180);
    return `${(60 + r * Math.cos(a)).toFixed(2)} ${(60 + r * Math.sin(a)).toFixed(2)}`;
  };
  const arc = $derived(hours >= 24 ? "M60 12A48 48 0 1 1 59.9 12" : `M${at(start, 48)}A48 48 0 ${hours > 12 ? 1 : 0} 1 ${at(start + hours, 48)}`);
</script>

<svg class="nd" viewBox="0 0 120 120" role="img" aria-label={label}>
  <circle cx="60" cy="60" r="48" />
  {#each Array(24) as _, h (h)}<path class="tk" class:big={h % 6 === 0} d="M{at(h, 39)}L{at(h, h % 6 === 0 ? 34 : 37)}" />{/each}
  <path class="w" d={arc} pathLength="1" />
  <g class="n"><path d="M{at(now, 43)}L{at(now, 53)}" /></g>
  <text x="60" y="58">{String(start).padStart(2, "0")}:00</text>
  <text class="s" x="60" y="72">for {hours} {hours === 1 ? "hour" : "hours"}</text>
</svg>

<style>
  .nd {
    width: 148px;
    height: 148px;
    flex: none;
    display: block;
  }
  circle {
    fill: none;
    stroke: var(--hl);
    stroke-width: 10;
  }
  .tk {
    stroke: var(--hl3);
    stroke-width: 1;
  }
  .tk.big {
    stroke: var(--mute);
  }
  .w {
    fill: none;
    stroke: var(--viz);
    stroke-width: 10;
    stroke-linecap: round;
    animation: draw 0.9s 0.2s var(--ease) both;
  }
  .n path {
    stroke: var(--ink);
    stroke-width: 3;
    stroke-linecap: round;
  }
  text {
    fill: var(--ink);
    font-size: 17px;
    font-weight: 600;
    text-anchor: middle;
    letter-spacing: -0.02em;
  }
  .s {
    fill: var(--mute);
    font-size: 8.5px;
    font-weight: 400;
    letter-spacing: 0;
  }
</style>
