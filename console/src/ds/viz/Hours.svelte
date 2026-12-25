<script lang="ts">
  // The 72 hours of a case (E-1263), one light per hour in three days: the
  // ones that are over have gone out, the next to go breathes.
  import { moves } from "../alive";

  let { left, label }: { /** Hours that are left; below zero they are over. */ left: number; label: string } = $props();
  const HOURS = 72;
  const gone = $derived(Math.min(HOURS, Math.max(0, HOURS - Math.ceil(left))));
</script>

<div class="hours" class:last={left <= 24} class:over={left <= 0} role="img" aria-label={label}>
  {#each { length: 3 } as _, d (d)}
    <span class="day">
      {#each { length: 24 } as _, h (h)}{@const i = d * 24 + h}<span class="hour" class:out={i < gone} class:next={i === gone && moves()}></span>{/each}
    </span>
  {/each}
</div>

<style>
  .hours {
    --lamp: var(--ok);
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    gap: 10px;
    margin: var(--s4) 0 var(--s2);
  }
  .hours.last {
    --lamp: var(--warn);
  }
  .hours.over {
    --lamp: var(--bad);
  }
  .day {
    display: flex;
    gap: clamp(1px, 0.3vw, 4px);
  }
  .hours .hour {
    flex: 1;
    height: 34px;
    border-radius: 2px;
    background: var(--lamp);
    box-shadow: 0 0 8px color-mix(in oklab, var(--lamp) 45%, transparent);
    transition:
      opacity var(--d2) var(--ease),
      scale var(--d2) var(--ease);
  }
  .hours .hour.out {
    opacity: 0.16;
    box-shadow: none;
    scale: 1 0.6;
  }
  .hours.over .hour {
    opacity: 0.4;
  }
  .hours .hour.next {
    animation: breathe 2.4s ease-in-out infinite;
  }
  @keyframes breathe {
    50% {
      opacity: 0.45;
    }
  }
</style>
