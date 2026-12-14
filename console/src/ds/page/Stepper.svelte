<script lang="ts">
  // A value one step up or down, such as an hour (E-552).
  let { value, label, down, up, min = false, max = false }: { value: string; label: string; down: () => void; up: () => void; min?: boolean; max?: boolean } = $props();
</script>

<span class="stp" role="group" aria-label={label}>
  <button type="button" onclick={down} disabled={min} aria-label="Less">−</button><b>{value}</b><button type="button" onclick={up} disabled={max} aria-label="More">+</button>
</span>
