<script lang="ts">
  // A value one step up or down, such as an hour (E-552). A new value is read
  // out, and a button at its end keeps the focus.
  let { value, label, down, up, min = false, max = false }: { value: string; label: string; down: () => void; up: () => void; min?: boolean; max?: boolean } = $props();
</script>

<span class="stp" role="group" aria-label={label}>
  <button type="button" onclick={() => min || down()} aria-disabled={min} aria-label="Less">−</button><b aria-live="polite">{value}</b><button type="button" onclick={() => max || up()} aria-disabled={max} aria-label="More">+</button>
</span>
