<script lang="ts">
  // The last nights as moons on their way across the sky (E-587), last night
  // on the right; Moon.svelte says what each shape means.
  import type { NightState } from "../../pages/start";
  import Moon from "./Moon.svelte";
  let { nights }: { nights: { state: NightState; label: string }[] } = $props();
  const count = (s: NightState) => nights.filter((n) => n.state === s).length;
  const said = $derived(`The last ${nights.length} nights: ${nights.filter((n) => n.state === "ok" || n.state === "late").length} backed up${count("part") ? `, ${count("part")} without an app` : ""}${count("miss") ? `, ${count("miss")} without a backup` : ""}`);
  const at = (i: number) => i / Math.max(1, nights.length - 1);
</script>

<div class="vn" role="img" aria-label={said}>
  {#each nights as n, i (i)}<span style:--up={Math.sin(at(i) * Math.PI).toFixed(3)}><Moon state={n.state} p={at(i)} size={8 + at(i) * 6} title={n.label} /></span>{/each}
</div>

<style>
  .vn {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    height: 40px;
    width: 100%;
  }
  span {
    translate: 0 calc(var(--up) * -22px);
  }
  @container sheet (max-width: 611px) {
    .vn {
      width: 124px;
      height: 30px;
    }
    span {
      scale: 0.6;
      margin-inline: -2px;
      translate: 0 calc(var(--up) * -14px);
    }
  }
</style>
