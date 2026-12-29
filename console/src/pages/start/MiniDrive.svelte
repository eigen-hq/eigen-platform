<script lang="ts">
  // The disk of the Storage page (E-1770), small: the same slab of metal, as
  // far lit as it is used, the largest apps as blocks on it. Where the browser
  // cannot draw it, the level stands there as a liquid.
  import Tank from "../../ds/viz/Tank.svelte";
  import Drive, { type Face } from "../storage/Drive.svelte";
  import { CASE, plan, RIM, seen } from "../storage/driveplan";

  let { size, used, apps, pct, bad, label, face, onpick }: { size: number; used: number; apps: { key: string; value: number }[]; pct: number; bad: boolean; label: string; face: (key: string) => Face; onpick: () => void } = $props();
  let w = $state(0);
  const a = $derived(Math.min(140, Math.max(84, w * 0.62))), b = $derived(a / 2.2);
  const high = $derived(Math.ceil(seen(a + 2 * RIM, b + 2 * RIM, CASE).h) + 16);
  const p = $derived(plan(a, b, size, used, apps, 3));
</script>

<div class="md" bind:clientWidth={w}>
  {#if w}<Drive {label} {a} {b} plan={p} {high} {face} short={bad} {onpick}>{#snippet otherwise()}<Tank {pct} {bad} {label} />{/snippet}</Drive>{/if}
</div>

<style>
  .md {
    width: 100%;
    min-width: 0;
  }
</style>
